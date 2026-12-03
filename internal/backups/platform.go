package backups

// The platform's own backup (design, section 9): every hour the control
// server backs up its database (pg_dump) and its data folder (the sealed
// secrets, the CA, the master key) to a storage the instance admin sets, with
// a platform key sealed by the master key. Retention keeps 48 hourly and 30
// daily points. The instance admin's recovery kit holds the platform key and
// the master key, without which a restored database's secrets can't be
// opened. It shows as "Stackstead itself" in the backups hub, for instance
// admins only, and its failures reach the installation's own channels.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// platformAAD seals the platform key.
const platformAAD = "platform-backup"

// How often, and how many points are kept.
const (
	platformEvery = time.Hour
	platformFresh = 2 * time.Hour
)

// PlatformNotifier hears about the platform's own backup.
type PlatformNotifier interface {
	PlatformFailing(ctx context.Context, reason string)
	PlatformRecovered(ctx context.Context)
}

// Platform backs up the control server itself.
type Platform struct {
	Pool          *pgxpool.Pool
	Box           *secrets.Box
	DataDir       string
	MasterKeyPath string
	// Restic runs restic on this machine (LocalRestic.Run).
	Restic func(ctx context.Context, repo proto.Repo, password []byte, args []string, stdin io.Reader, stdout io.Writer) (string, error)
	// Dump streams the control server's database (PgDump).
	Dump   func(ctx context.Context) (io.ReadCloser, error)
	Now    func() time.Time
	Logf   func(string, ...any)
	Notify PlatformNotifier
	// Expiry reads the bucket's lifecycle rules (bucketrules.Check); nil
	// leaves them unread, as in tests that have no bucket (#777).
	Expiry func(ctx context.Context, repo proto.Repo) *proto.ExpiryCheck
	// PutMap writes the bucket's map beside the backup (#1097,
	// bucketrules.PutFiles); nil writes none.
	PutMap func(ctx context.Context, repo proto.Repo, files []proto.BucketFile) error
	// Version is this control server's version, tagged on each backup
	// (version:<v>) so a rehearsal installs the version that made it (#1307).
	Version string
}

func (p *Platform) now() time.Time {
	if p.Now != nil {
		return p.Now()
	}
	return time.Now()
}

func (p *Platform) logf(format string, args ...any) {
	if p.Logf != nil {
		p.Logf(format, args...)
	}
}

// config is the platform's storage and key, when it is set up.
func (p *Platform) config(ctx context.Context, q db.Querier) (Storage, []byte, bool, error) {
	var storage *uuid.UUID
	var sealed []byte
	var enabled bool
	err := q.QueryRow(ctx, `select storage_id, key_sealed, enabled from instance_backup where id = 1`).Scan(&storage, &sealed, &enabled)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (!enabled || storage == nil || sealed == nil) {
		return Storage{}, nil, false, nil
	}
	if err != nil {
		return Storage{}, nil, false, err
	}
	st, err := GetStorage(ctx, q, uuid.Nil, *storage)
	if err != nil {
		return Storage{}, nil, false, err
	}
	key, err := p.Box.Open(sealed, platformAAD)
	if err != nil {
		return Storage{}, nil, false, errors.New("the platform backup key could not be opened with this master key")
	}
	return st, key, true, nil
}

func (p *Platform) repo(st Storage) (proto.Repo, error) {
	secret, err := p.Box.Open(st.SecretSealed, storageAAD(st.ID))
	if err != nil {
		return proto.Repo{}, errors.New("the storage's secret key could not be opened; save it again")
	}
	return RepoFor(st, uuid.Nil, string(secret)), nil
}

// Run backs up every hour until ctx ends.
func (p *Platform) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if err := p.Tick(ctx); err != nil && ctx.Err() == nil {
			p.logf("platform backup: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// ErrNoPlatformBackup is an installation with no storage set for
// Stackstead's own backup.
var ErrNoPlatformBackup = errors.New("there is no backup of Stackstead to go back to")

// Tick backs up when the last backup is an hour old.
func (p *Platform) Tick(ctx context.Context) error {
	st, _, ok, err := p.config(ctx, p.Pool)
	if err != nil || !ok {
		return err
	}
	var last *time.Time
	if err := p.Pool.QueryRow(ctx, `select max(queued_at) from backup_runs where workspace_id is null and service_id is null and storage_id = $1`, st.ID).Scan(&last); err != nil {
		return err
	}
	if last != nil && p.now().Sub(*last) < platformEvery {
		return nil
	}
	if err := p.BackUp(ctx, "schedule"); err != nil && !errors.Is(err, errBackupFailed) {
		return err
	}
	return nil
}

// errBackupFailed marks a backup that ran and failed: the alert is raised.
var errBackupFailed = errors.New("backup failed")

// BackUp backs Stackstead up now, both parts (its database and its data
// folder), whatever the schedule; trigger is recorded on the runs
// ("schedule", "update"). A failed part raises the usual alert and is
// returned as an error naming it.
func (p *Platform) BackUp(ctx context.Context, trigger string) error {
	st, key, ok, err := p.config(ctx, p.Pool)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNoPlatformBackup
	}
	now := p.now()
	repo, err := p.repo(st)
	if err != nil {
		p.failing(ctx, sentence(err))
		return fmt.Errorf("%w: %s", errBackupFailed, sentence(err))
	}
	pw := []byte(hex.EncodeToString(key))
	defer clear(pw)
	base := []string{"backup", "--json", "--host", "stackstead", "--tag", "platform"}
	if p.Version != "" {
		base = append(base, "--tag", "version:"+p.Version)
	}
	base = slices.Clip(base) // each part appends its own arguments to a copy
	failed := ""
	for _, part := range []string{PartDatabase, "files"} {
		r := Run{StorageID: st.ID, Part: part, Trigger: trigger, Status: RunRunning, QueuedAt: now}
		if _, err := QueueRun(ctx, p.Pool, &r); err != nil {
			return err
		}
		var out bytes.Buffer
		var err error
		if part == PartDatabase {
			var dump io.ReadCloser
			if dump, err = p.Dump(ctx); err == nil {
				_, err = p.Restic(ctx, repo, pw, append(base, "--tag", "part:database", "--stdin", "--stdin-filename", "stackstead.dump"), dump, &out)
				_ = dump.Close()
			}
		} else {
			args := append(base, "--tag", "part:files")
			for _, skip := range []string{"downloads", "tools", "restic-cache"} {
				args = append(args, "--exclude", filepath.Join(p.DataDir, skip))
			}
			_, err = p.Restic(ctx, repo, pw, append(args, p.DataDir), nil, &out)
		}
		id, added := summary(out.Bytes())
		switch {
		case err != nil:
			failed = fmt.Sprintf("The %s backup failed: %s", part, sentence(err))
			_ = FinishRunAt(ctx, p.Pool, r.ID, RunFailed, failed, "", 0, p.now())
			// A point saved from a broken input must not stay as the newest.
			if snapshotName.MatchString(id) {
				if _, ferr := p.Restic(ctx, repo, pw, []string{"forget", "--", id}, nil, io.Discard); ferr != nil {
					p.logf("platform backup: could not remove the incomplete point %s: %v", id, ferr)
				}
			}
		case !snapshotName.MatchString(id):
			failed = "restic did not say which restore point it made."
			_ = FinishRunAt(ctx, p.Pool, r.ID, RunFailed, failed, "", 0, p.now())
		default:
			_ = FinishRunAt(ctx, p.Pool, r.ID, RunSucceeded, "", id, added, p.now())
		}
	}
	if failed != "" {
		p.failing(ctx, failed)
		return fmt.Errorf("%w: %s", errBackupFailed, failed)
	}
	if _, err := p.Restic(ctx, repo, pw, []string{"forget", "--tag", "platform", "--host", "stackstead", "--keep-hourly", "48",
		"--keep-daily", "30", "--keep-tag", "keep", "--prune"}, nil, io.Discard); err != nil {
		p.logf("platform backup: retention did not run: %v", err)
		_ = SetCleanupError(ctx, p.Pool, st.ID, "Removing old restore points did not run: "+sentence(err))
	} else {
		_ = SetCleanupError(ctx, p.Pool, st.ID, "")
	}
	if p.PutMap != nil {
		// Only a help to find the backup by hand: the backup is safe without it.
		mctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		if err := p.PutMap(mctx, repo, PlatformMap(st, repo.URL)); err != nil {
			p.logf("platform backup: the bucket map was not written: %v", err)
		}
		cancel()
	}
	if p.Notify != nil {
		p.Notify.PlatformRecovered(ctx)
	}
	return nil
}

// PlatformMap is the bucket's map beside Stackstead's own backup (#1097):
// the storage's README and the platform folder's.
func PlatformMap(st Storage, repo string) []proto.BucketFile {
	var b strings.Builder
	b.WriteString("Stackstead's own backup: the control server\n\n")
	fmt.Fprintf(&b, "This folder: %s\n\n", placeOf(st, "stackstead/platform"))
	b.WriteString("A restic repository (https://restic.net) with, every hour, the control server's\n")
	b.WriteString("database (tag part:database, the file stackstead.dump) and its data folder with\n")
	b.WriteString("the sealed secrets (tag part:files). Its password is the platform backup key, in\n")
	b.WriteString("the platform recovery kit with the master key that opens the restored secrets.\n\n")
	b.WriteString("To restore by hand, install restic, then on Linux or macOS:\n\n")
	if st.Region != "" {
		fmt.Fprintf(&b, "  export AWS_DEFAULT_REGION=%s\n", st.Region)
	}
	fmt.Fprintf(&b, "  export AWS_ACCESS_KEY_ID=%s\n", st.AccessKeyID)
	b.WriteString("  export AWS_SECRET_ACCESS_KEY='the storage's secret key'\n")
	b.WriteString("  export RESTIC_PASSWORD='the platform backup key from the recovery kit'\n")
	fmt.Fprintf(&b, "  restic -r %s snapshots --tag platform\n", repo)
	fmt.Fprintf(&b, "  restic -r %s dump latest --tag part:database stackstead.dump > stackstead.dump   # then pg_restore it into a new database\n", repo)
	fmt.Fprintf(&b, "  restic -r %s restore latest --tag part:files --target /   # the data folder, with the sealed secrets\n", repo)
	b.WriteString("\nThen install Stackstead with the same data folder and database, and save the\nmaster key from the recovery kit as master.key in the data folder.\n")
	return []proto.BucketFile{
		{Key: "stackstead/README.txt", Body: []byte(topReadme)},
		{Key: "stackstead/platform/README.txt", Body: []byte(b.String())},
	}
}

// Configured reports whether a storage is set for Stackstead's own backup.
func (p *Platform) Configured(ctx context.Context) (bool, error) {
	_, _, ok, err := p.config(ctx, p.Pool)
	return ok, err
}

// BackedUpWithin reports whether both parts of Stackstead's own backup
// succeeded within d.
func (p *Platform) BackedUpWithin(ctx context.Context, d time.Duration) (bool, error) {
	st, _, ok, err := p.config(ctx, p.Pool)
	if err != nil || !ok {
		return false, err
	}
	var parts int
	err = p.Pool.QueryRow(ctx, `select count(distinct part) from backup_runs where workspace_id is null and service_id is null
		and storage_id = $1 and status = 'succeeded' and finished_at > $2
		and not exists (select 1 from backup_runs f where f.workspace_id is null and f.service_id is null and f.storage_id = $1
			and f.status = 'failed' and f.finished_at > $2)`, st.ID, p.now().Add(-d)).Scan(&parts)
	return parts >= 2, err
}

func (p *Platform) failing(ctx context.Context, reason string) {
	p.logf("platform backup: %s", reason)
	if p.Notify != nil {
		p.Notify.PlatformFailing(ctx, reason)
	}
}

// PgDump streams a PostgreSQL database with pg_dump. The password goes in
// pg_dump's environment, not its command line.
func PgDump(dsn string) func(ctx context.Context) (io.ReadCloser, error) {
	return func(ctx context.Context) (io.ReadCloser, error) {
		target, password := dsn, ""
		if u, err := url.Parse(dsn); err == nil && u.User != nil {
			password, _ = u.User.Password()
			u.User = url.User(u.User.Username())
			target = u.String()
		}
		cmd := exec.CommandContext(ctx, "pg_dump", "--format=custom", "--dbname", target)
		cmd.Env = append(os.Environ(), "PGPASSWORD="+password)
		out, err := cmd.StdoutPipe()
		if err != nil {
			return nil, err
		}
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			return nil, fmt.Errorf("pg_dump did not start: %w", err)
		}
		return &dumpReader{ReadCloser: out, cmd: cmd, stderr: &stderr}, nil
	}
}

// dumpReader fails the read at the end when pg_dump failed, so a broken
// dump never passes for a whole one.
type dumpReader struct {
	io.ReadCloser
	cmd    *exec.Cmd
	stderr *bytes.Buffer
	done   bool
}

func (d *dumpReader) Read(b []byte) (int, error) {
	n, err := d.ReadCloser.Read(b)
	if errors.Is(err, io.EOF) && !d.done {
		d.done = true
		if werr := d.cmd.Wait(); werr != nil {
			return n, fmt.Errorf("pg_dump failed: %s", strings.TrimSpace(d.stderr.String()))
		}
	}
	return n, err
}

func (d *dumpReader) Close() error {
	_ = d.ReadCloser.Close()
	if !d.done {
		d.done = true
		_ = d.cmd.Wait()
	}
	return nil
}

// PlatformCoverage is the platform's row in the backups hub.
func PlatformCoverage(ctx context.Context, q db.Querier, now time.Time) (ServiceCoverage, error) {
	c := ServiceCoverage{Name: "Stackstead itself", Kind: "platform", Parts: []PartCoverage{}}
	var storage *uuid.UUID
	var enabled bool
	err := q.QueryRow(ctx, `select storage_id, enabled from instance_backup where id = 1`).Scan(&storage, &enabled)
	if errors.Is(err, pgx.ErrNoRows) || err == nil && (!enabled || storage == nil) {
		c.State, c.Reason = StateNone, "Not backed up: choose a storage for Stackstead's own backup in Settings, This installation."
		if err == nil && storage != nil {
			// A storage is kept but the backup is off: a rebuilt control server (#782).
			c.Reason = "Off since this control server was rebuilt: once you are sure it is now your control server, test the storage again to turn it on."
		}
		return c, nil
	}
	if err != nil {
		return c, err
	}
	failing, reason := false, ""
	for _, part := range []string{PartDatabase, "files"} {
		pc := PartCoverage{Part: part, Wanted: 1}
		var status, why string
		var at time.Time
		err := q.QueryRow(ctx, `select status, reason, finished_at from backup_runs where workspace_id is null and service_id is null
			and storage_id = $1 and part = $2 and finished_at is not null order by finished_at desc limit 1`, *storage, part).Scan(&status, &why, &at)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return c, err
		}
		var lastOK *time.Time
		_ = q.QueryRow(ctx, `select max(finished_at) from backup_runs where workspace_id is null and service_id is null
			and storage_id = $1 and part = $2 and status = 'succeeded'`, *storage, part).Scan(&lastOK)
		pc.LastAt = lastOK
		if status == RunSucceeded && now.Sub(at) <= platformFresh {
			pc.Held = 1
		} else if status != "" && status != RunSucceeded {
			failing, reason = true, why
		}
		if lastOK != nil && (c.LastOK == nil || lastOK.Before(*c.LastOK)) {
			c.LastOK = lastOK
		}
		c.Parts = append(c.Parts, pc)
	}
	switch {
	case c.Parts[0].Held == 1 && c.Parts[1].Held == 1:
		c.State, c.Reason = StateCovered, "Backed up within the hour."
	case c.LastOK != nil && now.Sub(*c.LastOK) > lateAfter:
		c.State, c.Reason = StateLate, "Nothing has been backed up recently."
	case failing:
		c.State, c.Reason = StateFailing, reason
	default:
		c.State, c.Reason = StateNone, "The first backup is on its way."
	}
	return c, nil
}

// RegisterPlatformActions adds the instance admin's actions for the
// platform's own backup.
func RegisterPlatformActions(reg *actions.Registry, p *Platform) {
	reg.Register(actions.Definition{
		Name: "platform.backup.storage.save", Risk: actions.RiskMedium, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in storageInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if err := in.check(); err != nil {
				return actions.Result{}, err
			}
			s := Storage{}
			if in.ID != nil {
				old, err := GetStorage(ctx, tx, uuid.Nil, *in.ID)
				if err != nil {
					return actions.Result{}, err
				}
				s = old
			} else {
				s.ID = uuid.Must(uuid.NewV7())
				if in.SecretKey == "" {
					return actions.Result{}, actions.Invalid("Enter the secret key the storage gave you.")
				}
			}
			s.Name, s.Endpoint, s.Bucket, s.Region, s.Prefix, s.AccessKeyID = in.Name, in.Endpoint, in.Bucket, in.Region, in.Prefix, in.AccessKeyID
			if in.SecretKey != "" {
				sealed, err := p.Box.Seal([]byte(in.SecretKey), storageAAD(s.ID))
				if err != nil {
					return actions.Result{}, err
				}
				s.SecretSealed = sealed
			}
			s.CheckedAt, s.CheckError = nil, ""
			if err := SaveStorage(ctx, tx, &s); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"id": s.ID},
				Activity: activity.Entry{Summary: "Saved the storage for Stackstead's own backup: " + s.Name, TargetKind: "backup-storage", TargetID: s.ID.String()}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "platform.backup.storage.test", Risk: actions.RiskSafe, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID `json:"id"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := GetStorage(ctx, tx, uuid.Nil, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			key, err := p.ensureKey(ctx, tx)
			if err != nil {
				return actions.Result{}, err
			}
			pw := []byte(hex.EncodeToString(key))
			defer clear(pw)
			why := ""
			repo, err := p.repo(s)
			if err == nil {
				_, err = p.Restic(ctx, repo, pw, []string{"cat", "config"}, nil, io.Discard)
				var re *ResticError
				if errors.As(err, &re) && re.Code == resticRepoMissing {
					_, err = p.Restic(ctx, repo, pw, []string{"init"}, nil, io.Discard)
				}
			}
			var out bytes.Buffer
			if err == nil {
				_, err = p.Restic(ctx, repo, pw, []string{"stats", "--mode", "raw-data", "--json"}, nil, &out)
			}
			if err != nil {
				why = sentence(err)
				s.CheckError = why
				_ = SaveStorage(ctx, tx, &s)
				return actions.Result{Output: map[string]any{"ok": false, "message": why}}, nil
			}
			now := p.now()
			s.CheckedAt, s.CheckError = &now, ""
			if p.Expiry != nil {
				xctx, cancel := context.WithTimeout(ctx, 30*time.Second)
				s.SetExpiry(p.Expiry(xctx, repo))
				cancel()
			}
			if err := SaveStorage(ctx, tx, &s); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update instance_backup set storage_id = $1, enabled = true where id = 1`, s.ID); err != nil {
				return actions.Result{}, err
			}
			result := map[string]any{"ok": true}
			if s.ExpiryNote != "" {
				result["warning"], result["expiry"] = s.ExpiryNote, s.ExpiryState
			}
			return actions.Result{Output: result,
				Activity: activity.Entry{Summary: "Stackstead now backs itself up every hour to " + s.Name, TargetKind: "backup-storage", TargetID: s.ID.String()}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "platform.backup.kit", Risk: actions.RiskHigh, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var sealed []byte
			var storage *uuid.UUID
			err := tx.QueryRow(ctx, `select key_sealed, storage_id from instance_backup where id = 1`).Scan(&sealed, &storage)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && sealed == nil {
				return actions.Result{}, actions.Invalid("There is no platform backup key yet: it is made when its storage passes a test.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			key, err := p.Box.Open(sealed, platformAAD)
			if err != nil {
				return actions.Result{}, err
			}
			master, err := os.ReadFile(p.MasterKeyPath)
			if err != nil {
				return actions.Result{}, fmt.Errorf("could not read the master key: %w", err)
			}
			repo := "s3:https://YOUR-STORAGE/YOUR-BUCKET/stackstead/platform"
			if storage != nil {
				if st, err := GetStorage(ctx, tx, uuid.Nil, *storage); err == nil {
					repo = RepoFor(st, uuid.Nil, "").URL
				}
			}
			kit := platformKit(hex.EncodeToString(key), base64.StdEncoding.EncodeToString(master), repo)
			return actions.Result{Output: map[string]any{"key": hex.EncodeToString(key), "kit": kit},
				Activity: activity.Entry{Summary: "Showed the platform recovery kit", TargetKind: "installation", TargetID: "platform-backup"}}, nil
		},
	})
}

// ensureKey makes the platform key the first time, sealed with the master key.
func (p *Platform) ensureKey(ctx context.Context, q db.Querier) ([]byte, error) {
	var sealed []byte
	err := q.QueryRow(ctx, `select key_sealed from instance_backup where id = 1`).Scan(&sealed)
	if err == nil && sealed != nil {
		return p.Box.Open(sealed, platformAAD)
	}
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return nil, err
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		return nil, err
	}
	if sealed, err = p.Box.Seal(key, platformAAD); err != nil {
		return nil, err
	}
	if _, err := q.Exec(ctx, `insert into instance_backup (id, key_sealed) values (1, $1)
		on conflict (id) do update set key_sealed = coalesce(instance_backup.key_sealed, $1)`, sealed); err != nil {
		return nil, err
	}
	return key, nil
}

func platformKit(key, master, repo string) string {
	var b strings.Builder
	b.WriteString("Stackstead platform recovery kit\n\n")
	b.WriteString("Keep this file somewhere other than this server. With it, a new server can be made into this Stackstead again.\n\n")
	b.WriteString("Platform backup key (restic's password): " + key + "\n")
	b.WriteString("Master key (base64; save it as master.key in the data folder): " + master + "\n")
	b.WriteString("Where the backups are: " + repo + "\n\n")
	b.WriteString("To rebuild by hand, install restic (https://restic.net), then:\n\n")
	b.WriteString("  export AWS_ACCESS_KEY_ID='the storage's access key ID'\n  export AWS_SECRET_ACCESS_KEY='the storage's secret key'\n")
	b.WriteString("  export RESTIC_PASSWORD='" + key + "'\n")
	fmt.Fprintf(&b, "  restic -r %s snapshots --tag platform\n", repo)
	fmt.Fprintf(&b, "  restic -r %s dump SNAPSHOT stackstead.dump > stackstead.dump   (then pg_restore it into a new database)\n", repo)
	fmt.Fprintf(&b, "  restic -r %s restore SNAPSHOT --target /   (the data folder, with the sealed secrets)\n", repo)
	b.WriteString("\nThen install Stackstead with the same data folder and database. The master key above opens the restored secrets.\n")
	return b.String()
}
