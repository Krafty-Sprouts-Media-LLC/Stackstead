// #546, the copy: a move backs up every part with data on A, copies the
// images to B, restores each part into a hidden copy on B and checks it
// against its backup; any failure, or a control server that restarted part
// way, puts back: B's copies and their volumes go, A is never changed.
package backups_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// moveWorld is a restore world with a second server, B, that holds the
// backup key, and a record of where jobs and images went.
type moveWorld struct {
	*restoreWorld
	to     uuid.UUID
	mu     sync.Mutex
	images []string                   // "tag from->to"
	jobsOn map[string][]proto.JobKind // server -> job kinds
	quiet  []proto.MoveQuietJob       // A's quiet-time jobs, as sent
	overs  int                        // restores over a copy's volumes
}

func newMoveWorld(t *testing.T) *moveWorld {
	t.Helper()
	backups.SetMovePoll(10 * time.Millisecond)
	backups.SetMoveRenew(20 * time.Millisecond)
	t.Cleanup(func() { backups.SetMovePoll(2 * time.Second); backups.SetMoveRenew(30 * time.Second) })
	r := newRestoreWorld(t)
	m := &moveWorld{restoreWorld: r, to: uuid.Must(uuid.NewV7()), jobsOn: map[string][]proto.JobKind{}}
	ctx := context.Background()
	if _, err := r.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-02')`, m.to, r.ws); err != nil {
		t.Fatal(err)
	}
	r.f.join(t, r.world, m.to)
	if err := r.d.ShareKey(ctx); err != nil {
		t.Fatal(err)
	}
	r.d.CopyImage = func(_ context.Context, tag string, from, to uuid.UUID) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.images = append(m.images, tag+" "+name(from, r.server, m.to)+"->"+name(to, r.server, m.to))
		return nil
	}
	// Only copies with something to run are running.
	r.d.Actual = func(uuid.UUID) (proto.Actual, bool) {
		var a proto.Actual
		rows, _ := r.pool.Query(context.Background(), `select id from services where restore_of is not null and running_spec is not null`)
		for rows.Next() {
			var id uuid.UUID
			_ = rows.Scan(&id)
			a.Services = append(a.Services, proto.ActualService{ID: id.String(), Containers: []proto.ContainerState{{ServiceID: id.String(), State: "running"}}})
		}
		rows.Close()
		return a, true
	}
	m.answer(nil)
	r.setNow(at(3, 0))
	return m
}

func name(id, a, b uuid.UUID) string {
	switch id {
	case a:
		return "A"
	case b:
		return "B"
	}
	return "?"
}

// answer records each job's server, then answers as the restore world does,
// or as more says first.
func (m *moveWorld) answer(more func(server uuid.UUID, j proto.Job) (proto.JobResult, bool)) {
	m.f.answer = func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		m.mu.Lock()
		k := name(server, m.server, m.to)
		m.jobsOn[k] = append(m.jobsOn[k], j.Kind)
		if j.MoveQuiet != nil {
			m.quiet = append(m.quiet, *j.MoveQuiet)
		}
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Over {
			m.overs++
		}
		m.mu.Unlock()
		if more != nil {
			if res, ok := more(server, j); ok {
				return res, true
			}
		}
		if j.Kind == proto.JobMoveQuiet {
			res := proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{Quiet: true}}
			if j.MoveQuiet.Op == proto.MoveQuietUndo {
				res.MoveQuiet = &proto.MoveQuietResult{Undone: true}
			}
			return res, true
		}
		if j.Kind == proto.JobBackupRestore {
			res := proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}
			if j.Backup.Into != nil && j.Backup.Into.Database != nil {
				res.Backup.Tables = []proto.Count{{Name: "orders", N: 3}}
			}
			return res, true
		}
		return proto.JobResult{}, false
	}
}

func (m *moveWorld) on(server string) []proto.JobKind {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.jobsOn[server])
}

func (m *moveWorld) start(t *testing.T) uuid.UUID {
	t.Helper()
	id, err := m.d.StartMove(context.Background(), backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to, StorageID: m.st})
	if err != nil {
		t.Fatal(err)
	}
	return id
}

type moveRow struct {
	state, step, err string
	restore          *uuid.UUID
}

func (m *moveWorld) row(t *testing.T, id uuid.UUID) moveRow {
	t.Helper()
	var r moveRow
	var restore *string
	if err := m.pool.QueryRow(context.Background(), `select state, step, error, detail->>'restore' from moves where id = $1`, id).
		Scan(&r.state, &r.step, &r.err, &restore); err != nil {
		t.Fatal(err)
	}
	if restore != nil {
		u := uuid.MustParse(*restore)
		r.restore = &u
	}
	return r
}

// quietOps are A's quiet-time steps so far, renewals counted once.
func (m *moveWorld) quietOps() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []string
	for _, q := range m.quiet {
		if len(out) > 0 && out[len(out)-1] == q.Op && q.Op == proto.MoveQuietRenew {
			continue
		}
		out = append(out, q.Op)
	}
	return out
}

// wait ticks the scheduler (which runs the move's backups) until the move
// has its last copy on B, or ends.
func (m *moveWorld) wait(t *testing.T, id uuid.UUID) moveRow {
	t.Helper()
	for range 500 {
		m.tick(t, m.getNow())
		r := m.row(t, id)
		if r.state != "running" || r.step == backups.MoveStepRestored {
			if r.state != "running" {
				m.d.WaitRestores()
			}
			return r
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the move did not finish its copy: %+v", m.row(t, id))
	return moveRow{}
}

func (m *moveWorld) copies(t *testing.T) int {
	t.Helper()
	var n int
	if err := m.pool.QueryRow(context.Background(), `select count(*) from services where restore_of is not null`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMoveCopiesEachPartToTheNewServer(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	id := m.start(t)
	got := m.wait(t, id)
	if got.state != "running" || got.step != backups.MoveStepRestored || got.restore == nil {
		t.Fatalf("move = %+v", got)
	}
	// Steps 1 and 5: a backup of each part with data, on A, with no
	// retention, and a last one in the quiet time.
	for _, svc := range []uuid.UUID{m.notes, m.db} {
		var moveRuns []backups.Run
		for _, r := range m.runs(t, svc) {
			if r.Trigger == backups.TriggerMove {
				moveRuns = append(moveRuns, r)
			}
		}
		if len(moveRuns) != 2 {
			t.Fatalf("the move's runs of %s = %+v", svc, moveRuns)
		}
		for _, r := range moveRuns {
			if r.ServerID != m.server || r.StorageID != m.st || r.Status != backups.RunSucceeded {
				t.Fatalf("the move's runs of %s = %+v", svc, moveRuns)
			}
		}
	}
	m.f.mu.Lock()
	for _, j := range m.f.sent {
		if j.Kind == proto.JobBackup && slices.Contains(j.Backup.Tags, "service:"+m.db.String()) && j.Backup.Keep == nil {
			goto kept
		}
	}
	m.f.mu.Unlock()
	t.Fatal("no backup of the database without retention")
kept:
	for _, j := range m.f.sent {
		if j.Kind == proto.JobBackup && j.Backup.Keep == nil && !slices.Contains(j.Backup.Tags, "service:"+m.db.String()) &&
			!slices.Contains(j.Backup.Tags, "service:"+m.notes.String()) {
			t.Errorf("a backup other than the move's ran without retention: %v", j.Backup.Tags)
		}
	}
	m.f.mu.Unlock()
	// Step 2: the images it runs, from A to B.
	m.mu.Lock()
	images := slices.Clone(m.images)
	m.mu.Unlock()
	slices.Sort(images)
	if want := []string{"ghcr.io/org/notes:v1 A->B", "postgres:18 A->B"}; !slices.Equal(images, want) {
		t.Fatalf("images = %v, want %v", images, want)
	}
	// Steps 3, 4 and 6: restored on B only, into copies B is told to run;
	// the last time the files go over the first copy.
	if n := strings.Count(kinds(m.on("B")), string(proto.JobBackupRestore)); n != 4 {
		t.Fatalf("restores on B = %d (%v)", n, m.on("B"))
	}
	m.mu.Lock()
	overs := m.overs
	m.mu.Unlock()
	if overs != 1 {
		t.Fatalf("restores over the copy = %d, want 1 (the files)", overs)
	}
	// Step 5: the quiet time, armed on A once, then renewed.
	if ops := m.quietOps(); len(ops) < 2 || ops[0] != proto.MoveQuietArm || ops[1] != proto.MoveQuietRenew {
		t.Fatalf("quiet-time steps = %v", ops)
	}
	m.mu.Lock()
	arm := m.quiet[0]
	m.mu.Unlock()
	if !slices.Equal(arm.Stop, []string{m.notes.String()}) || len(arm.Postgres) != 1 || arm.Postgres[0].Database.ServiceID != m.db.String() ||
		len(arm.Services) != 3 || arm.ForMs != proto.MoveLeaseMax.Milliseconds() || arm.To != "apps-02" || arm.From != "main-01" {
		t.Fatalf("arm = %+v", arm)
	}
	if strings.Contains(kinds(m.on("A")), string(proto.JobBackupRestore)) {
		t.Fatalf("a restore ran on A: %v", m.on("A"))
	}
	if n := m.copies(t); n != 2 {
		t.Fatalf("copies = %d", n)
	}
	var server, state string
	var test bool
	if err := m.pool.QueryRow(ctx, `select detail->>'server', state, test from restores where id = $1`, *got.restore).Scan(&server, &state, &test); err != nil {
		t.Fatal(err)
	}
	if server != m.to.String() || state != backups.RestoreReady || !test {
		t.Fatalf("restore server %s state %s test %v", server, state, test)
	}
	m.mu.Lock()
	pushed := slices.Contains(m.pushed, m.to)
	m.mu.Unlock()
	if !pushed {
		t.Fatal("B was not told to run the copies")
	}
	// Copies a move holds are not removed after 24 hours.
	m.tick(t, at(3, 0).Add(25*time.Hour)) // the lease's renewer still runs: no WaitRestores
	if n := m.copies(t); n != 2 {
		t.Fatalf("copies after 25 hours = %d", n)
	}

	// Putting back removes B's copies and their volumes on B.
	m.d.PutBackMove(ctx, id, "Stopped for the test.")
	if ops := m.quietOps(); ops[len(ops)-1] != proto.MoveQuietUndo {
		t.Fatalf("putting back did not end the quiet time on A: %v", ops)
	}
	got = m.row(t, id)
	if got.state != "failed" || got.err != "Stopped for the test." {
		t.Fatalf("after putting back = %+v", got)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies after putting back = %d", n)
	}
	if !strings.Contains(kinds(m.on("B")), string(proto.JobVolumeRemove)) || strings.Contains(kinds(m.on("A")), string(proto.JobVolumeRemove)) {
		t.Fatalf("volumes removed on B %v, on A %v", m.on("B"), m.on("A"))
	}
	// The environment is no longer locked.
	again, err := m.d.StartMove(ctx, backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to, StorageID: m.st})
	if err != nil {
		t.Fatalf("a new move after the put back: %v", err)
	}
	if got := m.wait(t, again); got.step != backups.MoveStepRestored {
		t.Fatalf("the second move = %+v", got)
	}
	m.d.PutBackMove(ctx, again, "Done.")
	m.d.WaitRestores()
}

func kinds(k []proto.JobKind) string {
	var b strings.Builder
	for _, x := range k {
		b.WriteString(string(x) + " ")
	}
	return b.String()
}

func TestMoveOnlyOneAtATime(t *testing.T) {
	m := newMoveWorld(t)
	m.f.gate = make(chan struct{}) // backups wait, so the first move stays open
	id := m.start(t)
	if _, err := m.d.StartMove(context.Background(), backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to, StorageID: m.st}); err != backups.ErrMoveOpen {
		t.Fatalf("a second move = %v", err)
	}
	close(m.f.gate)
	m.wait(t, id)
	m.d.PutBackMove(context.Background(), id, "Done.")
	m.d.WaitRestores()
}

func TestMoveFailedBackupPutsBack(t *testing.T) {
	m := newMoveWorld(t)
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && slices.Contains(j.Backup.Tags, "service:"+m.db.String()) {
			return proto.JobResult{ID: j.ID, Message: "pg_dump: connection refused"}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	got := m.wait(t, id)
	if got.state != "failed" || !strings.HasPrefix(got.err, "The backup of notes-db's database failed: ") || !strings.Contains(got.err, "connection refused") {
		t.Fatalf("move = %+v", got)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.images) != 0 {
		t.Fatalf("images copied after a failed backup: %v", m.images)
	}
}

func TestMoveImageCopyFailurePutsBack(t *testing.T) {
	m := newMoveWorld(t)
	m.d.CopyImage = func(context.Context, string, uuid.UUID, uuid.UUID) error {
		return context.DeadlineExceeded
	}
	id := m.start(t)
	got := m.wait(t, id)
	if got.state != "failed" || !strings.HasPrefix(got.err, "Could not copy notes's image to apps-02: ") {
		t.Fatalf("move = %+v", got)
	}
	if n := m.copies(t); n != 0 || strings.Contains(kinds(m.on("B")), string(proto.JobBackupRestore)) {
		t.Fatalf("copies = %d, jobs on B %v", n, m.on("B"))
	}
}

func TestMoveCheckThatDiffersPutsBack(t *testing.T) {
	m := newMoveWorld(t)
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackup && j.Backup.Database != nil {
			snap := strings.ReplaceAll(j.ID, "-", "")
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{backups.PartDatabase: snap},
				Bytes: 100, Saved: &proto.BackupSaved{Tables: 4}}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	got := m.wait(t, id)
	if got.state != "failed" || got.err != "The copy of notes-db's database on apps-02 differs from its backup: restored, but 1 tables; its backup had 4." {
		t.Fatalf("move = %+v", got)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
	if !strings.Contains(kinds(m.on("B")), string(proto.JobVolumeRemove)) {
		t.Fatalf("the copies' volumes stayed on B: %v", m.on("B"))
	}
}

func TestMoveCutShortByARestartPutsBack(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	// A move the control server was running when it stopped: no copy in
	// this process holds it.
	id := uuid.Must(uuid.NewV7())
	if _, err := m.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state, step)
		values ($1, $2, $3, $4, $5, 'running', 'restore')`, id, m.ws, m.env, m.server, m.to); err != nil {
		t.Fatal(err)
	}
	m.tick(t, m.getNow())
	m.d.WaitRestores()
	got := m.row(t, id)
	if got.state != "failed" || !strings.Contains(got.err, "restarted part way") {
		t.Fatalf("move = %+v", got)
	}
}

// A renewal that says A is no longer quiet (the lease ran out, a pause
// lapsed, or the lease ended) is never taken for a lease still held: the
// move is put back.
func TestMoveLeaseThatEndedPutsBack(t *testing.T) {
	m := newMoveWorld(t)
	var mu sync.Mutex
	ended := false
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		mu.Lock()
		defer mu.Unlock()
		if j.Kind == proto.JobMoveQuiet && j.MoveQuiet.Op == proto.MoveQuietRenew && ended {
			return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{NotQuiet: "The quiet time ran past its limit."}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	if got := m.wait(t, id); got.step != backups.MoveStepRestored {
		t.Fatalf("move = %+v", got)
	}
	mu.Lock()
	ended = true
	mu.Unlock()
	var got moveRow
	for range 300 {
		if got = m.row(t, id); got.state != "running" {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	m.d.WaitRestores()
	if got.state != "failed" || got.err != "The quiet time on main-01 ended: The quiet time ran past its limit." {
		t.Fatalf("move = %+v", got)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
}

// Arm finds a table a part's own user owns, after the writes were taken
// away: the helper gave everything back, and the move says what to do.
func TestMoveArmWithAnOwnedTablePutsBack(t *testing.T) {
	m := newMoveWorld(t)
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobMoveQuiet && j.MoveQuiet.Op == proto.MoveQuietArm {
			return proto.JobResult{ID: j.ID, Message: "A part's own user owns something.", MoveQuiet: &proto.MoveQuietResult{
				Owned: []proto.MoveOwned{{User: "notes_web", Database: "notes", Object: "table public.mine"}}}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	got := m.wait(t, id)
	if got.state != "failed" || got.err != "notes_web owns table public.mine. Give them to the data role first." {
		t.Fatalf("move = %+v", got)
	}
	if ops := m.quietOps(); !slices.Equal(ops, []string{proto.MoveQuietArm, proto.MoveQuietUndo}) {
		t.Fatalf("quiet-time steps = %v", ops)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
}

// The last copy is checked as the first was: a count that differs from the
// last backup puts back, and A's quiet time is undone.
func TestMoveLastCopyThatDiffersPutsBack(t *testing.T) {
	m := newMoveWorld(t)
	var mu sync.Mutex
	quiet := false
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		mu.Lock()
		defer mu.Unlock()
		if j.Kind == proto.JobMoveQuiet && j.MoveQuiet.Op == proto.MoveQuietArm {
			quiet = true
		}
		if quiet && j.Kind == proto.JobBackup && j.Backup.Database != nil {
			snap := strings.ReplaceAll(j.ID, "-", "")
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{SnapshotIDs: map[string]string{backups.PartDatabase: snap},
				Bytes: 100, Saved: &proto.BackupSaved{Tables: 9}}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	got := m.wait(t, id)
	if got.state != "failed" || got.err != "The last copy of notes-db's database on apps-02 differs from its backup: restored, but 1 tables; its backup had 9." {
		t.Fatalf("move = %+v", got)
	}
	if ops := m.quietOps(); ops[len(ops)-1] != proto.MoveQuietUndo {
		t.Fatalf("quiet-time steps = %v", ops)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
}

// A backup of the same part already queued (a schedule's, which runs
// retention and may have begun before now) is never taken for the move's:
// the move waits for it, then backs up on its own.
func TestMoveNeverTakesAnotherBackupForItsOwn(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	if _, err := backups.QueueRun(ctx, m.pool, &backups.Run{WorkspaceID: m.ws, ServiceID: m.db, StorageID: m.st, ServerID: m.server,
		Part: backups.PartDatabase, Trigger: "schedule", QueuedAt: m.getNow()}); err != nil {
		t.Fatal(err)
	}
	id := m.start(t)
	if got := m.wait(t, id); got.step != backups.MoveStepRestored {
		t.Fatalf("move = %+v", got)
	}
	var runs, own int
	if err := m.pool.QueryRow(ctx, `select count(*) filter (where trigger = 'move'), count(*) filter (where trigger = 'schedule' and queued_at = $2)
		from backup_runs where service_id = $1`, m.db, m.getNow()).Scan(&own, &runs); err != nil {
		t.Fatal(err)
	}
	if own != 2 || runs != 1 {
		t.Fatalf("move runs %d, the schedule's %d", own, runs)
	}
	var trig string
	if err := m.pool.QueryRow(ctx, `select r.trigger from moves mv, backup_runs r
		where mv.id = $1 and r.id = (mv.detail->'runs'->>($2::text || '/database'))::uuid`, id, m.db).Scan(&trig); err != nil || trig != "move" {
		t.Fatalf("step 1's backup has trigger %q (%v)", trig, err)
	}
	m.d.PutBackMove(ctx, id, "Done.")
	m.d.WaitRestores()
}

// Step 6 makes each part user on B's copy and proves it there, with the
// password Stackstead keeps; nothing goes to A and A's rows stay as they
// are. A user that can't sign in on B puts back.
func TestMovePartUsersOnTheCopy(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	uid := uuid.Must(uuid.NewV7())
	pw := strings.Repeat("Ab3d", 8)
	sealed, err := m.d.Box.Seal([]byte(pw), "database_users:"+uid.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.pool.Exec(ctx, `insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed, made_at)
		values ($1, $2, $3, $4, 'notes_web', $5, now())`, uid, m.ws, m.db, m.notes, sealed); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var jobs []proto.DBUserJob
	var servers []string
	failProof := false
	m.answer(func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobDBUser {
			return proto.JobResult{}, false
		}
		mu.Lock()
		defer mu.Unlock()
		jobs = append(jobs, *j.DBUser)
		servers = append(servers, name(server, m.server, m.to))
		if failProof && j.DBUser.Op == proto.DBUserProveCopy {
			return proto.JobResult{ID: j.ID, Message: "x", DBUser: &proto.DBUserResult{Error: "The database did not accept the user's password " + pw + "."}}, true
		}
		return proto.JobResult{ID: j.ID, OK: true, DBUser: &proto.DBUserResult{}}, true
	})
	id := m.start(t)
	if got := m.wait(t, id); got.step != backups.MoveStepRestored {
		t.Fatalf("move = %+v", got)
	}
	var copyID string
	if err := m.pool.QueryRow(ctx, `select id from services where restore_of = $1`, m.db).Scan(&copyID); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	if len(jobs) != 2 || jobs[0].Op != proto.DBUserEnsure || jobs[1].Op != proto.DBUserProveCopy || !slices.Equal(servers, []string{"B", "B"}) {
		t.Fatalf("user jobs = %+v on %v", jobs, servers)
	}
	for _, j := range jobs {
		if j.Database.ServiceID != copyID || j.Database.User != "notes" || j.Database.Name != "notes" || j.User != "notes_web" || j.Password != pw || j.Host != "notes-db" {
			t.Fatalf("user job = %+v", j)
		}
	}
	failProof = true
	mu.Unlock()
	var proofAt *time.Time
	if err := m.pool.QueryRow(ctx, `select proof_at from database_users where id = $1`, uid).Scan(&proofAt); err != nil || proofAt != nil {
		t.Fatalf("A's user row was touched: %v %v", proofAt, err)
	}
	m.d.PutBackMove(ctx, id, "Done.")
	m.d.WaitRestores()

	again := m.start(t)
	got := m.wait(t, again)
	if got.state != "failed" || got.err != "notes_web could not sign in to notes-db on apps-02: The database did not accept the user's password …." {
		t.Fatalf("move = %+v", got)
	}
}

// Stop is the way out of a move at any step before its switch: owners
// only, and it is put back as a failure is.
func TestMoveStopPutsBack(t *testing.T) {
	m := newMoveWorld(t)
	id := m.start(t)
	if got := m.wait(t, id); got.step != backups.MoveStepRestored {
		t.Fatalf("move = %+v", got)
	}
	if _, err := m.exec(t, developer, "move.stop", map[string]any{"moveId": id}); err == nil {
		t.Fatal("a developer stopped a move")
	}
	if _, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id}); err != nil {
		t.Fatal(err)
	}
	m.d.WaitRestores()
	got := m.row(t, id)
	if got.state != "failed" || !strings.HasPrefix(got.err, "Stopped by ") {
		t.Fatalf("move = %+v", got)
	}
	if ops := m.quietOps(); ops[len(ops)-1] != proto.MoveQuietUndo {
		t.Fatalf("the quiet time on A was not ended: %v", ops)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
	if _, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id}); err == nil {
		t.Fatal("an ended move was stopped again")
	}
}
