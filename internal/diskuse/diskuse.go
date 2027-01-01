// Package diskuse keeps what fills each server's disk (#2521, #2524). The
// helper measures it, which on a server with much data takes long; so the
// last measure is kept here and shown at once, each server is measured once a
// day for the history, and again when a person looks. From the days kept it
// says what grew, by app and part.
package diskuse

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const (
	// Fresh is how old a measure may be before looking at it starts another.
	Fresh = 10 * time.Minute
	// every is how often each server is measured with nobody looking.
	every = 24 * time.Hour
	// retry is how long after one that failed that waits.
	retry = time.Hour
	// limit bounds one measure: a little more than the helper's own.
	limit = 32 * time.Minute
	// kept is how long the days are kept.
	kept = 90
)

// Jobs sends the helper its work (deploys.Engine).
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// Keeper measures and keeps.
type Keeper struct {
	Pool *pgxpool.Pool
	Jobs Jobs
	// Connected says whether a server's helper is; nil takes every one as so.
	Connected func(server uuid.UUID) bool
	Now       func() time.Time
	Logf      func(string, ...any)

	mu      sync.Mutex
	running map[uuid.UUID]*measure
}

// measure is one under way; done is closed as it ends, with err set.
type measure struct {
	done chan struct{}
	err  error
}

func (k *Keeper) now() time.Time {
	if k.Now != nil {
		return k.Now()
	}
	return time.Now()
}

func (k *Keeper) logf(format string, args ...any) {
	if k.Logf != nil {
		k.Logf(format, args...)
	}
}

// Last is a server's last measure.
type Last struct {
	At     *time.Time // nil before the first
	Report proto.DiskReport
	// Error is why the last try failed, when it did, and TriedAt when it was.
	Error   string
	TriedAt time.Time
}

// Read reads a server's last measure; found is false when it was never tried.
func Read(ctx context.Context, q db.Querier, server uuid.UUID) (l Last, found bool, err error) {
	var raw []byte
	err = q.QueryRow(ctx, `select at, report, tried_at, error from disk_reports where server_id = $1`, server).Scan(&l.At, &raw, &l.TriedAt, &l.Error)
	if errors.Is(err, pgx.ErrNoRows) {
		return l, false, nil
	}
	if err == nil && len(raw) > 0 {
		err = json.Unmarshal(raw, &l.Report)
	}
	return l, err == nil, err
}

// Measuring says whether the server is being measured now.
func (k *Keeper) Measuring(server uuid.UUID) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.running[server] != nil
}

// ErrTooOld is a helper from before it could measure.
var ErrTooOld = errors.New("the helper does not know how to measure its disk")

// Start measures the server in the background, once at a time; the channel
// closes when it ends and errOf says how.
func (k *Keeper) Start(server uuid.UUID) (done <-chan struct{}, errOf func() error) {
	k.mu.Lock()
	defer k.mu.Unlock()
	m := k.running[server]
	if m == nil {
		m = &measure{done: make(chan struct{})}
		if k.running == nil {
			k.running = map[uuid.UUID]*measure{}
		}
		k.running[server] = m
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), limit)
			defer cancel()
			m.err = k.measure(ctx, server)
			k.mu.Lock()
			delete(k.running, server)
			k.mu.Unlock()
			close(m.done)
		}()
	}
	return m.done, func() error { return m.err }
}

// measure asks the helper and keeps its answer. One that failed keeps the
// last figures, with why.
func (k *Keeper) measure(ctx context.Context, server uuid.UUID) error {
	res, err := k.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDiskReport, Timeout: limit}, nil)
	now := k.now()
	switch {
	case err != nil:
	case !res.OK && strings.Contains(res.Message, "does not know the step"):
		err = ErrTooOld
	case !res.OK:
		err = errors.New(res.Message)
	case res.Disk == nil:
		err = errors.New("the helper could not say what fills the disk")
	}
	save := context.WithoutCancel(ctx)
	if err != nil {
		if _, e := k.Pool.Exec(save, `insert into disk_reports (server_id, tried_at, error) select id, $2, $3 from servers where id = $1
			on conflict (server_id) do update set tried_at = excluded.tried_at, error = excluded.error`, server, now, err.Error()); e != nil {
			k.logf("disk use: %v", e)
		}
		return err
	}
	return k.keep(save, server, *res.Disk, now)
}

// keep records a measure, and today's figures from it.
func (k *Keeper) keep(ctx context.Context, server uuid.UUID, rep proto.DiskReport, now time.Time) error {
	raw, err := json.Marshal(rep)
	if err != nil {
		return err
	}
	return pgx.BeginFunc(ctx, k.Pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `insert into disk_reports (server_id, at, report, tried_at, error) select id, $2, $3, $4, '' from servers where id = $1
			on conflict (server_id) do update set at = excluded.at, report = excluded.report, tried_at = excluded.tried_at, error = ''`, server, now, raw, now) // by this clock: the server's may be off
		if err != nil || tag.RowsAffected() == 0 { // the server is gone
			return err
		}
		if rep.Partial != "" {
			return nil // a volume left out would read as one that shrank, and grows back
		}
		day := now.UTC().Format(time.DateOnly)
		// Measured again the same day, a thing removed since is not in it.
		if _, err := tx.Exec(ctx, `delete from disk_days where server_id = $1 and (day = $2::date or day < $2::date - $3::int)`, server, day, kept); err != nil {
			return err
		}
		var things []string
		var envs []*uuid.UUID
		var bytes []int64
		for _, d := range rep.Data {
			things, bytes = append(things, Thing(d)), append(bytes, d.Bytes)
			var env *uuid.UUID
			if id, err := uuid.Parse(d.Environment); err == nil {
				env = &id
			}
			envs = append(envs, env)
		}
		_, err = tx.Exec(ctx, `insert into disk_days (server_id, day, thing, environment_id, bytes)
			select $1, $2::date, x.thing, x.env, x.bytes from unnest($3::text[], $4::uuid[], $5::bigint[]) as x (thing, env, bytes)
			on conflict do nothing`, server, day, things, envs, bytes)
		return err
	})
}

// Thing names what a figure is of: a volume, or what a part wrote outside
// its volumes.
func Thing(d proto.DiskData) string {
	if d.Volume != "" {
		return "volume:" + d.Volume
	}
	return "part:" + d.Service
}

// Loop measures each connected server once a day, one server at a time.
func (k *Keeper) Loop(ctx context.Context) {
	t := time.NewTimer(3 * time.Minute)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := k.Daily(ctx); err != nil {
			k.logf("disk use: %v", err)
		}
		t.Reset(10 * time.Minute)
	}
}

// Daily measures the servers whose last measure is a day old.
func (k *Keeper) Daily(ctx context.Context) error {
	now := k.now()
	rows, err := k.Pool.Query(ctx, `select s.id from servers s left join disk_reports d on d.server_id = s.id
		where s.removed_at is null and (d.server_id is null or (d.at is null or d.at < $1) and d.tried_at < $2) order by d.tried_at nulls first`, now.Add(-every), now.Add(-retry))
	if err != nil {
		return err
	}
	due, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range due {
		if k.Connected != nil && !k.Connected(id) {
			continue
		}
		done, _ := k.Start(id)
		select {
		case <-done:
		case <-ctx.Done():
			return nil
		}
	}
	return nil
}
