// The window to go back, measured, and the disk guard (Phase 9
// point-in-time, task 3): the newest second is the last one the storage
// confirmed, never now; sending has stopped when a change waited over 5
// minutes or the last attempt failed with none after; the alert says so and
// clears; a drop to keep the database up ends its generation and starts the
// next at once, with a base backup, in Activity; the window spans
// generations; PostgreSQL failing to copy into the spool, a helper error
// with no place, and a stale report each count as stopped; a drop is
// matched by its place, never across two clocks.
package backups_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// base records a succeeded base backup of gen that finished at.
func (x *sched) base(t *testing.T, gen, svc uuid.UUID, finished time.Time) {
	t.Helper()
	if _, err := x.pool.Exec(context.Background(), `insert into pitr_base_backups
		(id, workspace_id, service_id, generation_id, server_id, trigger, status, name, bytes, queued_at, started_at, finished_at)
		values ($1, $2, $3, $4, $5, 'nightly', 'succeeded', 'base_1', 4096, $6, $6, $6)`,
		uuid.New(), x.ws, svc, gen, x.server, finished); err != nil {
		t.Fatal(err)
	}
}

// report is the helper's word on db's sending at now.
func (x *sched) report(t *testing.T, now time.Time, st proto.WALState) {
	t.Helper()
	x.setNow(now)
	x.d.WALReport(context.Background(), x.server, proto.Actual{WAL: []proto.WALState{st}})
}

func (x *sched) window(t *testing.T, db uuid.UUID) backups.Window {
	t.Helper()
	w, err := backups.WindowOf(context.Background(), x.pool, x.ws, db, x.getNow())
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func same(a *time.Time, b time.Time) bool { return a != nil && a.Equal(b) }

// sendingDatabase is a covered database with its first generation open.
func (x *sched) sendingDatabase(t *testing.T) (uuid.UUID, backups.Generation) {
	t.Helper()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	gens := x.gens(t, db)
	if len(gens) != 1 {
		t.Fatalf("generations = %+v", gens)
	}
	return db, gens[0]
}

func TestNewestSecondIsLastConfirmedSend(t *testing.T) {
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	st := proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix}

	// Sent, but no base backup yet: nothing to go back from.
	st.LastSentAt, st.LastOKAt = at(14, 5), at(14, 5)
	x.report(t, at(14, 6), st)
	if w := x.window(t, db); w.From != nil || w.To != nil || !w.Sending || !same(w.LastSentAt, at(14, 5)) {
		t.Fatalf("before a base backup: %+v", w)
	}

	x.base(t, g.ID, db, at(14, 10))
	st.LastSentAt, st.LastOKAt = at(14, 29), at(14, 29).Add(20*time.Second)
	x.report(t, at(14, 30), st)
	w := x.window(t, db)
	if !same(w.From, at(14, 10)) || !same(w.To, at(14, 29)) || !w.Sending {
		t.Fatalf("window = %+v", w)
	}
	// Later, with nothing new confirmed, the newest second stays put: never now.
	x.report(t, at(15, 0), st)
	if w := x.window(t, db); !same(w.To, at(14, 29)) {
		t.Fatalf("the window moved with the clock: %+v", w.To)
	}
	// A report that says less never takes a confirmed second back.
	older := st
	older.LastSentAt = at(14, 20)
	x.report(t, at(15, 1), older)
	if w := x.window(t, db); !same(w.To, at(14, 29)) {
		t.Fatalf("an older report moved the window back: %+v", w.To)
	}
	// Another database's report for this place is not taken.
	other := st
	other.ServiceID, other.LastSentAt = uuid.NewString(), at(15, 30)
	x.report(t, at(15, 31), other)
	if w := x.window(t, db); !same(w.To, at(14, 29)) {
		t.Fatalf("another database moved the window: %+v", w.To)
	}

	// Eight days on, it starts no earlier than 7 days ago.
	x.base(t, g.ID, db, day(25, 3, 0))
	st.LastSentAt, st.LastOKAt = day(25, 12, 0), day(25, 12, 0)
	x.report(t, day(25, 12, 1), st)
	if w := x.window(t, db); !same(w.From, day(25, 12, 1).Add(-backups.PITRWindow)) || !same(w.To, day(25, 12, 0)) {
		t.Fatalf("window after 8 days = %v to %v", w.From, w.To)
	}
}

func TestSendingStoppedAndTheAlert(t *testing.T) {
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	st := proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix, LastSentAt: at(14, 20), LastOKAt: at(14, 20)}
	x.report(t, at(14, 21), st)

	// A change has waited 4 minutes: still sending.
	// The helper says how long it has waited, never its own clock time.
	st.Waiting, st.WaitingBytes, st.OldestWaitingSecs = 3, 48<<20, 4*60
	x.report(t, at(14, 26), st)
	if w := x.window(t, db); !w.Sending || w.StoppedAt != nil {
		t.Fatalf("stopped after 4 minutes: %+v", w)
	}
	x.tick(t, at(14, 26))
	if x.ev.count("wal-stopped") != 0 {
		t.Fatal("alert after 4 minutes")
	}

	// Over 5 minutes: stopped, since the oldest waiting change.
	st.OldestWaitingSecs = 12 * 60
	x.report(t, at(14, 34), st)
	w := x.window(t, db)
	if w.Sending || !same(w.StoppedAt, at(14, 22)) || w.WaitingFiles != 3 || w.WaitingBytes != 48<<20 || !same(w.To, at(14, 20)) {
		t.Fatalf("window = %+v", w)
	}
	x.tick(t, at(14, 34))
	want := "wal-stopped orders-db in Shop: orders-db in Shop stopped sending its changes, 12 minutes ago. You can still go back to any second up to 14:20 UTC, but not after."
	if got := x.ev.last("wal-stopped"); got != want {
		t.Fatalf("alert = %q", got)
	}

	// It is sent again: the alert clears.
	st.Waiting, st.WaitingBytes, st.OldestWaitingSecs = 0, 0, 0
	st.LastSentAt, st.LastOKAt = at(14, 35), at(14, 35)
	x.report(t, at(14, 36), st)
	before := x.ev.count("wal-sending")
	x.tick(t, at(14, 36))
	if w := x.window(t, db); !w.Sending || w.StoppedAt != nil || !same(w.To, at(14, 35)) || x.ev.count("wal-sending") == before {
		t.Fatalf("not cleared: %+v", w)
	}

	// The last attempt failed with none after: stopped at once.
	st.LastError, st.LastErrorAt = "The storage refused the upload: access denied.", at(14, 40)
	st.Waiting, st.OldestWaitingSecs = 1, 2*60
	x.report(t, at(14, 41), st)
	if w := x.window(t, db); w.Sending || !same(w.StoppedAt, at(14, 39)) || w.Reason != st.LastError {
		t.Fatalf("a failed attempt: %+v", w)
	}

	// A report gone stale: nobody can say its changes still go out, so it
	// counts as stopped since that report.
	st.LastError, st.LastErrorAt, st.Waiting, st.OldestWaitingSecs = "", time.Time{}, 0, 0
	st.LastSentAt, st.LastOKAt = at(14, 42), at(14, 42)
	x.report(t, at(14, 43), st)
	x.setNow(at(15, 0))
	if w := x.window(t, db); w.Sending || !same(w.StoppedAt, at(14, 43)) || w.Reason != "The server has not said how sending goes since 14:43 UTC." {
		t.Fatalf("a stale report: %+v", w)
	}
}

func TestCopyingThatFailsIsStopped(t *testing.T) {
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	st := proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix, LastSentAt: at(14, 20), LastOKAt: at(14, 20)}
	x.report(t, at(14, 21), st)

	// archive_command fails: nothing reaches the spool, and PostgreSQL
	// keeps its WAL files. The spool looks idle, but sending has stopped.
	st.ArchiveFailing, st.ArchiveReady, st.ArchiveOldestSecs, st.PGWALBytes = true, 2, 3*60, 64<<20
	x.report(t, at(14, 30), st)
	w := x.window(t, db)
	if w.Sending || !w.Copying || !same(w.StoppedAt, at(14, 27)) || !strings.Contains(w.Reason, "PostgreSQL cannot copy its changes") || w.PGWALBytes != 64<<20 {
		t.Fatalf("window = %+v", w)
	}
	x.tick(t, at(14, 30))
	want := "wal-not-copied orders-db in Shop: PostgreSQL of orders-db in Shop stopped copying its changes out to be sent, 3 minutes ago. You can still go back to any second up to 14:20 UTC, but not after."
	if got := x.ev.last("wal-not-copied"); !strings.HasPrefix(got, want+" | PostgreSQL cannot copy") {
		t.Fatalf("alert = %q", got)
	}

	// Not failing, but a WAL file has waited over 5 minutes to be copied:
	// stopped too.
	st.ArchiveFailing, st.ArchiveOldestSecs = false, 6*60
	x.report(t, at(14, 31), st)
	if w := x.window(t, db); w.Sending || !w.Copying || !same(w.StoppedAt, at(14, 25)) {
		t.Fatalf("window = %+v", w)
	}
	// Copied again: sending, and the alert clears.
	st.ArchiveReady, st.ArchiveOldestSecs = 0, 0
	x.report(t, at(14, 32), st)
	before := x.ev.count("wal-sending")
	x.tick(t, at(14, 32))
	if w := x.window(t, db); !w.Sending || w.Copying || x.ev.count("wal-sending") == before {
		t.Fatalf("window = %+v", w)
	}

	// pg_wal grows though its changes are sent: an alert, no drop.
	st.PGWALBytes = backups.PGWALAlert + 1<<29
	x.report(t, at(14, 33), st)
	x.tick(t, at(14, 33))
	if w := x.window(t, db); !w.Sending {
		t.Fatalf("window = %+v", w)
	}
	if got := x.ev.last("wal-not-copied"); !strings.Contains(got, "orders-db in Shop keeps 2.5 GB of changes in its pg_wal folder.") {
		t.Fatalf("alert = %q", got)
	}
	if n := len(x.gens(t, db)); n != 1 {
		t.Fatalf("generations = %d", n)
	}
}

func TestHelperErrorWithNoPlaceIsKept(t *testing.T) {
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	x.report(t, at(14, 21), proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix, LastSentAt: at(14, 20), LastOKAt: at(14, 20)})
	// The helper could not be told where to send, or its key failed: no
	// place in the report, but the error is kept on the open generation
	// and sending counts as stopped.
	bad := proto.WALState{ServiceID: db.String(), Timeline: "0a1", LastError: "Could not make the database's key: the workspace key is missing.", Waiting: 2, OldestWaitingSecs: 60}
	x.report(t, at(14, 25), bad)
	bad.OldestWaitingSecs = 120
	x.report(t, at(14, 26), bad)
	w := x.window(t, db)
	if w.Sending || !same(w.StoppedAt, at(14, 24)) || w.Reason != bad.LastError || w.WaitingFiles != 2 || !same(w.To, at(14, 20)) {
		t.Fatalf("window = %+v", w)
	}
	x.tick(t, at(14, 26))
	if got := x.ev.last("wal-stopped"); got == "" {
		t.Fatal("no alert")
	}
}

func TestDropMatchedByPlaceAcrossClocks(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	// The helper's clock is behind: it says it dropped before the
	// generation started by ours. The place alone decides.
	st := proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix, LastSentAt: at(14, 20), LastOKAt: at(14, 20),
		DroppedAt: at(13, 50), Dropped: 3, DroppedPrefix: g.Prefix}
	x.report(t, at(14, 30), st)
	gens := x.gens(t, db)
	if len(gens) != 2 || gens[1].ID != g.ID || gens[1].EndReason != backups.GenEndDisk {
		t.Fatalf("generations = %+v", gens)
	}
	// A drop for a place no generation has: nothing acted on.
	st.DroppedAt, st.DroppedPrefix = at(14, 35), "stackstead/wal/"+db.String()+"/nowhere"
	x.report(t, at(14, 36), st)
	if n := len(x.gens(t, db)); n != 2 {
		t.Fatalf("generations = %d", n)
	}
}

func TestStoppedWords(t *testing.T) {
	to := at(14, 20)
	if got := backups.StoppedWords("Telema's PostgreSQL", at(14, 22), &to, at(14, 34)); got !=
		"Telema's PostgreSQL stopped sending its changes, 12 minutes ago. You can still go back to any second up to 14:20 UTC, but not after." {
		t.Fatal(got)
	}
	if got := backups.StoppedWords("orders-db", at(14, 0), nil, at(14, 1)); got != "orders-db stopped sending its changes, 1 minute ago. It cannot go back to any second yet." {
		t.Fatal(got)
	}
	if got := backups.StoppedWords("orders-db", at(9, 0), &to, at(14, 0)); got != "orders-db stopped sending its changes, 5 hours ago. You can still go back to any second up to 14:20 UTC, but not after." {
		t.Fatal(got)
	}
	if got := backups.GuardWords("Telema's PostgreSQL", at(15, 42), &to); got !=
		"To keep Telema's PostgreSQL running, Stackstead stopped keeping its changes at 15:42 UTC. You can go back to any second up to 14:20 UTC, but not after, until sending works again." {
		t.Fatal(got)
	}
}

func TestDiskGuardDropStartsNextGeneration(t *testing.T) {
	x := newSched(t)
	p := x.answerPITR()
	var pushed int
	x.d.Push = func(context.Context, uuid.UUID) error { pushed++; return nil }
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	st := proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix, LastSentAt: at(14, 29), LastOKAt: at(14, 29)}
	x.report(t, at(14, 30), st)

	// Sending stopped; at 15:42 the guard removed what waited, to keep the
	// database up.
	st.DroppedAt, st.Dropped, st.DroppedPrefix = at(15, 42), 40, g.Prefix
	x.report(t, at(15, 43), st)
	gens := x.gens(t, db)
	if len(gens) != 2 {
		t.Fatalf("generations = %+v", gens)
	}
	next, old := gens[0], gens[1]
	if old.ID != g.ID || old.EndReason != backups.GenEndDisk || old.EndedAt == nil || !old.EndedAt.Equal(at(15, 42)) {
		t.Fatalf("the generation the changes were missing from = %+v", old)
	}
	if next.StartReason != backups.GenStartDisk || next.EndedAt != nil || next.Timeline != "0a1" || next.Prefix == old.Prefix || next.StorageID != old.StorageID {
		t.Fatalf("the next generation = %+v", next)
	}
	if pushed == 0 {
		t.Fatal("the server was not told where to send now")
	}
	words := "To keep orders-db running, Stackstead stopped keeping its changes at 15:42 UTC. You can go back to any second up to 14:29 UTC, but not after, until sending works again."
	if got := x.ev.last("wal-dropped"); got != "wal-dropped orders-db: "+words {
		t.Fatalf("alert = %q", got)
	}
	var n int
	_ = x.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and action = 'database.pitr.dropped' and summary = $2`, x.ws, words).Scan(&n)
	if n != 1 {
		t.Fatalf("activity entries = %d", n)
	}
	w := x.window(t, db)
	if !same(w.DroppedAt, at(15, 42)) || !same(w.To, at(14, 29)) || w.Sending {
		t.Fatalf("window after the drop = %+v", w)
	}

	// The helper says so again every 30 seconds: acted on once.
	x.report(t, at(15, 44), st)
	if gens := x.gens(t, db); len(gens) != 2 {
		t.Fatalf("a drop acted on twice: %+v", gens)
	}
	_ = x.pool.QueryRow(context.Background(), `select count(*) from activity where workspace_id = $1 and action = 'database.pitr.dropped'`, x.ws).Scan(&n)
	if n != 1 {
		t.Fatalf("activity entries = %d", n)
	}

	// The next generation's base backup runs at once.
	x.settle(t, at(15, 45))
	if b := x.bases(t, next.ID); len(b) != 1 || b[0].Trigger != "now" || b[0].Status != backups.RunSucceeded {
		t.Fatalf("bases = %+v", b)
	}
	if j := p.of(proto.JobPITRBase); len(j) == 0 || j[len(j)-1].Backup.PITR.Prefix != next.Prefix {
		t.Fatalf("base jobs = %+v", j)
	}
	if x.ev.last("wal-dropped") == "" {
		t.Fatal("the alert went before sending works again")
	}

	// Sending works again, to the next generation: the alert clears and the
	// window has both, with the gap between.
	recovered := proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: next.Prefix, LastSentAt: at(15, 55), LastOKAt: at(15, 55),
		DroppedAt: at(15, 42), Dropped: 40, DroppedPrefix: g.Prefix}
	x.report(t, at(15, 56), recovered)
	before := x.ev.count("wal-sending")
	x.tick(t, at(15, 56))
	w = x.window(t, db)
	if w.DroppedAt != nil || !w.Sending || !same(w.To, at(15, 55)) || !same(w.From, at(14, 10)) || x.ev.count("wal-sending") == before {
		t.Fatalf("window after recovery = %+v", w)
	}
	if len(w.Generations) != 2 || w.Generations[0].From == nil || !same(w.Generations[0].To, at(15, 55)) ||
		!same(w.Generations[1].From, at(14, 10)) || !same(w.Generations[1].To, at(14, 29)) {
		t.Fatalf("generations = %+v", w.Generations)
	}
}

func TestDroppedGenerationCountsNoLaterSend(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	// The guard dropped changes while the helper had nowhere to send them,
	// then learned the open generation and sent to it: those sends follow a
	// gap, so the window claims none of them.
	st := proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix, LastSentAt: at(14, 50), LastOKAt: at(14, 50),
		DroppedAt: at(14, 40), Dropped: 12, DroppedPrefix: "-"}
	x.report(t, at(14, 51), st)
	gens := x.gens(t, db)
	if len(gens) != 2 || gens[1].EndReason != backups.GenEndDisk {
		t.Fatalf("generations = %+v", gens)
	}
	if w := x.window(t, db); w.To != nil {
		t.Fatalf("the window claims a second after a gap: %v", w.To)
	}
}

// droppedAt is when the disk guard's drop was put on generation g, if it was.
func (x *sched) droppedAt(t *testing.T, g uuid.UUID) *time.Time {
	t.Helper()
	var at *time.Time
	if err := x.pool.QueryRow(context.Background(), `select dropped_at from pitr_generations where id = $1`, g).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

// #1024: a drop made while the helper had no place ("-") belongs to the
// timeline it was on. When that timeline has since ended, the drop is put
// on its own generation and never ends the new timeline's.
func TestDashDropOfAnOldTimelineLeavesTheNewOne(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 1))
	tl := x.newTimeline(t, db)
	x.settle(t, at(14, 5))
	gens := x.gens(t, db)
	if len(gens) != 2 || gens[0].Timeline != tl || gens[0].EndedAt != nil || gens[1].ID != g.ID || gens[1].EndedAt == nil {
		t.Fatalf("generations before the drop = %+v", gens)
	}
	next := gens[0]
	x.report(t, at(14, 21), proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: "-",
		DroppedAt: at(14, 20), Dropped: 4, DroppedPrefix: "-"})
	gens = x.gens(t, db)
	if len(gens) != 2 || gens[0].ID != next.ID || gens[0].EndedAt != nil || x.droppedAt(t, next.ID) != nil {
		t.Fatalf("the old timeline's drop ended the new one: %+v", gens)
	}
	if !same(x.droppedAt(t, g.ID), at(14, 20)) {
		t.Fatal("the old timeline's drop was not put on its own generation")
	}
	// Said again every 30 seconds: acted on once.
	x.report(t, at(14, 22), proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: "-",
		DroppedAt: at(14, 20), Dropped: 4, DroppedPrefix: "-"})
	if gens := x.gens(t, db); len(gens) != 2 || gens[0].EndedAt != nil {
		t.Fatalf("generations after the repeat = %+v", gens)
	}
}

// #1024: a helper back from a restart names the place it last knew. If the
// control server ended that generation meanwhile (here a storage change) and
// opened another on the same timeline, the changes were missing from the open
// one too: it ends at the drop and the next starts with a base backup.
func TestStalePlaceDropEndsTheOpenGenerationOfItsTimeline(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	ctx := context.Background()
	db, a := x.sendingDatabase(t)
	x.base(t, a.ID, db, at(14, 1))
	second := x.readyStorage(t, x.f)
	def, _ := backups.DefaultPolicy(ctx, x.pool, x.ws)
	if _, err := x.pool.Exec(ctx, `delete from backup_policy_storages where policy_id = $1 and storage_id <> $2`, def.ID, second); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `insert into backup_policy_storages (policy_id, storage_id) values ($1, $2) on conflict do nothing`, def.ID, second); err != nil {
		t.Fatal(err)
	}
	x.settle(t, at(14, 5))
	gens := x.gens(t, db)
	if len(gens) != 2 || gens[0].EndedAt != nil || gens[0].Timeline != "0a1" || gens[1].ID != a.ID {
		t.Fatalf("generations before the drop = %+v", gens)
	}
	b := gens[0]
	x.report(t, at(14, 31), proto.WALState{ServiceID: db.String(), Timeline: "0a1",
		DroppedAt: at(14, 30), Dropped: 9, DroppedPrefix: a.Prefix})
	gens = x.gens(t, db)
	if len(gens) != 3 {
		t.Fatalf("generations = %+v", gens)
	}
	if gens[1].ID != b.ID || gens[1].EndReason != backups.GenEndDisk || gens[1].EndedAt == nil || !gens[1].EndedAt.Equal(at(14, 30)) {
		t.Fatalf("the open generation the changes were missing from = %+v", gens[1])
	}
	if gens[0].StartReason != backups.GenStartDisk || gens[0].EndedAt != nil || gens[0].Timeline != "0a1" {
		t.Fatalf("the next generation = %+v", gens[0])
	}
	if !same(x.droppedAt(t, a.ID), at(14, 30)) {
		t.Fatal("the named place's generation does not show the drop")
	}
}

// #1024 review: the guard drops every spool in one pass, at one instant. An
// old timeline's drop said first must not hide the current timeline's: both
// gaps are recorded, and the open generation ends.
func TestTwoDropsAtOneInstantAreBothActedOn(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 1))
	tl := x.newTimeline(t, db)
	x.settle(t, at(14, 5))
	next := x.gens(t, db)[0]
	if next.Timeline != tl || next.EndedAt != nil {
		t.Fatalf("generations = %+v", x.gens(t, db))
	}
	x.setNow(at(14, 31))
	x.d.WALReport(context.Background(), x.server, proto.Actual{WAL: []proto.WALState{
		{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix, DroppedAt: at(14, 30), Dropped: 2, DroppedPrefix: g.Prefix},
		{ServiceID: db.String(), Timeline: tl, Prefix: next.Prefix, DroppedAt: at(14, 30), Dropped: 7, DroppedPrefix: next.Prefix},
	}})
	if !same(x.droppedAt(t, g.ID), at(14, 30)) {
		t.Fatal("the old timeline's gap was not recorded")
	}
	gens := x.gens(t, db)
	if len(gens) != 3 || gens[1].ID != next.ID || gens[1].EndReason != backups.GenEndDisk || gens[0].StartReason != backups.GenStartDisk {
		t.Fatalf("the current timeline's drop, at the same instant, was not acted on: %+v", gens)
	}
	// A "-" drop at the same instant on the old timeline, said again: acted on once.
	x.report(t, at(14, 32), proto.WALState{ServiceID: db.String(), Timeline: tl, Prefix: "-", DroppedAt: at(14, 30), Dropped: 7, DroppedPrefix: "-"})
	if n := len(x.gens(t, db)); n != 3 {
		t.Fatalf("a repeated drop ended another generation: %d generations", n)
	}
}

// #1939: the helper's restart of a database for its spool folder is
// recorded once in the app's activity, however often it is said.
func TestSpoolRestartIsRecordedOnce(t *testing.T) {
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	st := proto.WALState{ServiceID: db.String(), Timeline: "0a1", Prefix: g.Prefix, LastSentAt: at(14, 20), LastOKAt: at(14, 20), RestartedAt: at(14, 21)}
	x.report(t, at(14, 22), st)
	x.report(t, at(14, 23), st)
	var n int
	var summary string
	if err := x.pool.QueryRow(context.Background(), `select count(*), coalesce(max(summary), '') from activity where action = $1 and target_id = $2`,
		backups.ActivitySpoolRestart, db.String()).Scan(&n, &summary); err != nil {
		t.Fatal(err)
	}
	var name string
	if err := x.pool.QueryRow(context.Background(), `select name from services where id = $1`, db).Scan(&name); err != nil {
		t.Fatal(err)
	}
	// Activity is one list for the workspace: the entry names the part.
	if n != 1 || !strings.HasPrefix(summary, "Restarted "+name+" so it can reach its spool folder") {
		t.Fatalf("activity entries = %d, %q", n, summary)
	}
	st.RestartedAt = at(15, 30)
	x.report(t, at(15, 31), st)
	_ = x.pool.QueryRow(context.Background(), `select count(*) from activity where action = $1 and target_id = $2`, backups.ActivitySpoolRestart, db.String()).Scan(&n)
	if n != 2 {
		t.Fatalf("a second restart: %d entries", n)
	}
}

// whyOf is the reason a database has no window yet, and whether it is a problem.
func (x *sched) whyOf(t *testing.T, db uuid.UUID) (string, bool) {
	t.Helper()
	w := x.window(t, db)
	if w.From != nil {
		t.Fatalf("there is a window: %+v", w)
	}
	return w.WhyNone, w.NoneLate
}

func (x *sched) baseRow(t *testing.T, gen, svc uuid.UUID, status, reason string, queued time.Time, started, finished *time.Time) {
	t.Helper()
	if _, err := x.pool.Exec(context.Background(), `insert into pitr_base_backups
		(id, workspace_id, service_id, generation_id, server_id, trigger, status, reason, queued_at, started_at, finished_at)
		values ($1, $2, $3, $4, $5, 'nightly', $6, $7, $8, $9, $10)`,
		uuid.New(), x.ws, svc, gen, x.server, status, reason, queued, started, finished); err != nil {
		t.Fatal(err)
	}
}

// #1949: before its first base backup there is nothing to say but "tonight".
func TestNoWindowBeforeTheNightHasNothingToSay(t *testing.T) {
	x := newSched(t)
	db, _ := x.sendingDatabase(t)
	x.setNow(at(15, 0))
	if why, late := x.whyOf(t, db); why != "" || late {
		t.Fatalf("why = %q, late = %v", why, late)
	}
}

// #1949: a failed base backup is why, in words, and a problem.
func TestNoWindowSaysWhyItsBaseBackupFailed(t *testing.T) {
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	fin := at(4, 41)
	x.baseRow(t, g.ID, db, "failed", "The base backup did not finish: PostgreSQL cannot copy its changes into the server's spool folder", at(4, 36), &fin, &fin)
	x.setNow(at(12, 43))
	why, late := x.whyOf(t, db)
	if !late || !strings.Contains(why, "base backup failed at 04:41 UTC") || !strings.Contains(why, "spool folder.") {
		t.Fatalf("why = %q, late = %v", why, late)
	}
}

// #1949: a base backup that runs for hours, or waits for hours, is a problem.
func TestNoWindowWarnsOfABaseBackupThatRunsOrWaitsTooLong(t *testing.T) {
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	started := at(3, 0)
	x.baseRow(t, g.ID, db, "running", "", at(3, 0), &started, nil)
	x.setNow(at(3, 20))
	if why, late := x.whyOf(t, db); late || !strings.Contains(why, "is running now") {
		t.Fatalf("early: why = %q, late = %v", why, late)
	}
	x.setNow(at(6, 30)) // past its limit (3 hours: its size is not known)
	if why, late := x.whyOf(t, db); !late || !strings.Contains(why, "running since 03:00 UTC") {
		t.Fatalf("late: why = %q, late = %v", why, late)
	}
}

// #1949: no base backup was ever queued though a nightly backup went through
// after the night's slot passed.
func TestNoWindowAFewHoursAfterANightlyBackupIsAProblem(t *testing.T) {
	x := newSched(t)
	db, _ := x.sendingDatabase(t) // its generation started on the 17th at 14:00
	if _, err := x.pool.Exec(context.Background(), `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, trigger, queued_at, started_at, finished_at)
		values ($1, $2, $3, $4, $5, 'database', 'succeeded', 'schedule', $6, $6, $7)`, uuid.New(), x.ws, db, x.st, x.server, at(14, 30), at(14, 35)); err != nil {
		t.Fatal(err)
	}
	// The night's slot has not passed since the generation started: waiting is right.
	x.setNow(at(23, 0))
	if why, late := x.whyOf(t, db); why != "" || late {
		t.Fatalf("before the night: why = %q, late = %v", why, late)
	}
	if _, err := x.pool.Exec(context.Background(), `update backup_runs set finished_at = $1 where service_id = $2`, day(18, 3, 35), db); err != nil {
		t.Fatal(err)
	}
	x.setNow(day(18, 4, 0))
	if why, late := x.whyOf(t, db); late {
		t.Fatalf("an hour on: why = %q, late = %v", why, late)
	}
	x.setNow(day(18, 8, 0))
	if why, late := x.whyOf(t, db); !late || !strings.Contains(why, "nightly backup finished at 03:35 UTC") {
		t.Fatalf("hours on: why = %q, late = %v", why, late)
	}
}

// #1949: an idle database, where the only change sent after its base backup
// is the one the helper starts, still opens its window: the base backup
// finishes at WAL-G's time, on the clock the sends are timed on.
func TestIdleDatabaseWindowOpensWithTheChangeAfterItsBase(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	prev := x.f.answer
	walgFinish := at(14, 4).Add(30 * time.Second)
	x.f.answer = func(s uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		r, ok := prev(s, j)
		if ok && j.Kind == proto.JobPITRBase && r.OK {
			r.Backup.Base.FinishedAt = walgFinish
		}
		return r, ok
	}
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	x.newTimeline(t, db)
	x.settle(t, at(14, 5))
	g := x.gens(t, db)[0]
	b := x.bases(t, g.ID)
	if len(b) != 1 || b[0].Status != backups.RunSucceeded || b[0].FinishedAt == nil || !b[0].FinishedAt.Equal(walgFinish) {
		t.Fatalf("bases = %+v", b)
	}
	// The helper's nudge segment is the only change sent, a moment after WAL-G finished.
	sent := walgFinish.Add(2 * time.Second)
	x.report(t, at(14, 9), proto.WALState{ServiceID: db.String(), Timeline: g.Timeline, Prefix: g.Prefix, LastSentAt: sent, LastOKAt: sent})
	w := x.window(t, db)
	if !same(w.From, walgFinish) || !same(w.To, sent) || w.WhyNone != "" {
		t.Fatalf("window = %+v", w)
	}
}

// #1949: the base backup is done but nothing was sent after it.
func TestNoWindowAfterABaseBackupWithNothingSentAfterIt(t *testing.T) {
	x := newSched(t)
	db, g := x.sendingDatabase(t)
	x.base(t, g.ID, db, at(14, 10))
	x.setNow(at(14, 20))
	if why, late := x.whyOf(t, db); late || !strings.Contains(why, "opens with the next change sent") {
		t.Fatalf("soon: why = %q, late = %v", why, late)
	}
	x.setNow(at(18, 0))
	if why, late := x.whyOf(t, db); !late || !strings.Contains(why, "no change has been sent since") {
		t.Fatalf("hours on: why = %q, late = %v", why, late)
	}
}
