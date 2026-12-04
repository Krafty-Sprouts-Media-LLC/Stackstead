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
	Now    func() time.Time
	Logf   func(string, ...any)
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

	restoring sync.WaitGroup // restore work running in the background
	// reopening holds the restores whose closed databases are being
	// opened again (#733 review 4).
	reopening sync.Map
	unmatched sync.Map // disk guard drops no generation matched, logged once

	prepMu sync.Mutex
	preps  map[uuid.UUID]*prepRun // restores preparing or checking now, so Stop can end them (#866)

	kick func() // the scheduler's, once it exists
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

// holders lists a workspace's servers that hold a wrap, oldest first.
func holders(ctx context.Context, q db.Querier, ws uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `select s.id from backup_key_wraps w join servers s on s.id = w.server_id
		where w.workspace_id = $1 and s.removed_at is null order by s.created_at, s.id`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// onlineHolder is a server of the workspace that holds a wrap and is online.
func (d *Deps) onlineHolder(ctx context.Context, q db.Querier, ws uuid.UUID) (uuid.UUID, error) {
	hs, err := holders(ctx, q, ws)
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

func saveWraps(ctx context.Context, q db.Querier, ws uuid.UUID, to []helperKey, wraps [][]byte) error {
	if len(wraps) != len(to) {
		return fmt.Errorf("the helper wrapped the key %d times, for %d servers", len(wraps), len(to))
	}
	for i, h := range to {
		if _, err := q.Exec(ctx, `insert into backup_key_wraps (workspace_id, server_id, wrapped) values ($1, $2, $3)
			on conflict (workspace_id, server_id) do nothing`, ws, h.server, wraps[i]); err != nil {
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
	return saveWraps(ctx, q, ws, hs, res.Backup.Wraps)
}

// WrappedFor is the workspace key wrapped to one server, or ErrNoWrap.
func (d *Deps) WrappedFor(ctx context.Context, ws, server uuid.UUID) ([]byte, error) {
	var w []byte
	err := d.Pool.QueryRow(ctx, `select wrapped from backup_key_wraps where workspace_id = $1 and server_id = $2`, ws, server).Scan(&w)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNoWrap
	}
	return w, err
}

// ShareKey gives the backup key to every server that has a backup key pair
// but no wrap yet, in every workspace that has a key, through a helper that
// holds one. A workspace with no holder online waits for the next call.
func (d *Deps) ShareKey(ctx context.Context) error {
	rows, err := d.Pool.Query(ctx, `select s.workspace_id, s.id, k.public_key from servers s
		join helper_backup_keys k on k.server_id = s.id
		where s.removed_at is null
		and not exists (select 1 from backup_key_wraps w where w.workspace_id = s.workspace_id and w.server_id = s.id)
		and exists (select 1 from backup_key_wraps w where w.workspace_id = s.workspace_id)
		order by s.workspace_id, s.created_at`)
	if err != nil {
		return err
	}
	waiting := map[uuid.UUID][]helperKey{}
	var order []uuid.UUID
	for rows.Next() {
		var ws uuid.UUID
		var h helperKey
		if err := rows.Scan(&ws, &h.server, &h.public); err != nil {
			rows.Close()
			return err
		}
		if _, ok := waiting[ws]; !ok {
			order = append(order, ws)
		}
		waiting[ws] = append(waiting[ws], h)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, ws := range order {
		if err := d.share(ctx, ws, waiting[ws]); err != nil {
			d.logf("workspace %s: could not share the backup key with new servers yet: %v", ws, err)
		}
	}
	return nil
}

func (d *Deps) share(ctx context.Context, ws uuid.UUID, to []helperKey) error {
	holder, err := d.onlineHolder(ctx, d.Pool, ws)
	if err != nil {
		return err
	}
	wrapped, err := d.WrappedFor(ctx, ws, holder)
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
	return saveWraps(ctx, d.Pool, ws, to, res.Backup.Wraps)
}
