package agent

// Base backups and removal of a generation (Phase 9 point-in-time, task 2).
// No storage secret and no WAL-G key is ever inside a database's container
// (owner's decision, 2026-11-26), so a base backup runs WAL-G in a one-off
// container beside the database, never in it: the database's own image
// (WAL-G must see the data folder at the very path PostgreSQL reports), its
// named volumes at the same places, its network (to reach its 127.0.0.1),
// the pinned WAL-G binary mounted read-only, and WAL-G's settings in a
// secret file (docker.OneShot.Files: root-only, never its environment or
// command line), gone with the one-off. Listing and removing base backups
// need no data folder, so they run on the server like a send.

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Where the binary and its settings are inside the one-off.
const (
	walgInBeside     = "/stackstead/wal-g"
	walgConfigBeside = "/run/stackstead/walg.json"
	walgCABeside     = "/run/stackstead/ca.pem"
)

// caBundles are where a server keeps the certificate authorities it trusts:
// Debian and Ubuntu, the Red Hat family, SUSE, Alpine.
var caBundles = []string{"/etc/ssl/certs/ca-certificates.crt", "/etc/pki/tls/certs/ca-bundle.crt", "/etc/ssl/ca-bundle.pem", "/etc/ssl/cert.pem"}

// trustStorage gives a one-off that runs WAL-G in a database's image the
// authorities this server trusts. The official Debian images of PostgreSQL
// hold none, so WAL-G there refused every https storage ("certificate signed
// by unknown authority") and no base backup was ever taken (#2227).
func trustStorage(o *docker.OneShot) {
	for _, f := range caBundles {
		if b, err := os.ReadFile(f); err == nil && len(b) > 0 {
			o.Files[walgCABeside] = b
			o.Env = append(o.Env, "SSL_CERT_FILE="+walgCABeside)
			return
		}
	}
}

// Besider describes a running container for a one-off that works beside it
// (docker.Driver.Beside).
type Besider interface {
	Beside(ctx context.Context, name string) (docker.Beside, error)
}

// walgRun runs one WAL-G command on the server: WALGRun, or WALG.Run.
func (r *Reconciler) walgRun(ctx context.Context, env []string, args ...string) ([]byte, error) {
	if r.WALGRun != nil {
		return r.WALGRun(ctx, env, args...)
	}
	return r.WALG.Run(ctx, env, args...)
}

// walgReady says why WAL-G cannot run here yet, or nil.
func (r *Reconciler) walgReady(ctx context.Context) error {
	if r.WALGRun != nil {
		return nil
	}
	if r.WALG == nil {
		return errors.New("this server cannot run WAL-G")
	}
	if !r.WALG.Ready() {
		r.WALG.Fetch(ctx, r.Logf)
		return errors.New("WAL-G is not ready on this server yet; it is being fetched, and the next try uses it")
	}
	return nil
}

// pitrJob runs a JobPITRBase or JobPITRDrop with the workspace key wk.
func (r *Reconciler) pitrJob(ctx context.Context, res proto.JobResult, kind proto.JobKind, b *proto.BackupJob, wk []byte, say func(string)) proto.JobResult {
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	p := b.PITR
	if p == nil || !proto.ValidWALPrefix(p.Prefix, p.ServiceID) {
		return fail("The job did not say which database's changes.")
	}
	if err := r.walgReady(ctx); err != nil {
		return fail("%s.", sentenceOf(err))
	}
	key, err := WALGKey(wk, p.ServiceID)
	if err != nil {
		return fail("Could not make the database's key: %v", err)
	}
	home := os.TempDir()
	if r.WALG != nil && r.WALG.Dir != "" {
		home = r.WALG.Dir
	}
	env, err := WALGEnv(key, b.Repo, p.Prefix, home)
	clear(key)
	if err != nil {
		return fail("%s.", sentenceOf(err))
	}
	if kind == proto.JobPITRDrop {
		say("Removing changes older than the window…")
		if _, err := r.walgRun(ctx, env, "delete", "everything", "FORCE", "--confirm"); err != nil && !noBackups(err) {
			return fail("Could not remove the old changes: %v", err)
		}
		return res
	}
	if b.Database == nil || b.Database.Engine != "postgres" || b.Database.ServiceID != p.ServiceID {
		return fail("The job did not name the database.")
	}
	if kind == proto.JobPITRRestore {
		envs := [][]string{env}
		if len(p.Parts) > 0 {
			// One place for each key generation, each read with its own key
			// (#251).
			if envs, err = r.partEnvs(b.Repo, p, home); err != nil {
				return fail("%s.", sentenceOf(err))
			}
		}
		say("Building the copy's database from its changes…")
		done, err := r.pitrRestore(ctx, b.Database, p, envs)
		if err != nil {
			return fail("The copy's database could not be built: %s", sentenceOf(err))
		}
		res.Backup.Restored = done
		return res
	}
	say("Taking a base backup…")
	if err := r.basePush(ctx, b.Database, env); err != nil {
		return fail("The base backup did not finish: %s", sentenceOf(err))
	}
	list, err := r.baseList(ctx, env)
	if err != nil || len(list) == 0 {
		return fail("The base backup finished, but the storage does not list it: %v", err)
	}
	newest := list[len(list)-1]
	// A quiet database writes nothing more, so no change would be sent after
	// the base backup and the window would stay shut (#1949): write one, after
	// WAL-G's finish time, which is where the window starts. A spool copied
	// with whole-second times (busybox cp -p) reads that change as sent in
	// the second it was made, so the change waits for the second after the
	// finish, or it could read as before it (#1959).
	if wait := time.Until(newest.Finish.Truncate(time.Second).Add(time.Second)); wait > 0 && wait <= 2*time.Second {
		select {
		case <-ctx.Done():
		case <-time.After(wait):
		}
	}
	r.nudgeWAL(ctx, b.Database)
	res.Backup.Base = &proto.PITRBase{Name: newest.Name, Bytes: newest.Compressed, FinishedAt: newest.Finish}
	// Keep the newest base backup at or before KeepFrom and everything
	// after it: the window reaches back to KeepFrom, and no further.
	if !p.KeepFrom.IsZero() {
		keep := -1
		for i, x := range list {
			if !x.Finish.After(p.KeepFrom) {
				keep = i
			}
		}
		if keep > 0 {
			say("Removing base backups the window no longer needs…")
			if _, err := r.walgRun(ctx, env, "delete", "before", list[keep].Name, "--confirm"); err != nil {
				r.logf("database %s: could not remove old base backups: %v", p.ServiceID, err)
			}
		}
	}
	return res
}

// basePush runs backup-push in a one-off container beside the database.
func (r *Reconciler) basePush(ctx context.Context, db *proto.DBRef, env []string) error {
	run := r.resticDriver()
	bs, ok := r.Driver.(Besider)
	ex, ok2 := r.Driver.(ContainerExec)
	if run == nil || !ok || !ok2 || r.WALG == nil {
		return errors.New("this helper cannot run a one-off container beside a database")
	}
	name, err := r.runningContainer(ctx, db.ServiceID)
	if err != nil {
		return errors.New("the database is not running")
	}
	var out bytes.Buffer
	if _, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-U", db.PGUser(), "-d", db.PGName(), "-tA", "-c", "show data_directory"}, nil, &out); err != nil {
		return fmt.Errorf("could not ask the database where its data is: %w", err)
	}
	dataDir := strings.TrimSpace(out.String())
	if !strings.HasPrefix(dataDir, "/") || strings.ContainsAny(dataDir, "\n\x00") {
		return errors.New("the database did not say where its data is")
	}
	info, err := bs.Beside(ctx, name)
	if err != nil {
		return err
	}
	cfg, err := walgConfig(env, db, info.Password)
	if err != nil {
		return err
	}
	defer clear(cfg)
	o := docker.OneShot{
		Image:       info.Image,
		Entrypoint:  []string{walgInBeside},
		Cmd:         []string{"--config", walgConfigBeside, "backup-push", dataDir},
		Env:         []string{"HOME=/tmp"},
		Files:       map[string][]byte{walgConfigBeside: cfg},
		Mounts:      append(slices.Clone(info.Volumes), docker.Mount{Bind: r.WALG.Bin(), Target: walgInBeside, ReadOnly: true}),
		Network:     info.Network,
		NanoCPUs:    1e9,
		Memory:      1 << 30,
		BlkioWeight: 100,
		Labels:      map[string]string{"stackstead.walg": "base", docker.LabelJob: "base-backup"},
	}
	trustStorage(&o)
	// PostgreSQL ends a base backup only once its last change is copied to the
	// spool; when it cannot copy (its folder is gone), WAL-G waits for ever
	// and the server's one backup slot with it (#1950). Watched, such a base
	// backup is stopped within minutes, with its reason.
	bctx, stuck := context.WithCancelCause(ctx)
	defer stuck(nil)
	go r.watchArchive(bctx, db.ServiceID, stuck)
	stderr, err := run.RunOnce(bctx, o, nil, io.Discard)
	if err != nil && errors.Is(context.Cause(bctx), errArchiveStuck) {
		return errArchiveStuck
	}
	if err != nil {
		if m := docker.OutOfMemoryAs(err, "The base backup"); m != "" {
			return errors.New(m)
		}
		var ee *docker.ExitError
		if errors.As(err, &ee) {
			return errors.New(lastLine(stderr))
		}
		return err
	}
	return nil
}

// errArchiveStuck is why a base backup that cannot end was stopped.
var errArchiveStuck = errors.New("PostgreSQL cannot copy its changes into the server's spool folder, so the base backup cannot end: it waits for its last change to be copied. It is tried again later")

// How often a running base backup looks at the database's copying, and how
// many looks in a row must find it failing before the base backup is stopped.
//
// A missing spool folder is certain trouble and takes the few looks; a
// database that only reports failing copies may be mending itself, so it
// gets archiveWatchFailingStrikes (about 10 minutes) before the base backup
// is stopped.
//
// They are atomic: tests change them while an earlier test's watch may still
// be running.
var (
	archiveWatchEvery          atomic.Int64 // a time.Duration
	archiveWatchStrikes        atomic.Int64
	archiveWatchFailingStrikes atomic.Int64
)

func init() {
	archiveWatchEvery.Store(int64(30 * time.Second))
	archiveWatchStrikes.Store(3)
	archiveWatchFailingStrikes.Store(20)
}

// watchArchive stops a running base backup of database id (by stuck) when
// PostgreSQL cannot copy its changes for archiveWatchStrikes looks in a row.
func (r *Reconciler) watchArchive(ctx context.Context, id string, stuck context.CancelCauseFunc) {
	ask := r.PGArchive
	if ask == nil {
		ask = r.askPGArchive
	}
	every := time.Duration(archiveWatchEvery.Load())
	strikes, failingStrikes := int(archiveWatchStrikes.Load()), int(archiveWatchFailingStrikes.Load())
	t := time.NewTicker(every)
	defer t.Stop()
	missing, failing := 0, 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		st, err := ask(ctx, id)
		switch {
		case err != nil:
			continue // not known: neither a strike nor a clearing
		case st.SpoolMissing:
			missing++
			failing++
		case st.Failing:
			missing = 0
			failing++
		default:
			missing, failing = 0, 0
		}
		if missing >= strikes || failing >= failingStrikes {
			stuck(errArchiveStuck)
			return
		}
	}
}

// nudgeWAL makes a database write one more change and start a new WAL file,
// so the change after a base backup is sent soon. Best effort: a failure only
// delays the window until the database's next write.
func (r *Reconciler) nudgeWAL(ctx context.Context, db *proto.DBRef) {
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return
	}
	name, err := r.runningContainer(ctx, db.ServiceID)
	if err != nil {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if _, err := ex.ExecIn(cctx, name, []string{"psql", "-X", "-U", db.PGUser(), "-d", db.PGName(), "-c", "select pg_logical_emit_message(false, 'stackstead', '')", "-c", "select pg_switch_wal()"}, nil, io.Discard); err != nil {
		r.logf("database %s: could not start a new file of changes after its base backup: %v", db.ServiceID, err)
	}
}

// partEnvs is WAL-G's environment for each place of a restore, each with
// the key of the generation it names: the workspace key of that
// generation is opened here and the database's key derived from it.
func (r *Reconciler) partEnvs(repo proto.Repo, p *proto.PITRJob, home string) ([][]string, error) {
	envs := make([][]string, 0, len(p.Parts))
	for _, part := range p.Parts {
		if !proto.ValidWALPrefix(part.Prefix, p.ServiceID) {
			return nil, errors.New("the job named a place that is not this database's")
		}
		wk, err := r.openBackupKey(part.Wrapped)
		if err != nil {
			return nil, fmt.Errorf("could not open the backup key of %s: %w", part.Prefix, err)
		}
		key, err := WALGKey(wk, p.ServiceID)
		clear(wk)
		if err != nil {
			return nil, err
		}
		env, err := WALGEnv(key, repo, part.Prefix, home)
		clear(key)
		if err != nil {
			return nil, err
		}
		envs = append(envs, env)
	}
	return envs, nil
}

// walgConfig is WAL-G's settings for a one-off: the storage and key from
// env (never PATH or HOME, which the one-off has its own of), and how to
// reach the database beside it.
func walgConfig(env []string, db *proto.DBRef, password string) ([]byte, error) {
	m := map[string]string{}
	for _, kv := range env {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || k == "PATH" || k == "HOME" {
			continue
		}
		m[k] = v
	}
	m["PGHOST"], m["PGPORT"], m["PGUSER"], m["PGDATABASE"] = "127.0.0.1", "5432", db.PGUser(), db.PGName()
	if password != "" {
		m["PGPASSWORD"] = password
	}
	return json.Marshal(m)
}

// walgBase is one base backup as WAL-G lists it.
type walgBase struct {
	Name       string    `json:"backup_name"`
	Finish     time.Time `json:"finish_time"`
	Compressed int64     `json:"compressed_size"`
	// Uncompressed is the data folder's size once fetched.
	Uncompressed int64 `json:"uncompressed_size"`
}

// baseList is the generation's base backups, oldest first.
func (r *Reconciler) baseList(ctx context.Context, env []string) ([]walgBase, error) {
	out, err := r.walgRun(ctx, env, "backup-list", "--json", "--detail")
	if err != nil {
		return nil, err
	}
	var list []walgBase
	if err := json.Unmarshal(bytes.TrimSpace(out), &list); err != nil {
		return nil, fmt.Errorf("could not read WAL-G's list: %w", err)
	}
	slices.SortFunc(list, func(a, b walgBase) int { return a.Finish.Compare(b.Finish) })
	return list, nil
}

// noBackups reports whether WAL-G failed only because there was nothing.
func noBackups(err error) bool {
	return err != nil && strings.Contains(strings.ToLower(err.Error()), "no backups found")
}

// sentenceOf makes an error read as a sentence's body.
func sentenceOf(err error) string {
	m := strings.TrimSuffix(err.Error(), ".")
	if m == "" {
		return m
	}
	return strings.ToUpper(m[:1]) + m[1:]
}

func (r *Reconciler) logf(format string, args ...any) {
	if r.Logf != nil {
		r.Logf(format, args...)
	}
}
