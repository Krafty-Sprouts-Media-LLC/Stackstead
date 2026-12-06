// Rebuilding a control server from its own backup (#782): the recovery kit
// gives restic's password, the master key and where the backups are; the
// storage's access keys come separately (the kit never holds them). The
// newest database dump and data folder from the same backup are put back on
// a new server, into an empty database and a data folder that has no master
// key yet, and the restored master key must be the kit's, or the restored
// secrets would not open. The installer runs this (install-control.sh
// --restore-from) before the control server first starts.
package backups

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Kit is what a platform recovery kit says.
type Kit struct {
	Key    string // restic's password: the platform key, in hex
	Master []byte // the master key
	Repo   string // where the backups are, as restic names it
}

// ParseKit reads a recovery kit as platformKit writes it.
func ParseKit(text string) (Kit, error) {
	var k Kit
	var master string
	for _, line := range strings.Split(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		name, value, ok := strings.Cut(line, ": ")
		if !ok {
			continue
		}
		value = strings.TrimSpace(value)
		switch {
		case strings.HasPrefix(name, "Platform backup key"):
			k.Key = value
		case strings.HasPrefix(name, "Master key"):
			master = value
		case strings.HasPrefix(name, "Where the backups are"):
			k.Repo = value
		}
	}
	if _, err := hex.DecodeString(k.Key); err != nil || len(k.Key) < 32 {
		return Kit{}, errors.New("the kit has no platform backup key: is this the recovery kit from Settings, Stackstead's own backup?")
	}
	m, err := base64.StdEncoding.DecodeString(master)
	if err != nil || len(m) != 32 {
		return Kit{}, errors.New("the kit's master key is missing or damaged")
	}
	k.Master = m
	if !strings.HasPrefix(k.Repo, "s3:") || strings.Contains(k.Repo, "YOUR-STORAGE") {
		return Kit{}, errors.New("the kit does not say where the backups are: Stackstead's own backup had no storage when it was made")
	}
	return k, nil
}

// platformSnapshot is one restore point as restic lists it.
type platformSnapshot struct {
	ID    string    `json:"id"`
	Time  time.Time `json:"time"`
	Tags  []string  `json:"tags"`
	Paths []string  `json:"paths"`
}

// pairWindow is how far apart one backup's database and files may be: they
// are made one after the other, within minutes.
const pairWindow = time.Hour

// choosePair picks the newest database dump at or before at (any time when
// at is zero) and the data folder made with it, within pairWindow.
func choosePair(snaps []platformSnapshot, at time.Time) (db, files platformSnapshot, err error) {
	var dbs, fs []platformSnapshot
	for _, s := range snaps {
		switch {
		case slices.Contains(s.Tags, "part:database"):
			dbs = append(dbs, s)
		case slices.Contains(s.Tags, "part:files"):
			fs = append(fs, s)
		}
	}
	slices.SortFunc(dbs, func(a, b platformSnapshot) int { return b.Time.Compare(a.Time) })
	for _, d := range dbs {
		if !at.IsZero() && d.Time.After(at) {
			continue
		}
		var best *platformSnapshot
		for i := range fs {
			gap := fs[i].Time.Sub(d.Time)
			if gap < 0 {
				gap = -gap
			}
			if gap <= pairWindow && (best == nil || gap < bestGap(*best, d)) {
				best = &fs[i]
			}
		}
		if best != nil {
			return d, *best, nil
		}
		if at.IsZero() {
			return platformSnapshot{}, platformSnapshot{}, fmt.Errorf("the newest database backup (%s) has no data folder backup from the same hour; pick an earlier one with --at", d.Time.UTC().Format("2006-01-02 15:04 UTC"))
		}
	}
	if len(dbs) == 0 {
		return platformSnapshot{}, platformSnapshot{}, errors.New("no backup of Stackstead itself was found in that storage")
	}
	return platformSnapshot{}, platformSnapshot{}, errors.New("no backup of both the database and the data folder was found at or before that time")
}

func bestGap(f, d platformSnapshot) time.Duration {
	g := f.Time.Sub(d.Time)
	if g < 0 {
		return -g
	}
	return g
}

// PlatformRestore puts a control server's own backup back.
type PlatformRestore struct {
	// Restic runs restic against repo with password (LocalRestic.Run).
	Restic func(ctx context.Context, repo proto.Repo, password []byte, args []string, stdin io.Reader, stdout io.Writer) (string, error)
	// DatabaseEmpty reports whether the database has no tables yet.
	DatabaseEmpty func(ctx context.Context) (bool, error)
	// LoadDump puts a pg_dump (custom format) into the database.
	LoadDump func(ctx context.Context, dump io.Reader) error
	DataDir  string
	Logf     func(string, ...any)
	// NoLock runs every restic call with --no-lock, so nothing is written
	// to the bucket: a rehearsal (#1307) reads the live backups.
	NoLock bool
}

// PlatformRestored says what was put back.
type PlatformRestored struct {
	At      time.Time // when the backup was made
	Version string    // the version that made it; empty for a backup older than the tag
}

// PlatformBackup is the backup a restore would use.
type PlatformBackup struct {
	At              time.Time
	Version         string // empty for a backup older than the tag
	Database, Files string // restic's snapshot ids
}

// versionOf reads a snapshot's version:<v> tag.
func versionOf(s platformSnapshot) string {
	for _, t := range s.Tags {
		if v, ok := strings.CutPrefix(t, "version:"); ok {
			return v
		}
	}
	return ""
}

// args puts --no-lock after restic's command when asked for.
func (p PlatformRestore) args(a ...string) []string {
	if p.NoLock {
		return append([]string{a[0], "--no-lock"}, a[1:]...)
	}
	return a
}

// Newest says which backup Run would restore (at or before at, the newest
// when zero) and which version made it, reading only the list of backups.
func (p PlatformRestore) Newest(ctx context.Context, kit Kit, repo proto.Repo, at time.Time) (PlatformBackup, error) {
	repo.URL = kit.Repo
	pw := []byte(kit.Key)
	defer clear(pw)
	db, files, err := p.choose(ctx, repo, pw, at)
	if err != nil {
		return PlatformBackup{}, err
	}
	return PlatformBackup{At: db.Time, Version: versionOf(db), Database: db.ID, Files: files.ID}, nil
}

func (p PlatformRestore) choose(ctx context.Context, repo proto.Repo, pw []byte, at time.Time) (db, files platformSnapshot, err error) {
	var out bytes.Buffer
	if _, err := p.Restic(ctx, repo, pw, p.args("snapshots", "--json", "--tag", "platform"), nil, &out); err != nil {
		return db, files, fmt.Errorf("could not list the backups (check the storage's access keys and the kit): %w", err)
	}
	var snaps []platformSnapshot
	if err := json.Unmarshal(out.Bytes(), &snaps); err != nil {
		return db, files, fmt.Errorf("could not read the list of backups: %w", err)
	}
	return choosePair(snaps, at)
}

// Run restores the backup at or before at (the newest when zero).
func (p PlatformRestore) Run(ctx context.Context, kit Kit, repo proto.Repo, at time.Time) (PlatformRestored, error) {
	repo.URL = kit.Repo
	pw := []byte(kit.Key)
	defer clear(pw)
	master := filepath.Join(p.DataDir, "master.key")
	if _, err := os.Stat(master); err == nil {
		return PlatformRestored{}, fmt.Errorf("%s already has a master key: restore only into a new installation, never over one in use", p.DataDir)
	}
	empty, err := p.DatabaseEmpty(ctx)
	if err != nil {
		return PlatformRestored{}, fmt.Errorf("could not check the database: %w", err)
	}
	if !empty {
		return PlatformRestored{}, errors.New("the database already has tables: restore only into a new, empty database")
	}
	db, files, err := p.choose(ctx, repo, pw, at)
	if err != nil {
		return PlatformRestored{}, err
	}
	if len(files.Paths) != 1 || !path.IsAbs(files.Paths[0]) { // restic's paths are always the Linux server's
		return PlatformRestored{}, fmt.Errorf("the data folder backup %s has unexpected paths %v", files.ID, files.Paths)
	}
	p.logf("Restoring the backup of %s (database %s, data folder %s)", db.Time.UTC().Format("2006-01-02 15:04 UTC"), db.ID, files.ID)
	// The data folder first: the master key in it is checked before the
	// database is touched.
	if _, err := p.Restic(ctx, repo, pw, p.args("restore", files.ID+":"+files.Paths[0], "--target", p.DataDir), nil, io.Discard); err != nil {
		return PlatformRestored{}, fmt.Errorf("could not restore the data folder: %w", err)
	}
	got, err := os.ReadFile(master)
	switch {
	case errors.Is(err, os.ErrNotExist):
		// A data folder backed up without it: the kit's goes in.
		if err := os.WriteFile(master, kit.Master, 0o600); err != nil {
			return PlatformRestored{}, fmt.Errorf("could not write the master key: %w", err)
		}
	case err != nil:
		return PlatformRestored{}, fmt.Errorf("could not read the restored master key: %w", err)
	case !bytes.Equal(got, kit.Master):
		return PlatformRestored{}, errors.New("the restored master key is not the kit's: this kit belongs to another installation or an older master key, and the restored secrets would not open. Nothing was put in the database")
	}
	pr, pw2 := io.Pipe()
	dumpErr := make(chan error, 1)
	go func() {
		_, err := p.Restic(ctx, repo, pw, p.args("dump", db.ID, "stackstead.dump"), nil, pw2)
		_ = pw2.CloseWithError(err)
		dumpErr <- err
	}()
	if err := p.LoadDump(ctx, pr); err != nil {
		_ = pr.CloseWithError(err)
		if derr := <-dumpErr; derr != nil {
			p.logf("reading the database backup also stopped: %s", Quiet(derr))
		}
		return PlatformRestored{}, fmt.Errorf("could not load the database backup: %w", err)
	}
	if err := <-dumpErr; err != nil {
		return PlatformRestored{}, fmt.Errorf("could not read the database backup: %w", err)
	}
	return PlatformRestored{At: db.Time, Version: versionOf(db)}, nil
}

func (p PlatformRestore) logf(format string, args ...any) {
	if p.Logf != nil {
		p.Logf(format, args...)
	}
}

// PgRestore loads a pg_dump (custom format) into the database at dsn, as
// its own user (no owners or grants from the old one), stopping at the first
// error. The password goes in pg_restore's environment, as PgDump's does.
func PgRestore(dsn string) func(ctx context.Context, dump io.Reader) error {
	return func(ctx context.Context, dump io.Reader) error {
		target, password := dsn, ""
		if u, err := url.Parse(dsn); err == nil && u.User != nil {
			password, _ = u.User.Password()
			u.User = url.User(u.User.Username())
			target = u.String()
		}
		cmd := exec.CommandContext(ctx, "pg_restore", "--no-owner", "--no-privileges", "--exit-on-error", "--single-transaction", "--dbname", target)
		// Its own words in English, which Quiet knows how to read (#1316).
		cmd.Env = append(os.Environ(), "PGPASSWORD="+password, "LC_ALL=C")
		cmd.Stdin = dump
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			if msg := errorFirst(strings.TrimSpace(stderr.String())); msg != "" {
				if !strings.HasPrefix(msg, "pg_restore:") {
					msg = "pg_restore: " + msg
				}
				return errors.New(msg)
			}
			return fmt.Errorf("pg_restore: %w", err)
		}
		return nil
	}
}
