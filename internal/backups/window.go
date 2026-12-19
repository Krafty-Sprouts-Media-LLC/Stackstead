package backups

// The window to go back (Phase 9 point-in-time, task 3; design 5.2 and
// 5.5). Each helper reports, in Actual, how each database's sending is
// doing; the control server keeps it on the generation it belongs to. The
// newest second that can be gone back to is the last one the storage
// confirmed, never "now". Sending has stopped when a change has waited
// over 5 minutes, the last attempt failed with none after it, PostgreSQL
// cannot copy its changes into the spool, or the helper stopped
// reporting. When the
// disk guard dropped changes to keep a database up, its generation ends
// there and the next starts at once, with a base backup.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Sending's limits.
const (
	// StoppedAfter is how long a change may wait before sending counts as
	// stopped.
	StoppedAfter = 5 * time.Minute
	// reportStale is how old a helper's report may be and still count;
	// an older one counts as stopped.
	reportStale = 5 * time.Minute
	// PGWALAlert is how big a database's own pg_wal folder may grow before
	// an alert says so (the disk guard never drops for it).
	PGWALAlert = 2 << 30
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
	// Copying is true when it stopped because PostgreSQL cannot copy its
	// changes into the spool. PGWALBytes is its pg_wal folder's size.
	Copying    bool  `json:"copying"`
	PGWALBytes int64 `json:"pgWalBytes"`
	// DroppedAt is when the disk guard last dropped changes, while the
	// generation it started has sent nothing yet.
	DroppedAt *time.Time `json:"droppedAt"`
	// WhyNone says why there is no window yet, when something is known
	// about it (a base backup that failed, one still running, one that has
	// not been queued); NoneLate is true when that is a problem, not just
	// the wait for the night's base backup (#1949).
	WhyNone     string             `json:"whyNone,omitempty"`
	NoneLate    bool               `json:"noneLate,omitempty"`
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
	pgWALBytes                                                                int64
	archiveReady                                                              int
	archiveOldestAt                                                           *time.Time
	archiveFailing                                                            bool
}

const sendCols = genCols + `, last_sent_at, last_ok_at, last_error_at, oldest_waiting_at, reported_at, dropped_at, last_error, waiting_files, waiting_bytes,
	pg_wal_bytes, archive_ready, archive_oldest_at, archive_failing`

func scanSend(r pgx.Row) (sendState, error) {
	var g sendState
	err := r.Scan(&g.ID, &g.WorkspaceID, &g.ServiceID, &g.StorageID, &g.Timeline, &g.Prefix, &g.StartReason, &g.StartedAt, &g.EndedAt, &g.EndReason, &g.RemovedAt,
		&g.lastSentAt, &g.lastOKAt, &g.lastErrorAt, &g.oldestWaitingAt, &g.reportedAt, &g.droppedAt, &g.lastError, &g.waitingFiles, &g.waitingBytes,
		&g.pgWALBytes, &g.archiveReady, &g.archiveOldestAt, &g.archiveFailing)
	return g, err
}

// trouble is why a generation's changes are not reaching its storage.
type trouble struct {
	since   time.Time
	reason  string
	copying bool // PostgreSQL cannot copy them into the spool
}

// copyReason is why changes are not sent when PostgreSQL cannot copy them.
const copyReason = "PostgreSQL cannot copy its changes into the server's spool folder, so they are not sent. It keeps them in its pg_wal folder until it can, and that fills its disk."

// stopped is why g's sending has stopped at now, or nil. A generation the
// helper has not reported on yet has not stopped; one whose report went
// stale has, since nobody can say its changes still go out.
func (g sendState) stopped(now time.Time) *trouble {
	if g.EndedAt != nil || g.reportedAt == nil {
		return nil
	}
	if now.Sub(*g.reportedAt) > reportStale {
		return &trouble{since: *g.reportedAt, reason: "The server has not said how sending goes since " + wallClock(*g.reportedAt) + "."}
	}
	if g.oldestWaitingAt != nil && g.waitingFiles > 0 && now.Sub(*g.oldestWaitingAt) > StoppedAfter {
		return &trouble{since: *g.oldestWaitingAt, reason: g.lastError}
	}
	if g.lastErrorAt != nil && (g.lastOKAt == nil || g.lastOKAt.Before(*g.lastErrorAt)) {
		since := *g.lastErrorAt
		if g.oldestWaitingAt != nil && g.oldestWaitingAt.Before(since) {
			since = *g.oldestWaitingAt
		}
		return &trouble{since: since, reason: g.lastError}
	}
	stuck := g.archiveOldestAt != nil && g.archiveReady > 0 && now.Sub(*g.archiveOldestAt) > StoppedAfter
	if g.archiveFailing || stuck {
		since := *g.reportedAt
		if g.archiveOldestAt != nil && g.archiveOldestAt.Before(since) {
			since = *g.archiveOldestAt
		}
		return &trouble{since: since, reason: copyReason, copying: true}
	}
	return nil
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
	chained := keyChainSent(gens)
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
		// A generation a key change ended reaches as far as the
		// generations after it send (#251): its base and its changes,
		// then theirs, read with their own keys.
		sent := g.lastSentAt
		if g.EndReason == GenEndKey {
			sent = chained[g.ID]
		}
		if from != nil && sent != nil && !sent.Before(*from) {
			f, t := *from, *sent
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
			w.WaitingFiles, w.WaitingBytes, w.PGWALBytes = g.waitingFiles, g.waitingBytes, g.pgWALBytes
			tr := g.stopped(now)
			w.Sending = tr == nil && g.reportedAt != nil
			if tr != nil {
				since := tr.since
				w.StoppedAt, w.Reason, w.Copying = &since, tr.reason, tr.copying
			}
			if g.StartReason == GenStartDisk && g.lastOKAt == nil {
				started := g.StartedAt
				w.DroppedAt = &started
			}
		}
		w.Generations = append(w.Generations, gw)
	}
	if w.From == nil {
		for _, g := range gens {
			if g.EndedAt == nil {
				if w.WhyNone, w.NoneLate, err = whyNoWindow(ctx, q, g, now); err != nil {
					return w, err
				}
				break
			}
		}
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

// Waits after which the lack of a window is a problem, not the night's wait.
const (
	noneAfterNight = 3 * time.Hour // no window this long after a good nightly backup
)

// whyNoWindow says why open generation g has no window at now: what became of
// its newest base backup, or that none was ever queued though a nightly
// backup went through. The words end a sentence that begins "Going back to
// any second cannot start yet: " in the page. Empty: nothing to say beyond
// waiting for the night.
func whyNoWindow(ctx context.Context, q db.Querier, g sendState, now time.Time) (why string, late bool, err error) {
	bases, err := BaseBackups(ctx, q, g.WorkspaceID, g.ID)
	if err != nil {
		return "", false, err
	}
	if len(bases) == 0 {
		// None is queued before the night's slot has passed since the
		// generation started (queueBases): until then, waiting is right.
		var every, at string
		if err := q.QueryRow(ctx, `select p.every, p.at from service_backup sb join backup_policies p on p.id = sb.policy_id where sb.service_id = $1`, g.ServiceID).Scan(&every, &at); err != nil {
			return "", false, nil // no policy: nothing is queued, and nothing is promised
		}
		if every == "hour" {
			at = defaultPolicyAt
		}
		if !g.StartedAt.Before(Policy{Every: "day", At: at}.lastSlot(g.ServiceID, now)) {
			return "", false, nil
		}
		var last *time.Time
		if err := q.QueryRow(ctx, `select max(finished_at) from backup_runs where service_id = $1 and status = 'succeeded'`, g.ServiceID).Scan(&last); err != nil {
			return "", false, err
		}
		if last != nil && last.After(g.StartedAt) && now.Sub(*last) >= noneAfterNight {
			return "its nightly backup finished at " + wallClock(*last) + ", but no base backup has been queued for it.", true, nil
		}
		return "", false, nil
	}
	b := bases[0]
	switch b.Status {
	case RunFailed:
		at := b.QueuedAt
		if b.FinishedAt != nil {
			at = *b.FinishedAt
		}
		return "its base backup failed at " + wallClock(at) + ": " + sentenceEnd(b.Reason) + " It is tried again.", true, nil
	case RunSkipped:
		return "its base backup was not taken. " + sentenceEnd(b.Reason), true, nil
	case RunRunning:
		if b.StartedAt != nil && now.Sub(*b.StartedAt) > baseLimit(ctx, q, g.ServiceID) {
			return "its base backup has been running since " + wallClock(*b.StartedAt) + ", longer than its time limit.", true, nil
		}
		return "its base backup is running now.", false, nil
	case RunQueued:
		if now.Sub(b.QueuedAt) > staleAfter {
			return "its base backup has waited since " + wallClock(b.QueuedAt) + " for the server's backup slot.", true, nil
		}
		return "", false, nil
	case RunSucceeded:
		if b.FinishedAt != nil && now.Sub(*b.FinishedAt) >= noneAfterNight {
			return "its base backup finished at " + wallClock(*b.FinishedAt) + ", but no change has been sent since.", true, nil
		}
		return "its base backup finished, and the window opens with the next change sent.", false, nil
	}
	return "", false, nil
}

// sentenceEnd is s as a sentence with its full stop.
func sentenceEnd(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.HasSuffix(s, ".") || strings.HasSuffix(s, "!") || strings.HasSuffix(s, "?") {
		return s
	}
	return s + "."
}

// keyChainSent is, for each generation a key change ended, the newest
// second sent by it or the generations that followed it on the same
// timeline, each started by a key change (#251).
func keyChainSent(gens []sendState) map[uuid.UUID]*time.Time {
	out := map[uuid.UUID]*time.Time{}
	var reach func(g sendState) *time.Time
	reach = func(g sendState) *time.Time {
		best := g.lastSentAt
		if g.EndReason != GenEndKey || g.EndedAt == nil {
			return best
		}
		if n := nextByKey(gens, g); n != nil {
			if t := reach(*n); t != nil && (best == nil || t.After(*best)) {
				best = t
			}
		}
		return best
	}
	for _, g := range gens {
		if g.EndReason == GenEndKey {
			out[g.ID] = reach(g)
		}
	}
	return out
}

// nextByKey is the generation a key change started after g ended, on g's
// timeline, or nil.
func nextByKey(gens []sendState, g sendState) *sendState {
	var next *sendState
	for i := range gens {
		n := &gens[i]
		if n.ID == g.ID || n.Timeline != g.Timeline || n.StartReason != GenStartKey || n.StartedAt.Before(*g.EndedAt) {
			continue
		}
		if next == nil || n.StartedAt.Before(next.StartedAt) {
			next = n
		}
	}
	return next
}

// spoolRestarted records in the workspace's activity that the helper restarted its
// database so it reaches its spool folder (#1939), once for each restart:
// the helper says it with every report until it is replaced.
func (d *Deps) spoolRestarted(ctx context.Context, ws, svc uuid.UUID, at time.Time) {
	stamp := at.UTC().Format(time.RFC3339)
	var seen bool
	if err := d.Pool.QueryRow(ctx, `select exists (select 1 from activity where workspace_id = $1 and action = $2
		and target_id = $3 and detail->>'restartedAt' = $4)`, ws, ActivitySpoolRestart, svc.String(), stamp).Scan(&seen); err != nil || seen {
		if err != nil {
			d.logf("backups: could not check the activity of the restart of %s: %v", svc, err)
		}
		return
	}
	// Activity is one list for the workspace: name the part, so it is known which one.
	name := "the database"
	var part string
	if err := d.Pool.QueryRow(ctx, `select name from services where id = $1 and workspace_id = $2`, svc, ws).Scan(&part); err == nil && part != "" {
		name = part
	}
	if err := activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead",
		Action: ActivitySpoolRestart, TargetKind: "service", TargetID: svc.String(),
		Summary: "Restarted " + name + " so it can reach its spool folder (where it keeps its changes until they are sent)",
		Detail:  map[string]any{"restartedAt": stamp}}); err != nil {
		d.logf("backups: could not record the restart of %s: %v", svc, err)
	}
}

// ActivitySpoolRestart is the activity action of that restart.
const ActivitySpoolRestart = "database.spool-restart"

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
		if !st.RestartedAt.IsZero() {
			d.spoolRestarted(ctx, ws, svc, st.RestartedAt)
		}
		// Ages, not the helper's times, so the two clocks are never
		// compared.
		var oldest, copyOldest *time.Time
		if st.Waiting > 0 {
			t := now.Add(-time.Duration(st.OldestWaitingSecs) * time.Second)
			oldest = &t
		}
		if st.ArchiveReady > 0 {
			t := now.Add(-time.Duration(st.ArchiveOldestSecs) * time.Second)
			copyOldest = &t
		}
		switch {
		case st.Prefix != "" && proto.ValidWALPrefix(st.Prefix, st.ServiceID):
			// A generation the guard dropped changes from counts no send
			// made after that (they follow a gap), so the drop is taken
			// first. Sends the helper held back for it are from before.
			if _, err := d.Pool.Exec(ctx, `update pitr_generations set reported_at = $3,
					last_sent_at = greatest(last_sent_at, $4), last_sent_file = case when $5 = '' then last_sent_file else $5 end,
					last_ok_at = greatest(last_ok_at, $6), last_error = $7, last_error_at = $8,
					waiting_files = $9, waiting_bytes = $10, oldest_waiting_at = $11,
					pg_wal_bytes = $14, archive_ready = $15, archive_oldest_at = $16, archive_failing = $17
				where service_id = $1 and prefix = $2 and workspace_id = $12 and (dropped_at is null or $13)`,
				svc, st.Prefix, now, nonZero(st.LastSentAt), st.LastSentFile, nonZero(st.LastOKAt), st.LastError, nonZero(st.LastErrorAt),
				st.Waiting, st.WaitingBytes, oldest, ws, st.DroppedPrefix == st.Prefix,
				st.PGWALBytes, st.ArchiveReady, copyOldest, st.ArchiveFailing); err != nil {
				d.logf("backups: could not keep how %s sends its changes: %v", name, err)
			}
		case st.Prefix == "":
			// The helper does not know where to send (it could not be told,
			// or its key or storage failed): kept on the open generation,
			// so it is said, never a silent gap.
			if _, err := d.Pool.Exec(ctx, `update pitr_generations set reported_at = $3, last_error = $4,
					last_error_at = case when $4 = '' then null when last_error = $4 and last_error_at is not null then last_error_at else $3 end,
					waiting_files = $5, waiting_bytes = $6, oldest_waiting_at = $7,
					pg_wal_bytes = $8, archive_ready = $9, archive_oldest_at = $10, archive_failing = $11
				where service_id = $1 and workspace_id = $2 and ended_at is null`,
				svc, ws, now, st.LastError, st.Waiting, st.WaitingBytes, oldest,
				st.PGWALBytes, st.ArchiveReady, copyOldest, st.ArchiveFailing); err != nil {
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
	// The generation they were missing from: by its place alone (the
	// helper's clock is never compared with ours). When the helper had no
	// place yet ("-"): the newest of the timeline it was on, the open one
	// first; a helper that says no timeline gets the open one, as before.
	// So a drop on a timeline that has since ended never ends the new
	// timeline's generation (#1024).
	g, err := scanGen(tx.QueryRow(ctx, `select `+genCols+` from pitr_generations
		where workspace_id = $1 and service_id = $2 and dropped_at is null
			and (prefix = $3 or ($3 = '-' and (case when $5 = '' then ended_at is null else timeline = $5 end)))
			and ($3 <> '-' or not exists (select 1 from pitr_generations o where o.service_id = $2 and o.dropped_at = $4
				and ($5 = '' or o.timeline = $5)))
		order by ended_at is null desc, started_at desc limit 1 for update`, ws, svc, st.DroppedPrefix, st.DroppedAt, st.Timeline))
	// A drop by place is acted on once because its generation then has a
	// dropped_at. A "-" drop is matched by its timeline, so a repeat would
	// land on the generation started after it: it is known by its time on
	// that timeline. Two drops at one instant (the guard drops every spool
	// in one pass) are both acted on (#1024 review).
	if errors.Is(err, pgx.ErrNoRows) {
		var done bool
		_ = tx.QueryRow(ctx, `select exists (select 1 from pitr_generations where service_id = $1 and dropped_at = $2
			and (prefix = $3 or $4 = '' or timeline = $4))`, svc, st.DroppedAt, st.DroppedPrefix, st.Timeline).Scan(&done)
		if _, seen := d.unmatched.LoadOrStore(svc.String()+st.DroppedAt.String(), true); !done && !seen {
			d.logf("backups: the disk guard dropped changes of %s for %s at %s, but no generation of it has that place", name, st.DroppedPrefix, st.DroppedAt)
		}
		return nil // already acted on, or nothing to act on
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
	open := &g
	if g.EndedAt != nil {
		open = nil
		// The place named was already ended, not by a drop (a storage change,
		// say), while another generation of the same timeline is open: a
		// helper back from a restart named the place it last knew, and the
		// changes it dropped were missing from the open one too (#1024).
		if g.EndReason != GenEndDisk && st.DroppedPrefix != "-" && st.Timeline != "" && st.Timeline == g.Timeline {
			o, err := scanGen(tx.QueryRow(ctx, `select `+genCols+` from pitr_generations
				where workspace_id = $1 and service_id = $2 and timeline = $3 and ended_at is null and dropped_at is null
				order by started_at desc limit 1 for update`, ws, svc, g.Timeline))
			switch {
			case err == nil:
				if _, err := tx.Exec(ctx, `update pitr_generations set dropped_at = $2 where id = $1`, o.ID, st.DroppedAt); err != nil {
					return err
				}
				open = &o
			case !errors.Is(err, pgx.ErrNoRows):
				return err
			}
		}
	}
	if open != nil {
		if _, err := tx.Exec(ctx, `update pitr_generations set ended_at = $2, end_reason = 'disk' where id = $1`, open.ID, st.DroppedAt); err != nil {
			return err
		}
		p := pitrDatabase{s: services.Service{ID: svc, WorkspaceID: ws, Name: name}, server: &server}
		if _, err := startGeneration(ctx, tx, p, open.StorageID, open.Timeline, GenStartDisk, d.now()); err != nil {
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
	// WALNotCopied: PostgreSQL cannot copy its changes into the spool, or
	// its pg_wal folder grows; its disk fills while it lasts.
	WALNotCopied(ctx context.Context, ws, svc uuid.UUID, name, words, reason string)
	WALSending(ctx context.Context, ws, svc uuid.UUID)
}

// wallClock is how times read in these words.
func wallClock(t time.Time) string { return t.UTC().Format("15:04 UTC") }

// StoppedWords say that a database stopped sending, how long ago, and how
// far it can still go back.
func StoppedWords(name string, since time.Time, to *time.Time, now time.Time) string {
	return name + " stopped sending its changes, " + agoWords(now.Sub(since)) + "." + stillWords(to)
}

// agoWords is how long ago, in words.
func agoWords(ago time.Duration) string {
	switch m := int(ago.Round(time.Minute) / time.Minute); {
	case m == 1:
		return "1 minute ago"
	case m > 1 && m < 120:
		return fmt.Sprintf("%d minutes ago", m)
	case m >= 120:
		return fmt.Sprintf("%d hours ago", m/60)
	}
	return "just now"
}

// stillWords say how far a database that stopped can still go back.
func stillWords(to *time.Time) string {
	if to == nil {
		return " It cannot go back to any second yet."
	}
	return " You can still go back to any second up to " + wallClock(*to) + ", but not after."
}

// CopyWords say that PostgreSQL cannot copy a database's changes out.
func CopyWords(name string, since time.Time, to *time.Time, now time.Time) string {
	return "PostgreSQL of " + name + " stopped copying its changes out to be sent, " + agoWords(now.Sub(since)) + "." + stillWords(to)
}

// PGWALWords say that a database's pg_wal folder grows though its changes
// are sent.
func PGWALWords(name string, bytes int64) string {
	return fmt.Sprintf("%s keeps %.1f GB of changes in its pg_wal folder. They are sent, but something holds on to them (a replication slot, or wal_keep_size), and its disk fills as they grow.",
		name, float64(bytes)/(1<<30))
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
	rows, err := s.d.Pool.Query(ctx, `select g.workspace_id, g.service_id, s.name, p.name, coalesce(p.slug, '') from pitr_generations g join services s on s.id = g.service_id
		join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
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
		var app, slug string
		err := r.Scan(&o.ws, &o.svc, &o.name, &app, &slug)
		o.name = alerts.PartLabel(o.name, app, slug) // two apps' databases can share a name (#1940)
		return o, err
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
		case w.StoppedAt != nil && w.Copying:
			n.WALNotCopied(ctx, o.ws, o.svc, o.name, CopyWords(o.name, *w.StoppedAt, w.To, now), w.Reason)
		case w.StoppedAt == nil && w.PGWALBytes >= PGWALAlert:
			n.WALNotCopied(ctx, o.ws, o.svc, o.name, PGWALWords(o.name, w.PGWALBytes), "")
		case w.StoppedAt != nil:
			n.WALStopped(ctx, o.ws, o.svc, o.name, StoppedWords(o.name, *w.StoppedAt, w.To, now), w.Reason)
		case w.Sending:
			n.WALSending(ctx, o.ws, o.svc)
		}
	}
	return nil
}
