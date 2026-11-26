package backups

// The window to go back (Phase 9 point-in-time, task 3; design 5.2 and
// 5.5). Each helper reports, in Actual, how each database's sending is
// doing; the control server keeps it on the generation it belongs to. The
// newest second that can be gone back to is the last one the storage
// confirmed, never "now". Sending has stopped when a change has waited
// over 5 minutes, or the last attempt failed with none after it. When the
// disk guard dropped changes to keep a database up, its generation ends
// there and the next starts at once, with a base backup.

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Sending's limits.
const (
	// StoppedAfter is how long a change may wait before sending counts as
	// stopped.
	StoppedAfter = 5 * time.Minute
	// reportStale is how old a helper's report may be and still count.
	reportStale = 5 * time.Minute
	// GenStartDisk and GenEndDisk: the disk guard dropped changes.
	GenStartDisk = "disk"
	GenEndDisk   = "disk"
)

// Window is how far a database can go back, and how its sending is doing.
type Window struct {
	// From and To are the oldest and the newest second it can go back to;
	// nil while there is none yet (before its first base backup is sent).
	From *time.Time `json:"from"`
	To   *time.Time `json:"to"`
	// Sending is true while its changes reach the storage. StoppedAt is
	// when the oldest change still waiting was made, while stopped.
	Sending    bool       `json:"sending"`
	LastSentAt *time.Time `json:"lastSentAt"`
	StoppedAt  *time.Time `json:"stoppedAt"`
	Reason     string     `json:"reason,omitempty"`
	// Waiting is what waits on the server now.
	WaitingFiles int   `json:"waitingFiles"`
	WaitingBytes int64 `json:"waitingBytes"`
	// DroppedAt is when the disk guard last dropped changes, while the
	// generation it started has sent nothing yet.
	DroppedAt   *time.Time         `json:"droppedAt"`
	Generations []GenerationWindow `json:"generations"`
}

// GenerationWindow is one generation's part of the window.
type GenerationWindow struct {
	ID          uuid.UUID  `json:"id"`
	Timeline    string     `json:"timeline"`
	StartReason string     `json:"startReason"`
	EndReason   string     `json:"endReason,omitempty"`
	StartedAt   time.Time  `json:"startedAt"`
	EndedAt     *time.Time `json:"endedAt"`
	From        *time.Time `json:"from"`
	To          *time.Time `json:"to"`
}

// sendState is a generation's sending, as last reported.
type sendState struct {
	Generation
	lastSentAt, lastOKAt, lastErrorAt, oldestWaitingAt, reportedAt, droppedAt *time.Time
	lastError                                                                 string
	waitingFiles                                                              int
	waitingBytes                                                              int64
}

const sendCols = genCols + `, last_sent_at, last_ok_at, last_error_at, oldest_waiting_at, reported_at, dropped_at, last_error, waiting_files, waiting_bytes`

func scanSend(r pgx.Row) (sendState, error) {
	var g sendState
	err := r.Scan(&g.ID, &g.WorkspaceID, &g.ServiceID, &g.StorageID, &g.Timeline, &g.Prefix, &g.StartReason, &g.StartedAt, &g.EndedAt, &g.EndReason, &g.RemovedAt,
		&g.lastSentAt, &g.lastOKAt, &g.lastErrorAt, &g.oldestWaitingAt, &g.reportedAt, &g.droppedAt, &g.lastError, &g.waitingFiles, &g.waitingBytes)
	return g, err
}

// stopped says whether g's sending has stopped at now, and since when.
func (g sendState) stopped(now time.Time) (bool, *time.Time) {
	if g.EndedAt != nil || g.reportedAt == nil || now.Sub(*g.reportedAt) > reportStale {
		return false, nil
	}
	if g.oldestWaitingAt != nil && g.waitingFiles > 0 && now.Sub(*g.oldestWaitingAt) > StoppedAfter {
		return true, g.oldestWaitingAt
	}
	if g.lastErrorAt != nil && (g.lastOKAt == nil || g.lastOKAt.Before(*g.lastErrorAt)) {
		since := g.lastErrorAt
		if g.oldestWaitingAt != nil && g.oldestWaitingAt.Before(*since) {
			since = g.oldestWaitingAt
		}
		return true, since
	}
	return false, nil
}

// WindowOf is database svc's window at now, across its generations.
func WindowOf(ctx context.Context, q db.Querier, ws, svc uuid.UUID, now time.Time) (Window, error) {
	w := Window{Generations: []GenerationWindow{}}
	rows, err := q.Query(ctx, `select `+sendCols+` from pitr_generations where workspace_id = $1 and service_id = $2 and removed_at is null
		order by started_at desc, id desc`, ws, svc)
	if err != nil {
		return w, err
	}
	gens, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (sendState, error) { return scanSend(r) })
	if err != nil {
		return w, err
	}
	keepFrom := now.Add(-PITRWindow)
	for _, g := range gens {
		gw := GenerationWindow{ID: g.ID, Timeline: g.Timeline, StartReason: g.StartReason, EndReason: g.EndReason, StartedAt: g.StartedAt, EndedAt: g.EndedAt}
		// It starts where a base backup it still keeps finished: the newest
		// at or before 7 days ago, else the oldest.
		var from *time.Time
		if err := q.QueryRow(ctx, `select coalesce(
				(select max(finished_at) from pitr_base_backups where generation_id = $1 and status = 'succeeded' and finished_at <= $2),
				(select min(finished_at) from pitr_base_backups where generation_id = $1 and status = 'succeeded'))`, g.ID, keepFrom).Scan(&from); err != nil {
			return w, err
		}
		if from != nil && g.lastSentAt != nil && !g.lastSentAt.Before(*from) {
			f, t := *from, *g.lastSentAt
			if f.Before(keepFrom) {
				f = keepFrom
			}
			if !t.Before(f) {
				gw.From, gw.To = &f, &t
				if w.From == nil || f.Before(*w.From) {
					w.From = &f
				}
				if w.To == nil || t.After(*w.To) {
					w.To = &t
				}
			}
		}
		if g.lastSentAt != nil && (w.LastSentAt == nil || g.lastSentAt.After(*w.LastSentAt)) {
			w.LastSentAt = g.lastSentAt
		}
		if g.EndedAt == nil {
			w.WaitingFiles, w.WaitingBytes = g.waitingFiles, g.waitingBytes
			stopped, since := g.stopped(now)
			w.Sending = !stopped && g.reportedAt != nil && now.Sub(*g.reportedAt) <= reportStale
			if stopped {
				w.StoppedAt, w.Reason = since, g.lastError
			}
			if g.StartReason == GenStartDisk && g.lastOKAt == nil {
				started := g.StartedAt
				w.DroppedAt = &started
			}
		}
		w.Generations = append(w.Generations, gw)
	}
	if w.DroppedAt != nil {
		// When the changes were dropped, as the helper said.
		for _, g := range gens {
			if g.EndReason == GenEndDisk && g.droppedAt != nil {
				at := *g.droppedAt
				w.DroppedAt = &at
				break
			}
		}
	}
	return w, nil
}

// WALReport keeps what a server's helper says about each database's
// sending on the generation it belongs to, and acts on the disk guard's
// drops.
func (d *Deps) WALReport(ctx context.Context, server uuid.UUID, a proto.Actual) {
	now := d.now()
	for _, st := range a.WAL {
		svc, err := uuid.Parse(st.ServiceID)
		if err != nil {
			continue
		}
		// Only a database of this server, and only its own place.
		var ws uuid.UUID
		var name string
		if err := d.Pool.QueryRow(ctx, `select s.workspace_id, s.name from services s join environments e on e.id = s.environment_id
			where s.id = $1 and e.server_id = $2`, svc, server).Scan(&ws, &name); err != nil {
			continue
		}
		if !st.DroppedAt.IsZero() {
			if err := d.dropped(ctx, server, ws, svc, name, st); err != nil {
				d.logf("backups: the disk guard's drop of %s: %v", name, err)
			}
		}
		// A generation the guard dropped changes from counts no send made
		// after that (they follow a gap), so the drop is taken first. Sends
		// the helper held back for it are from before.
		if st.Prefix != "" && proto.ValidWALPrefix(st.Prefix, st.ServiceID) {
			if _, err := d.Pool.Exec(ctx, `update pitr_generations set reported_at = $3,
					last_sent_at = greatest(last_sent_at, $4), last_sent_file = case when $5 = '' then last_sent_file else $5 end,
					last_ok_at = greatest(last_ok_at, $6), last_error = $7, last_error_at = $8,
					waiting_files = $9, waiting_bytes = $10, oldest_waiting_at = $11
				where service_id = $1 and prefix = $2 and workspace_id = $12 and (dropped_at is null or $13)`,
				svc, st.Prefix, now, nonZero(st.LastSentAt), st.LastSentFile, nonZero(st.LastOKAt), st.LastError, nonZero(st.LastErrorAt),
				st.Waiting, st.WaitingBytes+st.PGWALBytes, nonZero(st.OldestWaitingAt), ws, st.DroppedPrefix == st.Prefix); err != nil {
				d.logf("backups: could not keep how %s sends its changes: %v", name, err)
			}
		}
	}
}

func nonZero(t time.Time) *time.Time {
	if t.IsZero() {
		return nil
	}
	return &t
}

// dropped acts once on a drop: the generation the changes were missing from
// ends there, and the next starts at once with a base backup; it is said in
// Activity and in an alert.
func (d *Deps) dropped(ctx context.Context, server, ws, svc uuid.UUID, name string, st proto.WALState) error {
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	// The generation they were missing from: by its place, else (nothing
	// was ever sent) the one open when they were dropped.
	g, err := scanGen(tx.QueryRow(ctx, `select `+genCols+` from pitr_generations
		where workspace_id = $1 and service_id = $2 and dropped_at is null and started_at <= $4
			and (prefix = $3 or ($3 not like 'stackstead/%' and ended_at is null))
			and not exists (select 1 from pitr_generations o where o.service_id = $2 and o.dropped_at = $4)
		order by started_at desc limit 1 for update`, ws, svc, st.DroppedPrefix, st.DroppedAt))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil // already acted on
	}
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update pitr_generations set dropped_at = $2 where id = $1`, g.ID, st.DroppedAt); err != nil {
		return err
	}
	var to *time.Time
	_ = tx.QueryRow(ctx, `select last_sent_at from pitr_generations where id = $1`, g.ID).Scan(&to)
	words := GuardWords(name, st.DroppedAt, to)
	if g.EndedAt == nil {
		if _, err := tx.Exec(ctx, `update pitr_generations set ended_at = $2, end_reason = 'disk' where id = $1`, g.ID, st.DroppedAt); err != nil {
			return err
		}
		p := pitrDatabase{s: services.Service{ID: svc, WorkspaceID: ws, Name: name}, server: &server}
		if _, err := startGeneration(ctx, tx, p, g.StorageID, g.Timeline, GenStartDisk, d.now()); err != nil {
			return err
		}
	}
	if err := activity.Insert(ctx, tx, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead",
		Action: "database.pitr.dropped", TargetKind: "service", TargetID: svc.String(), Summary: words,
		Detail: map[string]any{"files": st.Dropped, "at": st.DroppedAt}}); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	if d.Notify != nil {
		if n, ok := d.Notify.(WALNotifier); ok {
			n.WALDropped(ctx, ws, svc, name, words)
		}
	}
	if err := d.push(ctx, server); err != nil {
		d.logf("backups: %v", err)
	}
	return nil
}

// WALNotifier hears when a database's changes stop being sent, are
// dropped to keep it up, and are sent again (internal/alerts).
type WALNotifier interface {
	WALStopped(ctx context.Context, ws, svc uuid.UUID, name, words, reason string)
	WALDropped(ctx context.Context, ws, svc uuid.UUID, name, words string)
	WALSending(ctx context.Context, ws, svc uuid.UUID)
}

// wallClock is how times read in these words.
func wallClock(t time.Time) string { return t.UTC().Format("15:04 UTC") }

// StoppedWords say that a database stopped sending, how long ago, and how
// far it can still go back.
func StoppedWords(name string, since time.Time, to *time.Time, now time.Time) string {
	ago := now.Sub(since).Round(time.Minute)
	agoWords := "just now"
	switch m := int(ago / time.Minute); {
	case m == 1:
		agoWords = "1 minute ago"
	case m > 1 && m < 120:
		agoWords = fmt.Sprintf("%d minutes ago", m)
	case m >= 120:
		agoWords = fmt.Sprintf("%d hours ago", m/60)
	}
	s := name + " stopped sending its changes, " + agoWords + "."
	if to == nil {
		return s + " It cannot go back to any second yet."
	}
	return s + " You can still go back to any second up to " + wallClock(*to) + ", but not after."
}

// GuardWords say that the disk guard dropped a database's changes.
func GuardWords(name string, at time.Time, to *time.Time) string {
	s := "To keep " + name + " running, Stackstead stopped keeping its changes at " + wallClock(at) + "."
	if to == nil {
		return s + " It cannot go back to any second until sending works again."
	}
	return s + " You can go back to any second up to " + wallClock(*to) + ", but not after, until sending works again."
}

// checkSending raises or clears each database's "changes not sent" alert.
func (s *Scheduler) checkSending(ctx context.Context, now time.Time) error {
	n, ok := s.d.Notify.(WALNotifier)
	if !ok {
		return nil
	}
	rows, err := s.d.Pool.Query(ctx, `select g.workspace_id, g.service_id, s.name from pitr_generations g join services s on s.id = g.service_id
		where g.ended_at is null`)
	if err != nil {
		return err
	}
	type open struct {
		ws, svc uuid.UUID
		name    string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (open, error) {
		var o open
		return o, r.Scan(&o.ws, &o.svc, &o.name)
	})
	if err != nil {
		return err
	}
	for _, o := range list {
		w, err := WindowOf(ctx, s.d.Pool, o.ws, o.svc, now)
		if err != nil {
			return err
		}
		switch {
		case w.DroppedAt != nil:
			n.WALDropped(ctx, o.ws, o.svc, o.name, GuardWords(o.name, *w.DroppedAt, w.To))
		case w.StoppedAt != nil:
			n.WALStopped(ctx, o.ws, o.svc, o.name, StoppedWords(o.name, *w.StoppedAt, w.To, now), w.Reason)
		case w.Sending:
			n.WALSending(ctx, o.ws, o.svc)
		}
	}
	return nil
}
