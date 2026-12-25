package backups

// The server's one backup slot (#1950). A helper runs one slot-taking job at
// a time: a backup, the removal of restore points or a clean-up of a storage,
// a restore into a copy, a volume removal, a database's base backup or the
// removal of its old changes, and a backup key check. Control side, every
// such job goes through slotJobs, which
//
//   - bounds it by a time limit scaled to its size, never under an hour, and
//     fails it with a plain reason when the limit runs out;
//   - fails it at once when its helper's connection ended while it ran, since
//     the helper stops its jobs with the connection and the result can never
//     come (a job that did not know waited out its whole limit while the
//     server showed online);
//   - tells the helper to stop it, so the slot is free there too;
//   - remembers what holds each server, so a run skipped behind it can say so.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Time limits of a slot-taking job. A job's limit is an hour plus the time
// to move its data at slowRate; one of unknown size gets unknownLimit. None
// goes over backupTimeout.
//
// The durations are atomic: tests shorten them while jobs of earlier tests
// may still be running.
var (
	minSlotLimit     = durationOf(time.Hour)
	unknownSlotLimit = durationOf(3 * time.Hour)
	// slowRate is a slow but working link and disk, in bytes a second.
	slowRate int64 = 2 << 20
	// cancelGrace is how long after its limit the helper has to say the job
	// ended, before the control server stops waiting and tells it to stop.
	cancelGrace = durationOf(30 * time.Second)
	// lostLook is how often a running job looks at its helper's connection.
	lostLook = durationOf(10 * time.Second)
)

// atomicDuration is a time.Duration safe to change while it is read.
type atomicDuration struct{ v atomic.Int64 }

func durationOf(d time.Duration) *atomicDuration {
	a := &atomicDuration{}
	a.v.Store(int64(d))
	return a
}

func (a *atomicDuration) get() time.Duration  { return time.Duration(a.v.Load()) }
func (a *atomicDuration) set(d time.Duration) { a.v.Store(int64(d)) }

// slotLimit is how long a job that moves bytes (0: not known) may run.
func slotLimit(bytes int64) time.Duration {
	if bytes <= 0 {
		return min(unknownSlotLimit.get(), backupTimeout)
	}
	secs := bytes / slowRate
	if secs > int64(backupTimeout/time.Second) {
		return backupTimeout
	}
	return min(minSlotLimit.get()+time.Duration(secs)*time.Second, backupTimeout)
}

// errSlot* are why a job's wait was ended by the control server.
var (
	errSlotLimit   = errors.New("past its time limit")
	errSlotOffline = errors.New("its helper went offline")
	errSlotLost    = errors.New("its helper reconnected")
)

// slotWhat names a slot-taking job in a sentence ("database base backup"),
// or false when the job does not take the slot.
func slotWhat(j proto.Job) (string, bool) {
	switch j.Kind {
	case proto.JobBackup:
		if j.Backup != nil && len(j.Backup.Parts) > 0 {
			switch j.Backup.Parts[0] {
			case PartVolumes:
				return "files backup", true
			case PartDatabase:
				return "database backup", true
			case PartSettings:
				return "settings backup", true
			}
		}
		return "backup", true
	case proto.JobPITRBase:
		return "database base backup", true
	case proto.JobPITRDrop:
		return "removal of a database's old changes", true
	case proto.JobBackupForget:
		if j.Backup != nil && j.Backup.Prune {
			return "clean-up of a storage's old restore points", true
		}
		return "removal of restore points", true
	case proto.JobBackupRestore:
		return "restore", true
	case proto.JobVolumeRemove:
		return "volume removal", true
	case proto.JobKeyProve:
		return "backup key check", true
	}
	return "", false
}

// slotService is the service a slot-taking job is for, or Nil.
func slotService(j proto.Job) uuid.UUID {
	if j.Backup == nil {
		return uuid.Nil
	}
	var id string
	switch {
	case j.Backup.PITR != nil:
		id = j.Backup.PITR.ServiceID
	case j.Backup.Database != nil:
		id = j.Backup.Database.ServiceID
	default:
		for _, t := range j.Backup.Tags {
			if v, ok := strings.CutPrefix(t, "service:"); ok {
				id = v
			}
		}
	}
	svc, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil
	}
	return svc
}

// slotHold is one job that holds a server's backup slot.
type slotHold struct {
	job     string
	what    string
	service uuid.UUID
	since   time.Time
}

// slotBook is what holds each server's slot now.
type slotBook struct {
	mu   sync.Mutex
	held map[uuid.UUID][]slotHold
}

func (b *slotBook) add(server uuid.UUID, h slotHold) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.held == nil {
		b.held = map[uuid.UUID][]slotHold{}
	}
	b.held[server] = append(b.held[server], h)
}

func (b *slotBook) remove(server uuid.UUID, job string) {
	b.mu.Lock()
	defer b.mu.Unlock()
	list := b.held[server]
	for i, h := range list {
		if h.job == job {
			b.held[server] = append(list[:i:i], list[i+1:]...)
			break
		}
	}
	if len(b.held[server]) == 0 {
		delete(b.held, server)
	}
}

// oldest is the job that has held server's slot longest.
func (b *slotBook) oldest(server uuid.UUID) (slotHold, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	var best slotHold
	found := false
	for _, h := range b.held[server] {
		if !found || h.since.Before(best.since) {
			best, found = h, true
		}
	}
	return best, found
}

// slotJobs runs the jobs that take a server's backup slot with the limits
// above; every other job goes straight to the helper.
type slotJobs struct {
	d     *Deps
	inner Jobs
}

// RunJob is Jobs.RunJob.
func (s *slotJobs) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error) {
	what, ok := slotWhat(j)
	if !ok {
		return s.inner.RunJob(ctx, server, j, logs)
	}
	if j.Timeout <= 0 {
		j.Timeout = backupTimeout
	}
	d := s.d
	d.slots.add(server, slotHold{job: j.ID, what: what, service: slotService(j), since: d.now()})
	defer d.slots.remove(server, j.ID)

	rctx, stop := context.WithCancelCause(ctx)
	defer stop(nil)
	timer := time.AfterFunc(j.Timeout+cancelGrace.get(), func() { stop(errSlotLimit) })
	defer timer.Stop()
	// The helper stops its jobs when its connection ends, so a connection
	// that began after the job was sent, or one that went, has lost its
	// result. One that began before the job was sent carried it.
	sent := time.Now()
	if d.ConnectedSince != nil {
		if _, up := d.ConnectedSince(server); up {
			go func() {
				t := time.NewTicker(lostLook.get())
				defer t.Stop()
				for {
					select {
					case <-rctx.Done():
						return
					case <-t.C:
					}
					now, up := d.ConnectedSince(server)
					switch {
					case !up:
						stop(errSlotOffline)
						return
					case now.After(sent):
						stop(errSlotLost)
						return
					}
				}
			}()
		}
	}
	res, err := s.inner.RunJob(rctx, server, j, logs)
	cause := context.Cause(rctx)
	if err != nil && (errors.Is(cause, errSlotLimit) || errors.Is(cause, errSlotOffline) || errors.Is(cause, errSlotLost)) {
		// The wait was cut short. The helper may still run the job: have it
		// stop, so its slot is free.
		cctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		_, _ = s.inner.RunJob(cctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobCancel, Target: j.ID, Timeout: 30 * time.Second}, nil)
		cancel()
		return proto.JobResult{ID: j.ID, Step: string(j.Kind), Message: slotWords(cause, what, j.Timeout)}, nil
	}
	return res, err
}

// slotWords is what a stopped job says.
func slotWords(cause error, what string, limit time.Duration) string {
	switch {
	case errors.Is(cause, errSlotOffline):
		return "The server went offline during this " + what + ", so its result was lost. It is tried again by itself."
	case errors.Is(cause, errSlotLost):
		return "The server's helper reconnected during this " + what + ", and a job does not survive that, so its result was lost. It is tried again by itself."
	}
	return fmt.Sprintf("This %s did not finish within %s, so it was stopped and the server's backup slot was freed. The next run tries again.", what, proto.LimitWords(limit))
}

// WithSlots makes d send its slot-taking jobs through slotJobs (once).
func (d *Deps) WithSlots() {
	if d.Jobs == nil {
		return
	}
	if _, ok := d.Jobs.(*slotJobs); !ok {
		d.Jobs = &slotJobs{d: d, inner: d.Jobs}
	}
}

// heldBy says what holds server's backup slot, as "ingenuary's database base
// backup had been running on biokpo since 03:00 UTC", or "" when nothing
// known does. The jobs this control server runs are asked first, then the
// records of backups and base backups.
func (d *Deps) heldBy(ctx context.Context, server uuid.UUID) string {
	var what string
	var svc uuid.UUID
	var since time.Time
	if h, ok := d.slots.oldest(server); ok {
		what, svc, since = h.what, h.service, h.since
	} else {
		var part string
		var id uuid.UUID
		var at time.Time
		err := d.Pool.QueryRow(ctx, `select 'p:' || part::text, service_id, started_at from backup_runs
			where server_id = $1 and status = 'running' and started_at is not null and service_id is not null
			union all select 'base', service_id, started_at from pitr_base_backups
			where server_id = $1 and status = 'running' and started_at is not null
			order by 3 limit 1`, server).Scan(&part, &id, &at)
		if errors.Is(err, pgx.ErrNoRows) || err != nil {
			return ""
		}
		svc, since = id, at
		switch part {
		case "base":
			what = "database base backup"
		default:
			what, _ = slotWhat(proto.Job{Kind: proto.JobBackup, Backup: &proto.BackupJob{Parts: []string{strings.TrimPrefix(part, "p:")}}})
		}
	}
	var host string
	if err := d.Pool.QueryRow(ctx, `select name from servers where id = $1`, server).Scan(&host); err != nil || host == "" {
		host = "this server"
	}
	who := "a " + what
	if svc != uuid.Nil {
		var name string
		if err := d.Pool.QueryRow(ctx, `select name from services where id = $1`, svc).Scan(&name); err == nil && name != "" {
			who = name + "'s " + what
		}
	}
	return fmt.Sprintf("%s had been running on %s since %s", who, host, wallClock(since))
}
