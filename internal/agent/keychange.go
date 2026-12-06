package agent

// Changing the workspace's backup key (#251,
// docs/superpowers/specs/2026-12-04-change-backup-key-design.md). Restic
// lets a repository hold several passwords that all open the same master
// key, so the new key is added beside the current one, proven on its own,
// and only later is the old one removed. Both keys reach this helper only
// wrapped to its own key pair; each is opened in memory for the one job and
// reaches restic only as a file, never an argument or its environment.

import (
	"bytes"
	"context"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// resticWrongPassword is restic's exit code for "no key opens the
// repository with this password".
const resticWrongPassword = 12

// resticKey is one line of "restic key list --json".
type resticKey struct {
	Current bool   `json:"current"`
	ID      string `json:"id"`
}

// keySame says whether candidate (the key the owner's browser read from
// the downloaded kit) is the key wrapped to this helper, in constant time.
func (r *Reconciler) keySame(res proto.JobResult, key, candidate []byte) proto.JobResult {
	got, err := r.openBackupKey(candidate)
	if err != nil {
		res.OK, res.Message = false, "The key from the kit could not be read on this server. Download the kit again and upload that file."
		return res
	}
	defer clear(got)
	res.Backup.Key = &proto.KeyResult{Same: len(got) == len(key) && subtle.ConstantTimeCompare(got, key) == 1}
	return res
}

// listKeys lists repo's keys, opened with pw.
func (r *Reconciler) listKeys(ctx context.Context, repo proto.Repo, pw []byte) ([]resticKey, error) {
	var out bytes.Buffer
	if _, err := r.Restic.Run(ctx, repo, pw, []string{"key", "list", "--json"}, nil, nil, &out); err != nil {
		return nil, err
	}
	var keys []resticKey
	if err := json.Unmarshal(out.Bytes(), &keys); err != nil {
		return nil, errors.New("restic's list of keys could not be read")
	}
	return keys, nil
}

// currentKey is the id of the key pw opens repo with.
func (r *Reconciler) currentKey(ctx context.Context, repo proto.Repo, pw []byte) (string, error) {
	keys, err := r.listKeys(ctx, repo, pw)
	if err != nil {
		return "", err
	}
	for _, k := range keys {
		if k.Current && proto.ValidResticKeyID(k.ID) {
			return k.ID, nil
		}
	}
	return "", errors.New("restic did not say which key opened the repository")
}

// wrongPassword reports whether err is restic refusing the password.
func wrongPassword(err error) bool {
	var ee *docker.ExitError
	return errors.As(err, &ee) && ee.Code == resticWrongPassword
}

// keyAdd adds the new key to the repository, opened with the current one.
// After a restart it may be there already: the new key is tried first, and
// when it opens the repository nothing is added a second time.
func (r *Reconciler) keyAdd(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte, say func(string)) proto.JobResult {
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	newKey, err := r.openBackupKey(b.NewWrapped)
	if err != nil {
		return fail("Could not open the new backup key on this server: %v", err)
	}
	defer clear(newKey)
	newPW := []byte(hex.EncodeToString(newKey))
	defer clear(newPW)
	kr := &proto.KeyResult{}
	say("Trying the new key first…")
	_, err = r.Restic.Run(ctx, b.Repo, newPW, []string{"cat", "config"}, nil, nil, io.Discard)
	switch {
	case err == nil:
		kr.Already = true
	case wrongPassword(err):
		say("Adding the new key…")
		if _, err := r.Restic.AddKey(ctx, b.Repo, pw, newPW, io.Discard); err != nil {
			return fail("Could not add the new key: %s", resticMessage(err))
		}
	default:
		return fail("%s", resticMessage(err))
	}
	if kr.NewID, err = r.currentKey(ctx, b.Repo, newPW); err != nil {
		return fail("The new key was added, but its id could not be read: %s", resticMessage(err))
	}
	if kr.OldID, err = r.currentKey(ctx, b.Repo, pw); err != nil {
		return fail("The current key's id could not be read: %s", resticMessage(err))
	}
	if kr.OldID == kr.NewID {
		return fail("The new key is the same as the current one.")
	}
	res.Backup.Key = kr
	return res
}

// proveTimeout bounds reading back one restore point.
const proveTimeout = 3 * time.Hour

// keyProve opens the repository with the key it was given alone (the new
// one), lists its restore points and reads back every file of the newest
// point of each part (database, volumes, settings): restic checks each
// piece it reads against its hash, so a point that reads back whole is one
// this key restores.
func (r *Reconciler) keyProve(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte, say func(string)) proto.JobResult {
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	say("Opening the storage with the new key alone…")
	var out bytes.Buffer
	if _, err := r.Restic.Run(ctx, b.Repo, pw, []string{"snapshots", "--json"}, nil, nil, &out); err != nil {
		if wrongPassword(err) {
			res.Backup.Key = &proto.KeyResult{Refused: true}
			return fail("The new key does not open this storage.")
		}
		return fail("%s", resticMessage(err))
	}
	var snaps []struct {
		ID   string    `json:"id"`
		Time time.Time `json:"time"`
		Tags []string  `json:"tags"`
	}
	if err := json.Unmarshal(out.Bytes(), &snaps); err != nil {
		return fail("restic's list of restore points could not be read.")
	}
	newest := map[string]int{}
	for i, s := range snaps {
		if !snapshotName.MatchString(s.ID) {
			continue
		}
		for _, t := range s.Tags {
			part, ok := strings.CutPrefix(t, "part:")
			if !ok {
				continue
			}
			if j, seen := newest[part]; !seen || s.Time.After(snaps[j].Time) {
				newest[part] = i
			}
		}
	}
	parts := make([]string, 0, len(newest))
	for p := range newest {
		parts = append(parts, p)
	}
	sort.Strings(parts)
	kr := &proto.KeyResult{Read: []string{}}
	for _, p := range parts {
		s := snaps[newest[p]]
		say("Reading back the newest " + p + " point (" + s.ID[:8] + ") with the new key…")
		pctx, cancel := context.WithTimeout(ctx, proveTimeout)
		_, err := r.Restic.Run(pctx, b.Repo, pw, []string{"dump", "--archive", "tar", s.ID, "/"}, nil, nil, io.Discard)
		cancel()
		if err != nil {
			res.Backup.Key = &proto.KeyResult{Refused: true}
			return fail("The newest %s point (%s) did not read back with the new key: %s", p, s.ID[:8], resticMessage(err))
		}
		kr.Read = append(kr.Read, fmt.Sprintf("%s %s from %s", p, s.ID[:8], s.Time.UTC().Format("2 Jan 15:04 UTC")))
	}
	res.Backup.Key = kr
	return res
}

// keyRemove removes the key KeyID, opened with the key it was given. The
// key that opens the repository is never removed: restic refuses that, and
// so does this, before asking.
func (r *Reconciler) keyRemove(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte, say func(string)) proto.JobResult {
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	if b.KeyID == "" && len(b.NewWrapped) > 0 {
		id, gone, err := r.keyOpenedBy(ctx, b.Repo, b.NewWrapped)
		if err != nil {
			return fail("%s", err.Error())
		}
		if gone {
			res.Backup.Key = &proto.KeyResult{Gone: true}
			return res
		}
		b.KeyID = id
	}
	if !proto.ValidResticKeyID(b.KeyID) {
		return fail("The job did not say which key to remove.")
	}
	keys, err := r.listKeys(ctx, b.Repo, pw)
	if err != nil {
		return fail("%s", resticMessage(err))
	}
	var found *resticKey
	for i := range keys {
		if keys[i].ID == b.KeyID || (len(b.KeyID) < len(keys[i].ID) && strings.HasPrefix(keys[i].ID, b.KeyID)) {
			found = &keys[i]
			break
		}
	}
	if found == nil {
		res.Backup.Key = &proto.KeyResult{Gone: true}
		return res
	}
	if found.Current {
		return fail("That is the key this storage was opened with, so it is not removed.")
	}
	say("Removing the key…")
	if _, err := r.Restic.Run(ctx, b.Repo, pw, []string{"key", "remove", found.ID}, nil, nil, io.Discard); err != nil {
		return fail("Could not remove the key: %s", resticMessage(err))
	}
	res.Backup.Key = &proto.KeyResult{}
	return res
}

// keyOpenedBy is the id of the key wrapped opens repo with; gone is true
// when it opens nothing there.
func (r *Reconciler) keyOpenedBy(ctx context.Context, repo proto.Repo, wrapped []byte) (id string, gone bool, err error) {
	key, err := r.openBackupKey(wrapped)
	if err != nil {
		return "", false, fmt.Errorf("could not open the key on this server: %w", err)
	}
	defer clear(key)
	pw := []byte(hex.EncodeToString(key))
	defer clear(pw)
	id, err = r.currentKey(ctx, repo, pw)
	if wrongPassword(err) {
		return "", true, nil
	}
	if err != nil {
		return "", false, errors.New(resticMessage(err))
	}
	return id, false, nil
}
