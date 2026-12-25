package agent

// Backup jobs (proto/backup.go): make or share the workspace's backup key,
// check a storage, back up a service's parts, apply retention, and remove
// volumes a restore replaced. The key reaches this helper only wrapped to its
// own key pair (backupkey.go); it is opened in memory for one job and never
// written down. One backup, forget, restore or removal runs at a time per
// server, so backups never crowd the apps.

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/bucketrules"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/keywrap"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// backupTimeout ends a backup job that sets no timeout of its own.
const backupTimeout = 6 * time.Hour

// resticRepoMissing is restic's exit code for "no repository here".
const resticRepoMissing = 10

// snapshotName is restic's name for a snapshot (hex, short or full). Names
// reach restic as arguments, so nothing else passes.
var snapshotName = regexp.MustCompile(`^[0-9a-f]{8,64}$`)

// tagName is a tag a job may add or remove.
var tagName = regexp.MustCompile(`^[a-z][a-z0-9:-]{0,62}$`)

// isBackupKind reports whether a job is a backup job.
func isBackupKind(k proto.JobKind) bool {
	switch k {
	case proto.JobKeyMake, proto.JobKeyWrap, proto.JobStorageCheck, proto.JobBackup,
		proto.JobBackupForget, proto.JobBackupRestore, proto.JobVolumeRemove, proto.JobBackupTag, proto.JobBackupList,
		proto.JobPITRBase, proto.JobPITRDrop, proto.JobPITRRestore,
		proto.JobKeySame, proto.JobKeyAdd, proto.JobKeyProve, proto.JobKeyRemove:
		return true
	}
	return false
}

// queued reports whether a kind waits for the server's one backup slot. A
// restore to a second, which can replay for up to two hours, waits for a
// slot of its own instead, so nightly backups, base backups and drops never
// wait behind it.
func queued(k proto.JobKind) bool {
	switch k {
	case proto.JobBackup, proto.JobBackupForget, proto.JobBackupRestore, proto.JobVolumeRemove,
		proto.JobPITRBase, proto.JobPITRDrop, proto.JobKeyProve:
		return true
	}
	return false
}

// slotFor is the slot kind k waits for, or nil.
func (r *Reconciler) slotFor(k proto.JobKind) chan struct{} {
	switch {
	case queued(k):
		return r.backupSlot
	case k == proto.JobPITRRestore:
		return r.restoreSlot
	}
	return nil
}

// backupJob runs one backup job; logs (or nil) receives progress lines.
//
// Every one can be stopped by a JobCancel naming it: the control server sends
// one when a job has run past its time limit or its helper connection was
// lost, so a stuck job never keeps this server's one backup slot (#1950). A
// restore into a test copy is also stopped this way when someone stops it
// while it prepares (#866); it only ever writes into the copy's new volumes,
// never a live service's.
func (r *Reconciler) backupJob(ctx context.Context, j proto.Job, logs func(proto.JobLog) error) (out proto.JobResult) {
	ctx, stop := r.cancellable(ctx, j.ID)
	defer stop()
	waiting := false
	timeout := j.Timeout
	if timeout <= 0 {
		timeout = backupTimeout
	}
	defer func() {
		// Say plainly why a job that was stopped did not finish, rather than
		// the "context deadline exceeded" the tools underneath give.
		if out.OK || waiting {
			return
		}
		switch {
		case errors.Is(context.Cause(ctx), errJobCancelled):
			out.Message = "The control server stopped this job."
		case errors.Is(ctx.Err(), context.DeadlineExceeded):
			out.Message = "This job did not finish within its time limit of " + proto.LimitWords(timeout) + ", so the helper stopped it and freed the server's backup slot."
		}
	}()
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true, Backup: &proto.BackupResult{}}
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	b := j.Backup
	if b == nil {
		return fail("The job did not say what to back up.")
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	say := func(line string) {
		if logs != nil {
			_ = logs(proto.JobLog{JobID: j.ID, StepKey: string(j.Kind), Lines: []string{line}, At: r.Now()})
		}
	}
	if slot := r.slotFor(j.Kind); slot != nil {
		select {
		case slot <- struct{}{}:
			defer func() { <-slot }()
		case <-ctx.Done():
			waiting = true
			return fail("Another backup on this server took too long, so this one did not start.")
		}
	}

	switch j.Kind {
	case proto.JobKeyMake:
		key := make([]byte, 32)
		if _, err := rand.Read(key); err != nil {
			return fail("Could not make the backup key: %v", err)
		}
		defer clear(key)
		return r.wrapTo(res, key, b.WrapTo)
	case proto.JobVolumeRemove:
		vr, ok := r.resticDriver().(volumeRemover)
		if !ok {
			return fail("This helper cannot remove volumes.")
		}
		for _, v := range b.Volumes {
			if err := vr.RemoveVolume(ctx, v); err != nil {
				return fail("Could not remove the volume %s: %v", v, err)
			}
		}
		return res
	}

	key, err := r.openBackupKey(b.Wrapped)
	if err != nil {
		return fail("Could not open the backup key on this server: %v", err)
	}
	defer clear(key)
	if j.Kind == proto.JobKeyWrap {
		return r.wrapTo(res, key, b.WrapTo)
	}
	if j.Kind == proto.JobKeySame {
		return r.keySame(res, key, b.Candidate)
	}
	if j.Kind == proto.JobPITRBase || j.Kind == proto.JobPITRDrop || j.Kind == proto.JobPITRRestore {
		return r.pitrJob(ctx, res, j.Kind, b, key, say)
	}
	if r.Restic == nil {
		return fail("This server cannot run backups: Docker is not available.")
	}
	// restic reads its password as text, so the key goes as hex.
	pw := []byte(hex.EncodeToString(key))
	defer clear(pw)

	switch j.Kind {
	case proto.JobStorageCheck:
		say("Opening the storage…")
		return r.storageCheck(ctx, res, b.Repo, pw, b.OpenOnly)
	case proto.JobBackup:
		res = r.backupParts(ctx, res, b, pw, say)
		if res.OK && res.Backup != nil && len(b.Map) > 0 {
			res.Backup.MapError = r.writeMap(ctx, b.Repo, b.Map)
		}
		return res
	case proto.JobBackupForget:
		if b.Verify != "" && !verifyShare.MatchString(b.Verify) {
			return fail("%q is not a share of the data to check.", b.Verify)
		}
		say("Removing restore points past their keep date…")
		if _, err := r.forget(ctx, b, pw); err != nil {
			return fail("%s", resticMessage(err))
		}
		if b.Verify != "" {
			say("Reading back part of the stored data…")
			// The prune worked either way: a check that could not run is
			// said in Detail and tried again next week.
			if damage, err := r.verifyRepo(ctx, b, pw); err != nil {
				res.Detail = err.Error()
			} else {
				res.Backup = &proto.BackupResult{Damage: damage}
			}
		}
		return res
	case proto.JobBackupList:
		say("Listing the restore points…")
		listed, err := r.listAll(ctx, b.Repo, pw)
		if err != nil {
			return fail("%s", err.Error())
		}
		missing, renamed := proto.CheckPoints(listed, b.Check)
		res.Backup = &proto.BackupResult{Listed: true, Checked: true, Total: len(listed), Missing: missing, Renamed: renamed}
		return res
	case proto.JobBackupTag:
		// A point is found by its run tag: restic's tag command rewrites a
		// snapshot under a new name, which is read back and reported.
		var filter []string
		for _, t := range b.Tags {
			if !tagName.MatchString(t) {
				return fail("%q is not a tag a restore point can have.", t)
			}
			filter = append(filter, "--tag", t)
		}
		if (len(filter) == 0 && !snapshotName.MatchString(b.SnapshotID)) || len(b.TagAdd)+len(b.TagRemove) == 0 {
			return fail("The job did not say which restore point to mark.")
		}
		args := []string{"tag"}
		for _, t := range b.TagAdd {
			if !tagName.MatchString(t) {
				return fail("%q is not a tag a restore point can have.", t)
			}
			args = append(args, "--add", t)
		}
		for _, t := range b.TagRemove {
			if !tagName.MatchString(t) {
				return fail("%q is not a tag a restore point can have.", t)
			}
			args = append(args, "--remove", t)
		}
		if len(filter) > 0 {
			args = append(args, filter...)
		} else {
			args = append(args, "--", b.SnapshotID)
		}
		if _, err := r.Restic.Run(ctx, b.Repo, pw, args, nil, nil, io.Discard); err != nil {
			return fail("%s", resticMessage(err))
		}
		if len(filter) > 0 {
			var out bytes.Buffer
			if _, err := r.Restic.Run(ctx, b.Repo, pw, append([]string{"snapshots", "--json"}, filter...), nil, nil, &out); err != nil {
				return fail("The point was marked, but its new name could not be read: %s", resticMessage(err))
			}
			var snaps []struct {
				ID string `json:"id"`
			}
			_ = json.Unmarshal(out.Bytes(), &snaps)
			if len(snaps) == 1 && snapshotName.MatchString(snaps[0].ID) {
				res.Backup.SnapshotIDs = map[string]string{"tagged": snaps[0].ID}
			}
		}
		return res
	case proto.JobBackupRestore:
		return r.restoreJob(ctx, res, b, pw, say)
	case proto.JobKeyAdd:
		return r.keyAdd(ctx, res, b, pw, say)
	case proto.JobKeyProve:
		return r.keyProve(ctx, res, b, pw, say)
	case proto.JobKeyRemove:
		return r.keyRemove(ctx, res, b, pw, say)
	}
	return fail("This helper does not know the backup step %q.", j.Kind)
}

func (r *Reconciler) resticDriver() ResticDriver {
	if r.Restic == nil {
		return nil
	}
	return r.Restic.Driver
}

// openBackupKey opens the workspace key wrapped to this helper.
func (r *Reconciler) openBackupKey(wrapped []byte) ([]byte, error) {
	if len(wrapped) == 0 {
		return nil, errors.New("this server has not been given the key yet")
	}
	priv, err := LoadOrCreateBackupKey(r.StateDir)
	if err != nil {
		return nil, err
	}
	return keywrap.Unwrap(priv, wrapped)
}

// wrapTo wraps key to each public key, in order.
func (r *Reconciler) wrapTo(res proto.JobResult, key []byte, to [][]byte) proto.JobResult {
	for _, raw := range to {
		pub, err := keywrap.ParsePublic(raw)
		if err != nil {
			res.OK, res.Message = false, "A server's backup public key is not valid."
			return res
		}
		w, err := keywrap.Wrap(pub, key)
		if err != nil {
			res.OK, res.Message = false, "Could not wrap the backup key: "+err.Error()
			return res
		}
		res.Backup.Wraps = append(res.Backup.Wraps, w)
	}
	return res
}

// resticMessage is restic's own reason, for people: the last line it wrote
// to stderr, without "Fatal: ".
func resticMessage(err error) string {
	// restic backs up, restores and checks: the words name the tool.
	if m := docker.OutOfMemoryAs(err, "The backup tool"); m != "" {
		return m
	}
	var ee *docker.ExitError
	if errors.As(err, &ee) {
		lines := strings.Split(strings.TrimSpace(ee.Stderr), "\n")
		if last := strings.TrimSpace(lines[len(lines)-1]); last != "" {
			// With --json, restic says a fatal error as a JSON line.
			var m struct {
				Type    string `json:"message_type"`
				Message string `json:"message"`
			}
			if json.Unmarshal([]byte(last), &m) == nil && m.Type == "exit_error" && strings.TrimSpace(m.Message) != "" {
				last = strings.TrimSpace(m.Message)
			}
			return storageWords(strings.TrimPrefix(last, "Fatal: "))
		}
		return fmt.Sprintf("restic ended with exit code %d.", ee.Code)
	}
	return err.Error()
}

// storageCheck opens the repository, starting it when it is new, and
// measures it.
func (r *Reconciler) storageCheck(ctx context.Context, res proto.JobResult, repo proto.Repo, pw []byte, openOnly bool) proto.JobResult {
	_, err := r.Restic.Run(ctx, repo, pw, []string{"cat", "config"}, nil, nil, io.Discard)
	var ee *docker.ExitError
	missing := errors.As(err, &ee) && ee.Code == resticRepoMissing
	if missing && openOnly {
		res.OK, res.Message = false, "There are no backups in this storage to check the key against."
		return res
	}
	if missing {
		if _, err := r.Restic.Run(ctx, repo, pw, []string{"init"}, nil, nil, io.Discard); err != nil {
			res.OK, res.Message = false, "Could not start the backup store in this bucket: "+resticMessage(err)
			return res
		}
	} else if err != nil {
		res.OK, res.Message = false, resticMessage(err)
		return res
	}
	var out bytes.Buffer
	if _, err := r.Restic.Run(ctx, repo, pw, []string{"stats", "--mode", "raw-data", "--json"}, nil, nil, &out); err != nil {
		res.OK, res.Message = false, "Could not measure the storage: "+resticMessage(err)
		return res
	}
	var st struct {
		TotalSize int64 `json:"total_size"`
	}
	_ = json.Unmarshal(out.Bytes(), &st)
	res.Backup.RepoBytes = st.TotalSize
	// Read the bucket's expiry rules too: one that deletes under stackstead/
	// breaks backups without a sign. A slow answer does not fail the test.
	xctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	res.Backup.Expiry = bucketrules.Check(xctx, repo)
	return res
}

// writeMap writes the bucket's map beside the backups (#1097). It never
// fails the backup: the map only helps a person find it by hand. The
// answer is why it was not written, or "".
func (r *Reconciler) writeMap(ctx context.Context, repo proto.Repo, files []proto.BucketFile) string {
	put := r.PutMap
	if put == nil {
		put = bucketrules.PutFiles
	}
	mctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	if err := put(mctx, repo, files); err != nil {
		return err.Error()
	}
	return ""
}

// hostOf is the restic host a job's snapshots carry: the service's ID, so
// retention groups each service's parts apart.
func hostOf(b *proto.BackupJob) string {
	for _, t := range b.Tags {
		if id, ok := strings.CutPrefix(t, "service:"); ok {
			return id
		}
	}
	if b.Database != nil {
		return b.Database.ServiceID
	}
	return "stackstead"
}

func tagArgs(tags []string, extra ...string) []string {
	var out []string
	for _, t := range append(append([]string{}, tags...), extra...) {
		out = append(out, "--tag", t)
	}
	return out
}

// summary reads restic's --json backup output: the new snapshot, what it
// added, how many files it walked, and how many bytes it read.
func summary(out []byte) (id string, added, files, read int64) {
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		var m struct {
			Type       string `json:"message_type"`
			Snapshot   string `json:"snapshot_id"`
			DataAdded  int64  `json:"data_added"`
			TotalFiles int64  `json:"total_files_processed"`
			TotalBytes int64  `json:"total_bytes_processed"`
		}
		if json.Unmarshal(sc.Bytes(), &m) == nil && m.Type == "summary" {
			id, added, files, read = m.Snapshot, m.DataAdded, m.TotalFiles, m.TotalBytes
		}
	}
	return id, added, files, read
}

// countUserTables is how many base tables a PostgreSQL database holds,
// excluding system schemas.
const countUserTables = `select count(*) from information_schema.tables where table_schema not in ('pg_catalog','information_schema') and table_type='BASE TABLE'`

// backupParts backs up each part the job names, then applies retention.
func (r *Reconciler) backupParts(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte, say func(string)) proto.JobResult {
	res.Backup.SnapshotIDs = map[string]string{}
	host := hostOf(b)
	for _, part := range b.Parts {
		base := append([]string{"backup", "--json", "--host", host}, tagArgs(b.Tags, "part:"+part)...)
		var out bytes.Buffer
		var err error
		switch part {
		case "volumes":
			if len(b.Volumes) == 0 {
				continue
			}
			if b.Dump != nil {
				say("Dumping its database first…")
				how, derr := r.dumpBeforeCopy(ctx, b)
				if derr != nil {
					res.OK, res.Message = false, fmt.Sprintf("The database could not be dumped before its files were copied, so no restore point was made: %v", derr)
					return res
				}
				res.Backup.Dumped = how
			}
			say("Copying the volumes…")
			var mounts []docker.Mount
			for _, v := range b.Volumes {
				mounts = append(mounts, docker.Mount{Volume: v, Target: "/data/" + v, ReadOnly: true})
			}
			_, err = r.Restic.Run(ctx, b.Repo, pw, append(base, "/data"), mounts, nil, &out)
		case "database":
			say("Dumping the database…")
			if b.Database != nil && b.Database.Engine == proto.EngineClickHouse {
				// ClickHouse's own BACKUP, counted from the backup (#715).
				var saved *proto.BackupSaved
				var dbs []string
				if saved, dbs, err = r.backupClickHousePart(ctx, b, pw, base, &out); err == nil {
					res.Backup.Saved, res.Backup.Databases = saved, dbs
				}
				break
			}
			if b.Database != nil && proto.MySQLLike(b.Database.Engine) {
				// Counted from the dump itself as it streams (#96).
				var saved *proto.BackupSaved
				var dbs []string
				if saved, dbs, err = r.backupMySQLPart(ctx, b, pw, base, &out); err == nil {
					res.Backup.Saved, res.Backup.Databases = saved, dbs
				}
				break
			}
			if saved, cerr := r.countDatabase(ctx, b.Database); cerr != nil {
				res.OK, res.Message = false, fmt.Sprintf("The database could not be counted before the dump: %v", cerr)
				return res
			} else {
				res.Backup.Saved = &saved
			}
			err = r.backupDatabase(ctx, b, pw, base, &out)
			if err == nil && b.Database != nil && b.Database.Engine == "postgres" {
				res.Backup.Databases = b.Database.PGAll()
			}
		case "settings":
			say("Saving the settings…")
			_, err = r.Restic.Run(ctx, b.Repo, pw, append(base, "--stdin", "--stdin-filename", "settings.json"), nil, bytes.NewReader(b.Settings), &out)
		default:
			res.OK, res.Message = false, fmt.Sprintf("A backup has no part called %q.", part)
			return res
		}
		if err != nil {
			res.OK, res.Message = false, fmt.Sprintf("The %s backup failed: %s", part, resticMessage(err))
			return res
		}
		id, added, files, read := summary(out.Bytes())
		if id == "" {
			res.OK, res.Message = false, fmt.Sprintf("The %s backup ended without saying which restore point it made.", part)
			return res
		}
		res.Backup.SnapshotIDs[part] = id
		res.Backup.Bytes += added
		res.Backup.SourceBytes += read
		if part == "volumes" {
			res.Backup.LiveDB = r.liveDatabase(ctx, b.Repo, pw, id)
			res.Backup.SQLite = res.Backup.LiveDB != ""
			res.Backup.Saved = &proto.BackupSaved{Files: files}
		}
	}
	if b.Keep != nil {
		say("Removing restore points past their keep date…")
		forgotten, err := r.forget(ctx, b, pw)
		if err != nil {
			// The backup itself is safe; retention runs again next time.
			res.Detail = "Retention did not run: " + resticMessage(err)
		}
		res.Backup.Forgotten = forgotten
	}
	return res
}

// countDatabase counts PostgreSQL tables or Redis keys before the dump.
func (r *Reconciler) countDatabase(ctx context.Context, db *proto.DBRef) (proto.BackupSaved, error) {
	if db == nil {
		return proto.BackupSaved{}, errors.New("the job did not name the database")
	}
	switch db.Engine {
	case "postgres":
		n, err := r.postgresTables(ctx, db)
		return proto.BackupSaved{Tables: n}, err
	case proto.EngineRedis, proto.EngineValkey:
		n, err := r.redisKeys(ctx, db.ServiceID)
		return proto.BackupSaved{Keys: n}, err
	default:
		return proto.BackupSaved{}, fmt.Errorf("counting %s databases is not supported yet", db.Engine)
	}
}

// postgresTables counts user tables in the running database (system schemas skipped).
func (r *Reconciler) postgresTables(ctx context.Context, db *proto.DBRef) (int64, error) {
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return 0, errors.New("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, db.ServiceID)
	if err != nil {
		return 0, errors.New("the database is not running, so it can't be counted")
	}
	// Every database of the part (#733), so a restore that lost one's tables
	// does not pass its test.
	var total int64
	for _, d := range db.PGAll() {
		var out bytes.Buffer
		if _, err := ex.ExecIn(ctx, name, []string{"psql", "-U", db.PGUser(), "-d", d, "-tA", "-c", countUserTables}, nil, &out); err != nil {
			return 0, err
		}
		n, err := strconv.ParseInt(strings.TrimSpace(out.String()), 10, 64)
		if err != nil {
			return 0, err
		}
		total += n
	}
	return total, nil
}

// backupDatabase streams the database's dump from its own container into
// restic. A dump that fails part way makes the backup fail: restic only
// saves a snapshot once its input ends whole.
func (r *Reconciler) backupDatabase(ctx context.Context, b *proto.BackupJob, pw []byte, base []string, out io.Writer) error {
	if b.Database == nil {
		return errors.New("the job did not name the database")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return errors.New("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, b.Database.ServiceID)
	if err != nil {
		return errors.New("the database is not running, so it can't be dumped")
	}
	var cmd []string
	file := "database.dump"
	switch b.Database.Engine {
	case "postgres":
		if len(b.Database.Also) > 0 {
			// More than one database: one file holds them all (#733).
			return r.backupPGBundle(ctx, b, pw, base, execIn(ex, name), out)
		}
		cmd = []string{"pg_dump", "-U", b.Database.PGUser(), "-d", b.Database.PGName(), "--format=custom"}
	case proto.EngineRedis, proto.EngineValkey:
		// The password stays inside the container: read from its own config.
		cmd = []string{"sh", "-c", redisAuth + proto.RedisCLIShell + " --rdb -"}
		file = "database.rdb"
	default:
		return fmt.Errorf("backing up %s databases is not supported yet", b.Database.Engine)
	}
	pr, pwr := io.Pipe()
	go func() {
		stderr, err := ex.ExecIn(ctx, name, cmd, nil, pwr)
		if err != nil {
			if s := strings.TrimSpace(stderr); s != "" {
				err = fmt.Errorf("%s (%w)", s, err)
			}
			_ = pwr.CloseWithError(err)
			return
		}
		_ = pwr.Close()
	}()
	_, err = r.Restic.Run(ctx, b.Repo, pw, append(base, "--stdin", "--stdin-filename", file), nil, pr, out)
	_ = pr.CloseWithError(io.ErrClosedPipe) // a dump still writing stops
	return err
}

// backupPGBundle streams every database of a PostgreSQL part, as one
// databases.tar, into restic. As with one dump, a dump that fails makes the
// backup fail.
func (r *Reconciler) backupPGBundle(ctx context.Context, b *proto.BackupJob, pw []byte, base []string, exec DBExec, out io.Writer) error {
	if err := pgEnsureAlso(ctx, exec, b.Database.PGUser(), b.Database.PGName(), b.Database.Also); err != nil {
		return err
	}
	pr, pwr := io.Pipe()
	go func() {
		_ = pwr.CloseWithError(pgDumpBundle(ctx, exec, b.Database.PGUser(), b.Database.PGAll(), pwr))
	}()
	_, err := r.Restic.Run(ctx, b.Repo, pw, append(base, "--stdin", "--stdin-filename", pgBundleFile), nil, pr, out)
	_ = pr.CloseWithError(io.ErrClosedPipe)
	return err
}

// verifyShare is a share of the data for restic check, as "n/m".
var verifyShare = regexp.MustCompile(`^[1-9][0-9]{0,2}/[1-9][0-9]{0,2}$`)

// verifyRepo reads back one share of a repository's data (#601). Damage
// restic finds is returned as words; a check that could not run (another
// server held the lock past the wait, the storage unreachable) is an error,
// so it is tried again next week and not reported as damage.
func (r *Reconciler) verifyRepo(ctx context.Context, b *proto.BackupJob, pw []byte) (string, error) {
	_, err := r.Restic.Run(ctx, b.Repo, pw, []string{"check", "--read-data-subset", b.Verify}, nil, nil, io.Discard)
	if err == nil {
		return "", nil
	}
	// restic check exits 1 when it found damage; other codes (11: no lock,
	// 10: no repository) and errors before it ran are not damage.
	var ee *docker.ExitError
	if errors.As(err, &ee) && ee.Code == 1 && !strings.Contains(ee.Stderr, "lock") {
		return "The stored data is damaged: " + resticMessage(err), nil
	}
	return "", fmt.Errorf("the storage check could not run: %s", resticMessage(err))
}

// liveDBFiles are file names only a database engine's data folder holds
// (#599): people run MySQL or MongoDB as apps, since Stackstead's own
// databases are PostgreSQL and Redis, and their files copied while they
// run may not start again.
var liveDBFiles = map[string]string{
	"ibdata1": "MySQL", "ib_logfile0": "MySQL", "#innodb_redo": "MySQL", "mysql.ibd": "MySQL",
	"WiredTiger": "MongoDB", "WiredTiger.wt": "MongoDB", "mongod.lock": "MongoDB",
	"PG_VERSION": "PostgreSQL",
	// ClickHouse's data folder (#2061): its parts merge in the background.
	"preprocessed_configs": "ClickHouse", "format_schemas": "ClickHouse",
}

// liveDBEngine names the engine a file name belongs to, or "".
func liveDBEngine(name string) string {
	if e := liveDBFiles[name]; e != "" {
		return e
	}
	l := strings.ToLower(name)
	if strings.HasSuffix(l, ".db") || strings.HasSuffix(l, ".sqlite") || strings.HasSuffix(l, ".sqlite3") {
		return "SQLite"
	}
	return ""
}

// sqliteWriter notices a database engine's file in restic's ls --json
// output, without keeping the listing. A server engine wins over SQLite:
// its files are the likelier to be caught mid-write.
type sqliteWriter struct {
	buf    []byte
	engine string
}

func (w *sqliteWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		var n struct {
			Type string `json:"struct_type"`
			Name string `json:"name"`
		}
		if json.Unmarshal(w.buf[:i], &n) == nil && n.Type == "node" {
			if e := liveDBEngine(n.Name); e != "" && (w.engine == "" || w.engine == "SQLite") {
				w.engine = e
			}
		}
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

// liveDatabase names the database engine whose files a volumes snapshot
// holds, or "".
func (r *Reconciler) liveDatabase(ctx context.Context, repo proto.Repo, pw []byte, snapshot string) string {
	w := &sqliteWriter{}
	if _, err := r.Restic.Run(ctx, repo, pw, []string{"ls", "--json", snapshot}, nil, nil, w); err != nil {
		return ""
	}
	return w.engine
}

// waitOf is how long a job that removes restore points waits for the storage
// to itself: a prune, once a week, its turn; anything else runs again soon.
func waitOf(b *proto.BackupJob) string {
	if b.Prune {
		return lockWait
	}
	return shortLockWait
}

// forget applies retention to the job's service (or the platform), keeping
// points kept for good and undo points; prune frees space when asked. A
// retention forget runs with --json and returns the full names of the
// restore points it removed (#1169); a forget by name returns none.
func (r *Reconciler) forget(ctx context.Context, b *proto.BackupJob, pw []byte) ([]string, error) {
	if len(b.ForgetIDs) > 0 {
		args := []string{"forget"}
		if b.Prune {
			args = append(args, "--prune")
		}
		args = append(args, "--")
		for _, id := range b.ForgetIDs {
			if !snapshotName.MatchString(id) {
				return nil, fmt.Errorf("%q is not a restore point's name", id)
			}
			args = append(args, id)
		}
		_, err := r.Restic.RunAlone(ctx, b.Repo, pw, args, waitOf(b), io.Discard)
		return nil, err
	}
	if b.All {
		return r.forgetAll(ctx, b, pw)
	}
	if b.Keep == nil {
		if !b.Prune {
			// Without rules, forget would keep only points kept for good.
			return nil, errors.New("the job gave no rule for which restore points to keep")
		}
		_, err := r.Restic.RunAlone(ctx, b.Repo, pw, []string{"prune"}, waitOf(b), io.Discard)
		return nil, err
	}
	args := []string{"forget", "--json"}
	for _, t := range b.Tags {
		if strings.HasPrefix(t, "service:") || t == "platform" {
			args = append(args, "--tag", t)
		}
	}
	if k := b.Keep; k != nil {
		for _, kv := range []struct {
			flag string
			n    int
		}{{"--keep-hourly", k.Hourly}, {"--keep-daily", k.Daily}, {"--keep-weekly", k.Weekly}, {"--keep-monthly", k.Monthly}} {
			if kv.n > 0 {
				args = append(args, kv.flag, strconv.Itoa(kv.n))
			}
		}
	}
	args = append(args, "--keep-tag", "keep", "--keep-tag", "undo")
	if b.Prune {
		args = append(args, "--prune")
	}
	var out bytes.Buffer
	if _, err := r.Restic.RunAlone(ctx, b.Repo, pw, args, waitOf(b), &out); err != nil {
		return nil, err
	}
	return removedOf(out.Bytes()), nil
}

// forgetAll forgets every restore point carrying one of the job's
// service: tags, kept for good and undo points included (#1170). The names
// come from restic's listing now, so a name the control server recorded
// and restic has since changed cannot leave a point behind. Without a
// service: tag it refuses: it would remove every point in the storage.
func (r *Reconciler) forgetAll(ctx context.Context, b *proto.BackupJob, pw []byte) ([]string, error) {
	var filter []string
	for _, t := range b.Tags {
		if strings.HasPrefix(t, "service:") && tagName.MatchString(t) {
			filter = append(filter, "--tag", t)
		}
	}
	if len(filter) == 0 {
		return nil, errors.New("the job named no part to remove restore points of")
	}
	var out bytes.Buffer
	if _, err := r.Restic.Run(ctx, b.Repo, pw, append([]string{"snapshots", "--json"}, filter...), nil, nil, &out); err != nil {
		return nil, err
	}
	var snaps []struct {
		ID string `json:"id"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &snaps); err != nil {
		return nil, fmt.Errorf("restic's list of restore points could not be read: %w", err)
	}
	args := []string{"forget"}
	if b.Prune {
		args = append(args, "--prune")
	}
	args = append(args, "--")
	var names []string
	for _, s := range snaps {
		if snapshotName.MatchString(s.ID) {
			names = append(names, s.ID)
		}
	}
	if len(names) == 0 {
		return nil, nil
	}
	if _, err := r.Restic.RunAlone(ctx, b.Repo, pw, append(args, names...), waitOf(b), io.Discard); err != nil {
		return nil, err
	}
	return names, nil
}

// listAll is every restore point in the repository, by full name with the
// run of its run: tag, for the control server's reconcile (#1217). It is all
// or nothing: anything restic says on stderr (a snapshot it could not load,
// a cache warning) or a listing that does not read fails it, so a partial
// listing never makes a point that exists look gone. restic's line saying
// it waits for another's lock is no warning (#1223).
func (r *Reconciler) listAll(ctx context.Context, repo proto.Repo, pw []byte) ([]proto.ListedPoint, error) {
	var out bytes.Buffer
	stderr, err := r.Restic.Run(ctx, repo, pw, []string{"snapshots", "--json"}, nil, nil, &out)
	if err != nil {
		return nil, errors.New(resticMessage(err))
	}
	for _, line := range strings.Split(stderr, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "repo already locked, waiting up to ") {
			return nil, fmt.Errorf("restic warned while listing the restore points, so the list may be incomplete: %s", line)
		}
	}
	var snaps []struct {
		ID   string   `json:"id"`
		Tags []string `json:"tags"`
	}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &snaps); err != nil {
		return nil, fmt.Errorf("restic's list of restore points could not be read: %w", err)
	}
	listed := make([]proto.ListedPoint, 0, len(snaps))
	for _, s := range snaps {
		if !snapshotName.MatchString(s.ID) {
			continue
		}
		p := proto.ListedPoint{Name: s.ID}
		for _, t := range s.Tags {
			if id, ok := strings.CutPrefix(t, "run:"); ok {
				p.Run = id
			}
		}
		listed = append(listed, p)
	}
	return listed, nil
}

// removedOf reads the full names of the restore points restic's
// forget --json answer removed: one JSON array of groups, each with what
// it kept and what it removed. Other lines (prune's words) are skipped, and
// only what reads as a restore point's name is returned.
func removedOf(out []byte) []string {
	var names []string
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 64<<10), 64<<20)
	for sc.Scan() {
		line := bytes.TrimSpace(sc.Bytes())
		if len(line) == 0 || line[0] != '[' {
			continue
		}
		var groups []struct {
			Remove []struct {
				ID string `json:"id"`
			} `json:"remove"`
		}
		if json.Unmarshal(line, &groups) != nil {
			continue
		}
		for _, g := range groups {
			for _, s := range g.Remove {
				if snapshotName.MatchString(s.ID) {
					names = append(names, s.ID)
				}
			}
		}
	}
	return names
}

// backupHoldMost is how long a running backup may keep a new version waiting:
// a server that always has one still updates.
const backupHoldMost = 2 * time.Hour

// BackupHold answers whether a new version should wait for the backup, restore
// or clean-up that runs now. It is asked each time the version is offered, and
// counts backupHoldMost from the first time it said to wait.
func (r *Reconciler) BackupHold(now func() time.Time) func() string {
	var mu sync.Mutex
	var since time.Time
	return func() string {
		mu.Lock()
		defer mu.Unlock()
		if len(r.backupSlot) == 0 && len(r.restoreSlot) == 0 {
			since = time.Time{}
			return ""
		}
		if since.IsZero() {
			since = now()
		}
		if now().Sub(since) >= backupHoldMost {
			return ""
		}
		return "A backup runs on this server, so the helper updates once it is done."
	}
}
