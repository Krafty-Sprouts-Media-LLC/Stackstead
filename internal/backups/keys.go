package backups

// The backup key (design, section 5): 32 random bytes per workspace, made by
// a helper and wrapped to every helper's own key pair. The control server
// keeps only the wrapped copies (backup_key_wraps) and asks a helper that
// holds one to wrap the key for a server that joins later. It never sees the
// key in plain form.

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/movecheck"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// keyJobTimeout bounds a key job: making or wrapping a key is quick.
const keyJobTimeout = time.Minute

// ErrNoWrap is a server that has not been given the backup key yet.
var ErrNoWrap = errors.New("Waiting for another server to share the backup key.") //nolint:staticcheck // a sentence for people

// errNoKeyServer is a workspace with no online server to make the key.
var errNoKeyServer = errors.New("No server of this workspace is online to make the backup key. Check that a server's helper is running, then try again.") //nolint:staticcheck // a sentence for people

// errNoHolder is a workspace whose servers that hold the key are all offline.
var errNoHolder = errors.New("No server that holds the backup key is online. Check that a server's helper is running, then try again.") //nolint:staticcheck // a sentence for people

// Jobs sends a job to a server's helper and waits for its result
// (deploys.Engine).
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// Deps is what backups need.
type Deps struct {
	Pool *pgxpool.Pool
	Box  *secrets.Box
	Jobs Jobs
	// Online reports whether a server's helper is connected now.
	Online func(server uuid.UUID) bool
	// ConnectedSince tells when a server's current helper connection began,
	// and whether there is one (fleet.Hub.ConnectedSince). A helper stops its
	// jobs when its connection ends, so a job that began before the current
	// connection has lost its result (#1950). Nil: not looked at.
	ConnectedSince func(server uuid.UUID) (time.Time, bool)
	Now            func() time.Time
	Logf           func(string, ...any)
	// Notify hears failures, late backups and full storages; nil drops them.
	Notify Notifier
	// Push sends a server its desired state again (deploys.Engine.PushDesired),
	// so it starts or stops test copies.
	Push func(ctx context.Context, server uuid.UUID) error
	// Actual is what a server last said it runs (deploys.Engine.Actual).
	Actual func(server uuid.UUID) (proto.Actual, bool)
	// Deploy deploys services with their changes waiting (a restore's volume
	// switch) and returns once the deploy has finished.
	Deploy func(ctx context.Context, ws uuid.UUID, actor actions.Actor, services []uuid.UUID) error
	// DeployLive is Deploy with what runs now: no staged change goes live
	// with it (a conversion's or an import's apps, #1463 item 31, #1653).
	// The label is what each deploy says it was for (#1865), so the caller
	// tells what happened. Nil: Deploy.
	DeployLive func(ctx context.Context, ws uuid.UUID, actor actions.Actor, services []uuid.UUID, label string) error
	// MayDeploy says why a deploy to an environment would be refused out
	// of hand (deploys.Engine.MayDeploy), asked before a restore closes or
	// replaces anything (#1448). Nil: never.
	MayDeploy func(ctx context.Context, q db.Querier, env uuid.UUID) error
	// MayDeployServer is the same refusal for a server an app is moved or
	// restored onto (deploys.Engine.MayDeployServer, #1462): the control
	// server's own machine takes apps only when an instance admin allowed it.
	MayDeployServer func(ctx context.Context, q db.Querier, server uuid.UUID) error
	// CopyImage copies the image a server runs as tag to another server
	// (deploys.Engine.CopyRunning), for a move's step 2 (#546).
	CopyImage func(ctx context.Context, tag string, from, to uuid.UUID) error
	// CheckMove is the check before a move (movecheck.Checker.Check), run
	// again as Move starts; MoveStorageOK checks again the storage it gave
	// (movecheck.Checker.StorageOK). A move does not start without them.
	CheckMove     func(ctx context.Context, ws, env, to uuid.UUID) (movecheck.Report, error)
	MoveStorageOK func(ctx context.Context, ws, from, storage uuid.UUID) error
	// SyncDNS moves the DNS records Stackstead keeps to where their
	// environment runs now (domains), after a move's switch; nil leaves it
	// to the next sync.
	SyncDNS func(ctx context.Context)

	restoring sync.WaitGroup // restore work running in the background
	// reopening holds the restores whose closed databases are being
	// opened again (#733 review 4).
	reopening sync.Map
	unmatched sync.Map // disk guard drops no generation matched, logged once

	prepMu sync.Mutex
	preps  map[uuid.UUID]*prepRun // restores preparing or checking now, so Stop can end them (#866)

	// moving holds the moves whose copy runs in this process (#546).
	moving sync.Map
	// keepers renew the leases of moves in their quiet time (#546).
	keepers sync.Map
	// moveRuns are the moves whose steps run in this process now, so a
	// put back ends them and waits before it undoes anything (#1429
	// review).
	moveRuns sync.Map
	// undoing holds the ended moves whose quiet time is being asked for
	// again (undoLeft).
	undoing sync.Map
	// saying holds the moves whose choice is being said (sayChoose), so the
	// switch and a round's chooseLeft never say it at the same time (#1575).
	saying sync.Map

	kick func() // the scheduler's, once it exists

	// HighestKeyGen reads a storage's highest key generation
	// (bucketrules.HighestKeyGeneration when nil), before a key change.
	HighestKeyGen func(ctx context.Context, repo proto.Repo) (int, error)
	// PlatformBackUp backs the control server up now (Platform.BackUp), for
	// a key change's step 5b; nil waits for the hourly one.
	PlatformBackUp func(ctx context.Context) error
	// TellOwners queues a notice to a workspace's owners
	// (notify.Deps.TellWorkspaceOwners); nil tells nobody.
	TellOwners func(ctx context.Context, q db.Querier, ws uuid.UUID, m notify.Message) error
	keyBusy    sync.Map // key changes whose step runs now
	slots      slotBook // what holds each server's backup slot now (slots.go)
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *Deps) logf(format string, args ...any) {
	if d.Logf != nil {
		d.Logf(format, args...)
	}
}

func (d *Deps) online(server uuid.UUID) bool { return d.Online != nil && d.Online(server) }

// helperKey is a server and the public half of its backup key pair.
type helperKey struct {
	server uuid.UUID
	public []byte
}

// helperKeys lists a workspace's servers that have a backup key pair, oldest
// first.
func helperKeys(ctx context.Context, q db.Querier, ws uuid.UUID) ([]helperKey, error) {
	rows, err := q.Query(ctx, `select s.id, k.public_key from servers s join helper_backup_keys k on k.server_id = s.id
		where s.workspace_id = $1 and s.removed_at is null order by s.created_at, s.id`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (helperKey, error) {
		var h helperKey
		return h, r.Scan(&h.server, &h.public)
	})
}

// holders lists a workspace's servers that hold a wrap of generation gen,
// oldest first.
func holders(ctx context.Context, q db.Querier, ws uuid.UUID, gen int) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `select s.id from backup_key_wraps w join servers s on s.id = w.server_id
		where w.workspace_id = $1 and w.generation = $2 and s.removed_at is null order by s.created_at, s.id`, ws, gen)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// onlineHolder is a server of the workspace that holds a wrap of
// generation gen and is online.
func (d *Deps) onlineHolder(ctx context.Context, q db.Querier, ws uuid.UUID, gen int) (uuid.UUID, error) {
	hs, err := holders(ctx, q, ws, gen)
	if err != nil {
		return uuid.Nil, err
	}
	for _, s := range hs {
		if d.online(s) {
			return s, nil
		}
	}
	return uuid.Nil, errNoHolder
}

func saveWraps(ctx context.Context, q db.Querier, ws uuid.UUID, gen int, to []helperKey, wraps [][]byte) error {
	if len(wraps) != len(to) {
		return fmt.Errorf("the helper wrapped the key %d times, for %d servers", len(wraps), len(to))
	}
	for i, h := range to {
		if _, err := q.Exec(ctx, `insert into backup_key_wraps (workspace_id, server_id, generation, wrapped) values ($1, $2, $3, $4)
			on conflict (workspace_id, server_id, generation) do nothing`, ws, h.server, gen, wraps[i]); err != nil {
			return err
		}
	}
	return nil
}

func publics(hs []helperKey) [][]byte {
	out := make([][]byte, len(hs))
	for i, h := range hs {
		out[i] = h.public
	}
	return out
}

// HasKey reports whether a workspace's backup key has been made.
func HasKey(ctx context.Context, q db.Querier, ws uuid.UUID) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists (select 1 from backup_key_wraps where workspace_id = $1)`, ws).Scan(&ok)
	return ok, err
}

// EnsureKey makes the workspace's backup key on one of its online helpers,
// wrapped to every server with a backup key pair, unless it exists already.
func (d *Deps) EnsureKey(ctx context.Context, q db.Querier, ws uuid.UUID) error {
	if ok, err := HasKey(ctx, q, ws); err != nil || ok {
		return err
	}
	hs, err := helperKeys(ctx, q, ws)
	if err != nil {
		return err
	}
	maker := uuid.Nil
	for _, h := range hs {
		if d.online(h.server) {
			maker = h.server
			break
		}
	}
	if maker == uuid.Nil {
		return errNoKeyServer
	}
	res, err := d.Jobs.RunJob(ctx, maker, proto.Job{ID: uuid.NewString(), Kind: proto.JobKeyMake, Timeout: keyJobTimeout,
		Backup: &proto.BackupJob{WrapTo: publics(hs)}}, nil)
	if err != nil {
		return fmt.Errorf("could not reach the server to make the backup key: %w", err)
	}
	if !res.OK || res.Backup == nil {
		return fmt.Errorf("the server could not make the backup key: %s", res.Message)
	}
	gen, err := KeyGeneration(ctx, q, ws)
	if err != nil {
		return err
	}
	return saveWraps(ctx, q, ws, gen, hs, res.Backup.Wraps)
}

// KeyGeneration is the generation of the workspace's backup key that
// backups use now: restic opens every storage with it, and new
// point-in-time archives are written with it (#251).
func KeyGeneration(ctx context.Context, q db.Querier, ws uuid.UUID) (int, error) {
	var gen int
	err := q.QueryRow(ctx, `select backup_key_generation from workspaces where id = $1`, ws).Scan(&gen)
	return gen, err
}

// wrapAt is the one read of backup_key_wraps: the workspace key of
// generation gen, wrapped to one server, or ErrNoWrap. Every wrap the
// control server sends goes through it, so none is ever picked without
// saying which generation (#251).
func wrapAt(ctx context.Context, q db.Querier, ws, server uuid.UUID, gen int) ([]byte, error) {
	var w []byte
	err := q.QueryRow(ctx, `select wrapped from backup_key_wraps where workspace_id = $1 and server_id = $2 and generation = $3`, ws, server, gen).Scan(&w)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoWrap
	}
	return w, err
}

// WrappedFor is the workspace key of generation gen wrapped to one server,
// or ErrNoWrap. Restic jobs ask for KeyGeneration; a point-in-time archive
// asks for the generation of its prefix (proto.KeyGenOf).
func (d *Deps) WrappedFor(ctx context.Context, ws, server uuid.UUID, gen int) ([]byte, error) {
	return wrapAt(ctx, d.Pool, ws, server, gen)
}

// currentWrap is the wrap of the generation backups use now, through q.
func currentWrap(ctx context.Context, q db.Querier, ws, server uuid.UUID) ([]byte, error) {
	gen, err := KeyGeneration(ctx, q, ws)
	if err != nil {
		return nil, err
	}
	return wrapAt(ctx, q, ws, server, gen)
}

// CurrentWrap is the wrap of the generation backups use now.
func (d *Deps) CurrentWrap(ctx context.Context, ws, server uuid.UUID) ([]byte, error) {
	return currentWrap(ctx, d.Pool, ws, server)
}

// hasCurrentWrap is the SQL test that server (an expression) holds the
// workspace's (another expression) current generation.
func hasCurrentWrap(ws, server string) string {
	return `exists (select 1 from backup_key_wraps w join workspaces kx on kx.id = w.workspace_id
		where w.workspace_id = ` + ws + ` and w.server_id = ` + server + ` and w.generation = kx.backup_key_generation)`
}

// generationsInUse is the SQL of the generations a workspace (ws, an
// expression) still needs wrapped to every server: the current one, and
// the earlier one while point-in-time archives need it, and the new one
// of a key change going on.
func generationsInUse(ws string) string {
	return `select x.backup_key_generation from workspaces x where x.id = ` + ws + `
		union select x.backup_key_earlier from workspaces x where x.id = ` + ws + ` and x.backup_key_earlier is not null
		  and (x.backup_key_earlier_until is null or x.backup_key_earlier_until > now())
		union ` + keyChangeGenerations(ws)
}

// ShareKey gives the backup key to every server that has a backup key pair
// but no wrap of a generation in use yet, in every workspace that has a key
// of that generation, through a helper that holds one. A workspace with no
// holder online waits for the next call.
func (d *Deps) ShareKey(ctx context.Context) error {
	rows, err := d.Pool.Query(ctx, `select s.workspace_id, g.gen, s.id, k.public_key from servers s
		join helper_backup_keys k on k.server_id = s.id
		cross join lateral (`+generationsInUse("s.workspace_id")+`) as g(gen)
		where s.removed_at is null
		and not exists (select 1 from backup_key_wraps w where w.workspace_id = s.workspace_id and w.server_id = s.id and w.generation = g.gen)
		and exists (select 1 from backup_key_wraps w where w.workspace_id = s.workspace_id and w.generation = g.gen)
		order by s.workspace_id, g.gen, s.created_at`)
	if err != nil {
		return err
	}
	type place struct {
		ws  uuid.UUID
		gen int
	}
	waiting := map[place][]helperKey{}
	var order []place
	for rows.Next() {
		var p place
		var h helperKey
		if err := rows.Scan(&p.ws, &p.gen, &h.server, &h.public); err != nil {
			rows.Close()
			return err
		}
		if _, ok := waiting[p]; !ok {
			order = append(order, p)
		}
		waiting[p] = append(waiting[p], h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, p := range order {
		if err := d.share(ctx, p.ws, p.gen, waiting[p]); err != nil {
			d.logf("workspace %s: could not share the backup key (generation %d) with new servers yet: %v", p.ws, p.gen, err)
		}
	}
	return nil
}

func (d *Deps) share(ctx context.Context, ws uuid.UUID, gen int, to []helperKey) error {
	holder, err := d.onlineHolder(ctx, d.Pool, ws, gen)
	if err != nil {
		return err
	}
	wrapped, err := d.WrappedFor(ctx, ws, holder, gen)
	if err != nil {
		return err
	}
	res, err := d.Jobs.RunJob(ctx, holder, proto.Job{ID: uuid.NewString(), Kind: proto.JobKeyWrap, Timeout: keyJobTimeout,
		Backup: &proto.BackupJob{Wrapped: wrapped, WrapTo: publics(to)}}, nil)
	if err != nil {
		return err
	}
	if !res.OK || res.Backup == nil {
		return errors.New(res.Message)
	}
	return saveWraps(ctx, d.Pool, ws, gen, to, res.Backup.Wraps)
}
