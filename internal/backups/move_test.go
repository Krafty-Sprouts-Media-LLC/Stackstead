// #546, the copy: a move backs up every part with data on A, copies the
// images to B, restores each part into a hidden copy on B and checks it
// against its backup; any failure, or a control server that restarted part
// way, puts back: B's copies and their volumes go, A is never changed.
package backups_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/movecheck"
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
	// storageWrong, when set, is why the storage fails its check again.
	storageWrong string
	storageAsked []uuid.UUID
	// release lets moves past the hold before their switch.
	release   chan struct{}
	released  sync.Once
	pushesToB []pushToB // what B ran at each push to it
}

// pushToB is the world as B was told it, at one push.
type pushToB struct {
	onB      bool     // the environment is B's
	running  []string // kinds of the copies B runs
	switched bool     // the move's switch is written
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
	// Only copies with something to run are running, and the parts of an
	// environment on the server.
	r.d.Actual = func(server uuid.UUID) (proto.Actual, bool) {
		var a proto.Actual
		rows, _ := r.pool.Query(context.Background(), `select s.id from services s join environments e on e.id = s.environment_id
			where s.running_spec is not null and (s.restore_of is not null or e.server_id = $1)`, server)
		for rows.Next() {
			var id uuid.UUID
			_ = rows.Scan(&id)
			a.Services = append(a.Services, proto.ActualService{ID: id.String(), Containers: []proto.ContainerState{{ServiceID: id.String(), State: "running"}}})
		}
		rows.Close()
		return a, true
	}
	// Any server may take the app unless a test says otherwise (#1462).
	r.d.MayDeployServer = func(context.Context, db.Querier, uuid.UUID) error { return nil }
	r.d.MoveStorageOK = func(_ context.Context, ws, from, storage uuid.UUID) error {
		m.mu.Lock()
		defer m.mu.Unlock()
		m.storageAsked = append(m.storageAsked, storage)
		if ws != r.ws || from != r.server {
			return errors.New("asked about the wrong workspace or server")
		}
		if m.storageWrong != "" {
			return errors.New(m.storageWrong)
		}
		return nil
	}
	m.release = make(chan struct{})
	backups.SetBeforeSwitch(func(ctx context.Context, id uuid.UUID) {
		for {
			select {
			case <-m.release:
				return
			case <-ctx.Done():
				return
			case <-time.After(5 * time.Millisecond):
			}
			var state string
			if m.pool.QueryRow(ctx, `select state from moves where id = $1`, id).Scan(&state) != nil || state != "running" {
				return
			}
		}
	})
	backups.SetMoveRetry(0)
	t.Cleanup(func() { m.letSwitch(); backups.SetBeforeSwitch(nil); backups.SetMoveRetry(time.Minute) })
	r.d.Push = func(ctx context.Context, server uuid.UUID) error {
		r.mu.Lock()
		r.pushed = append(r.pushed, server)
		r.mu.Unlock()
		if server != m.to {
			return nil
		}
		var p pushToB
		_ = r.pool.QueryRow(ctx, `select server_id = $2 from environments where id = $1`, r.env, m.to).Scan(&p.onB)
		_ = r.pool.QueryRow(ctx, `select exists (select 1 from moves where environment_id = $1 and state in ('switched', 'done'))`, r.env).Scan(&p.switched)
		rows, _ := r.pool.Query(ctx, `select kind from services where restore_of is not null and running_spec is not null order by kind`)
		for rows.Next() {
			var k string
			_ = rows.Scan(&k)
			p.running = append(p.running, k)
		}
		rows.Close()
		m.mu.Lock()
		m.pushesToB = append(m.pushesToB, p)
		m.mu.Unlock()
		return nil
	}
	m.answer(nil)
	r.setNow(at(3, 0))
	return m
}

// letSwitch lets moves go on past the hold before their switch.
func (m *moveWorld) letSwitch() { m.released.Do(func() { close(m.release) }) }

// stop stops a move as an owner, and waits for its put back.
func (m *moveWorld) stop(t *testing.T, id uuid.UUID) {
	t.Helper()
	if _, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id}); err != nil {
		t.Fatal(err)
	}
	m.d.WaitRestores()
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
			switch j.MoveQuiet.Op {
			case proto.MoveQuietUndo:
				res.MoveQuiet = &proto.MoveQuietResult{Undone: true}
			case proto.MoveQuietDisarm, proto.MoveQuietStill:
				res.MoveQuiet.Disarmed = true
			case proto.MoveQuietCommit:
				res.MoveQuiet.Disarmed, res.MoveQuiet.Committed = true, true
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
// endsUndone says the quiet time ended: its last operation other than a
// renew is an undo. A renew the lease's renewer sent just before it was
// stopped can arrive after the undo under load; A refuses it, since the lease
// is over (#1715).
func endsUndone(ops []string) bool {
	for i := len(ops) - 1; i >= 0; i-- {
		if ops[i] != proto.MoveQuietRenew {
			return ops[i] == proto.MoveQuietUndo
		}
	}
	return false
}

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
	if ops := m.quietOps(); !endsUndone(ops) {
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
	if ops := m.quietOps(); !endsUndone(ops) {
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
	if ops := m.quietOps(); !endsUndone(ops) {
		t.Fatalf("the quiet time on A was not ended: %v", ops)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
	if _, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id}); err == nil {
		t.Fatal("an ended move was stopped again")
	}
}

// Must 2 (#1416): a move starts only with the storage the check gave, and
// that storage is checked again as it starts.
// #1462: a move is not a way onto the control server's own machine. The
// engine's refusal for the target comes first, and nothing is written.
func TestMoveIsRefusedOntoAMachineThatTakesNoApps(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	var asked uuid.UUID
	m.d.MayDeployServer = func(_ context.Context, _ db.Querier, server uuid.UUID) error {
		asked = server
		return actions.Invalid("control-01 is the machine the control server itself runs on.")
	}
	_, err := m.d.StartMove(ctx, backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to, StorageID: m.st})
	if err == nil || !strings.Contains(err.Error(), "the machine the control server itself runs on") || asked != m.to {
		t.Fatalf("a move onto the control machine = %v (asked about %s)", err, asked)
	}
	var n int
	_ = m.pool.QueryRow(ctx, `select count(*) from moves`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d moves were written", n)
	}
}

func TestMoveStartsOnlyWithTheStorageCheckedAgain(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	m.storageWrong = "the backup storage it was to use is on apps-01. Use storage that is not on this server"
	_, err := m.d.StartMove(ctx, backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to, StorageID: m.st})
	if err == nil || !strings.Contains(err.Error(), "The move did not start: The backup storage it was to use is on apps-01") {
		t.Fatalf("a storage that fails its check again = %v", err)
	}
	if _, err := m.d.StartMove(ctx, backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to}); err == nil || !strings.Contains(err.Error(), "no backup storage") {
		t.Fatalf("no storage = %v", err)
	}
	var n int
	_ = m.pool.QueryRow(ctx, `select count(*) from moves`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d moves were written", n)
	}

	// The button: the check runs again; a refusal starts nothing, and a
	// move that starts travels through the storage the check gave.
	m.storageWrong = ""
	var checks int
	report := movecheck.Report{Refusals: []string{"Shop is being restored. Wait for it to end."}}
	m.d.CheckMove = func(_ context.Context, ws, env, to uuid.UUID) (movecheck.Report, error) {
		checks++
		if ws != m.ws || env != m.env || to != m.to {
			t.Errorf("checked %s %s %s", ws, env, to)
		}
		return report, nil
	}
	in := map[string]any{"environmentId": m.env, "to": m.to}
	if _, err := m.exec(t, developer, "move.start", in); err == nil {
		t.Fatal("a developer started a move")
	}
	if _, err := m.exec(t, owner, "move.start", in); err == nil || !strings.Contains(err.Error(), "being restored") {
		t.Fatalf("a move the check refuses = %v", err)
	}
	report = movecheck.Report{Storage: m.st, ToName: "apps-02", Quiet: 120}
	out, err := m.exec(t, owner, "move.start", in)
	if err != nil {
		t.Fatal(err)
	}
	if checks != 2 {
		t.Fatalf("the check ran %d times, want each press", checks)
	}
	id := out["id"].(uuid.UUID)
	var storage string
	var quiet int64
	if err := m.pool.QueryRow(ctx, `select detail->>'storage', (detail->>'quietMs')::bigint from moves where id = $1`, id).Scan(&storage, &quiet); err != nil {
		t.Fatal(err)
	}
	if storage != m.st.String() || quiet != 120000 {
		t.Fatalf("the move travels through %s with quiet %d ms", storage, quiet)
	}
	m.mu.Lock()
	asked := slices.Clone(m.storageAsked)
	m.mu.Unlock()
	if len(asked) != 2 || asked[1] != m.st {
		t.Fatalf("storage checked again = %v", asked)
	}
	if r := m.wait(t, id); r.state != "running" || r.step != backups.MoveStepRestored {
		t.Fatalf("the started move = %+v", r)
	}
	m.stop(t, id)
}

// waitEnd ticks until the move is done, failed or put back, or has
// switched and holds still with error set (needs attention).
func (m *moveWorld) waitEnd(t *testing.T, id uuid.UUID, attention bool) moveRow {
	t.Helper()
	for range 1000 {
		m.tick(t, m.getNow())
		r := m.row(t, id)
		if attention && r.state == "switched" && r.err != "" {
			return r // its lease is still renewed: nothing to wait for
		}
		if r.state == "done" || r.state == "failed" || r.state == "put_back" {
			m.d.WaitRestores()
			return m.row(t, id)
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("the move did not end: %+v", m.row(t, id))
	return moveRow{}
}

func (m *moveWorld) serverOf(t *testing.T) uuid.UUID {
	t.Helper()
	var s uuid.UUID
	if err := m.pool.QueryRow(context.Background(), `select server_id from environments where id = $1`, m.env).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

// The switch: A is disarmed and asked once more, B's copies become the
// parts in one transaction, A is told, and the move is done once the parts
// run on B. Must 1 (#1416): until the switch is written, B runs nothing of
// the app, only the database copies.
func TestMoveSwitchesToTheNewServer(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	id := m.start(t)
	if r := m.wait(t, id); r.step != backups.MoveStepRestored {
		t.Fatalf("move = %+v", r)
	}
	var restore uuid.UUID
	var vols map[string]string
	{
		r := m.row(t, id)
		restore = *r.restore
		if err := m.pool.QueryRow(ctx, `select coalesce(jsonb_object_agg(k, v), '{}') from restores r,
			jsonb_array_elements(r.detail->'members') mb, jsonb_each_text(mb->'volumes') as x(k, v) where r.id = $1`, restore).Scan(&vols); err != nil {
			t.Fatal(err)
		}
	}
	if len(vols) != 2 {
		t.Fatalf("the copy's volumes = %v", vols)
	}
	m.letSwitch()
	got := m.waitEnd(t, id, false)
	if got.state != "done" || got.step != backups.MoveStepDone || got.err != "" {
		t.Fatalf("move = %+v", got)
	}
	if s := m.serverOf(t); s != m.to {
		t.Fatal("the environment is not on B")
	}
	// Each part runs B's volumes, as its settings name them.
	for _, svc := range []uuid.UUID{m.notes, m.db} {
		ds, err := deploys.RunningOf(ctx, m.pool, m.d.Box, svc)
		if err != nil || ds == nil {
			t.Fatalf("running %s = %v %v", svc, ds, err)
		}
		for _, v := range ds.Volumes {
			if !slices.Contains(slices.Collect(maps.Values(vols)), v.Volume) {
				t.Fatalf("%s runs %s, not B's copy %v", ds.Name, v.Volume, vols)
			}
		}
	}
	var setting string
	_ = m.pool.QueryRow(ctx, `select settings->'volumes'->0->>'name' from services where id = $1`, m.notes).Scan(&setting)
	if !slices.Contains(slices.Collect(maps.Values(vols)), deploys.VolumeName(m.env, setting)) {
		t.Fatalf("notes' settings name %s", setting)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
	var state string
	_ = m.pool.QueryRow(ctx, `select state from restores where id = $1`, restore).Scan(&state)
	if state != backups.RestoreApplied {
		t.Fatalf("the move's restore = %s", state)
	}
	ops := m.quietOps()
	want := []string{proto.MoveQuietArm, proto.MoveQuietRenew, proto.MoveQuietDisarm, proto.MoveQuietStill, proto.MoveQuietCommit}
	var seen []string
	for _, o := range ops {
		if len(seen) == 0 || seen[len(seen)-1] != o {
			seen = append(seen, o)
		}
	}
	for _, w := range want {
		if !slices.Contains(seen, w) {
			t.Fatalf("quiet ops = %v, want each of %v", ops, want)
		}
	}
	if slices.Contains(ops, proto.MoveQuietUndo) {
		t.Fatalf("quiet ops = %v", ops)
	}
	if slices.Index(ops, proto.MoveQuietStill) > slices.Index(ops, proto.MoveQuietCommit) || slices.Index(ops, proto.MoveQuietDisarm) > slices.Index(ops, proto.MoveQuietStill) {
		t.Fatalf("quiet ops out of order = %v", ops)
	}
	// Must 1: before the switch, B was never told to run a part of the app.
	m.mu.Lock()
	pushes := slices.Clone(m.pushesToB)
	m.mu.Unlock()
	after := false
	for _, p := range pushes {
		if p.switched {
			after = after || p.onB
			continue
		}
		if p.onB {
			t.Fatal("the environment was B's before the switch")
		}
		for _, k := range p.running {
			if k != "database" {
				t.Fatalf("B ran a copy of a %s part before the switch", k)
			}
		}
	}
	if !after {
		t.Fatal("B was never told to run the parts after the switch")
	}
	var committed bool
	var switchedAt, until time.Time
	if err := m.pool.QueryRow(ctx, `select (detail->>'committed')::boolean, (detail->>'switchedAt')::timestamptz, (detail->>'forwardUntil')::timestamptz
		from moves where id = $1`, id).Scan(&committed, &switchedAt, &until); err != nil {
		t.Fatal(err)
	}
	if !committed || until.Sub(switchedAt) != backups.MoveForwardFor {
		t.Fatalf("committed %v, forwards %v", committed, until.Sub(switchedAt))
	}
	var n int
	_ = m.pool.QueryRow(ctx, `select count(*) from activity where action = 'move.done' and summary like 'Moved % to apps-02. The old copy on % is kept until you remove it%'`).Scan(&n)
	if n != 1 {
		t.Fatalf("activity = %d", n)
	}
	// The lock is let go: a deploy or backup of the environment may run.
	var open int
	_ = m.pool.QueryRow(ctx, `select count(*) from moves where environment_id = $1 and state in ('running', 'switched', 'choose')`, m.env).Scan(&open)
	if open != 0 {
		t.Fatal("the environment is still locked")
	}
	// Stop after the switch puts nothing back.
	if _, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id}); err == nil {
		t.Fatal("a move was stopped after its switch")
	}
	// The forward ends at its time: A gets its state again, once.
	m.mu.Lock()
	m.pushed = nil
	m.mu.Unlock()
	m.setNow(until.Add(time.Minute))
	m.tick(t, m.getNow())
	m.tick(t, m.getNow())
	var ended bool
	_ = m.pool.QueryRow(ctx, `select coalesce((detail->>'forwardEnded')::boolean, false) from moves where id = $1`, id).Scan(&ended)
	m.mu.Lock()
	toA := 0
	for _, s := range m.pushed {
		if s == m.server {
			toA++
		}
	}
	m.mu.Unlock()
	if !ended || toA != 1 {
		t.Fatalf("forward ended %v, pushes to A %d", ended, toA)
	}
	// Its old copy is mentioned once, 30 days after (#1434 item 1).
	reminders := func() (n int) {
		_ = m.pool.QueryRow(ctx, `select count(*) from activity where action = 'move.old_copy'`).Scan(&n)
		return n
	}
	m.setNow(switchedAt.Add(backups.OldCopyAfter - time.Hour))
	m.tick(t, m.getNow())
	if n := reminders(); n != 0 {
		t.Fatalf("reminded %d times before its 30 days", n)
	}
	m.setNow(switchedAt.Add(backups.OldCopyAfter + time.Hour))
	m.tick(t, m.getNow())
	m.tick(t, m.getNow())
	if n := reminders(); n != 1 {
		t.Fatalf("reminded %d times, want once", n)
	}
}

// A quiet time that ended before the disarm, or a Redis part that
// restarted or was not paused again in time, never switches: writes may
// have reached A, so the move puts back.
func TestMoveSwitchPutsBackWhenANoLongerQuiet(t *testing.T) {
	redis := uuid.NewString()
	for _, c := range []struct {
		name          string
		disarm, still *proto.MoveQuietResult
		words         string
	}{
		{"lease ran out", &proto.MoveQuietResult{NotQuiet: "the lease ran out at 03:20"}, nil, "ended before the switch, so writes may have reached it: the lease ran out at 03:20"},
		{"not disarmed", &proto.MoveQuietResult{Quiet: true}, nil, "was not disarmed"},
		{"redis restarted", nil, &proto.MoveQuietResult{Quiet: true, Disarmed: true, Redis: []proto.MoveQuietRedis{{ServiceID: redis, RunID: "r2", ArmRunID: "r1"}}}, "restarted during the quiet time"},
		{"redis pause late", nil, &proto.MoveQuietResult{Quiet: true, Disarmed: true, Redis: []proto.MoveQuietRedis{{ServiceID: redis, RunID: "r1", ArmRunID: "r1", AgeMs: 26000}}}, "not paused again in time"},
		{"redis gone", nil, &proto.MoveQuietResult{Quiet: true, Disarmed: true}, "no longer paused"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := newMoveWorld(t)
			m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
				if j.MoveQuiet == nil {
					return proto.JobResult{}, false
				}
				switch j.MoveQuiet.Op {
				case proto.MoveQuietDisarm:
					if c.disarm != nil {
						return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: c.disarm}, true
					}
					return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{Quiet: true, Disarmed: true,
						Redis: []proto.MoveQuietRedis{{ServiceID: redis, RunID: "r1", ArmRunID: "r1", AgeMs: 100}}}}, true
				case proto.MoveQuietStill:
					return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: c.still}, true
				}
				return proto.JobResult{}, false
			})
			id := m.start(t)
			m.letSwitch()
			got := m.waitEnd(t, id, false)
			if got.state != "failed" || !strings.Contains(got.err, c.words) {
				t.Fatalf("move = %+v", got)
			}
			if s := m.serverOf(t); s != m.server {
				t.Fatal("the environment left A")
			}
			if ops := m.quietOps(); slices.Contains(ops, proto.MoveQuietCommit) || !endsUndone(ops) {
				t.Fatalf("quiet ops = %v", ops)
			}
			if n := m.copies(t); n != 0 {
				t.Fatalf("copies = %d", n)
			}
		})
	}
}

// #1433 review, blocker 2: a move that fails after A disarmed its quiet
// time (which never ends by itself) while A is away keeps asking A to give
// the writes back, round after round and when A's helper connects, until A
// says it did; the move never says A ends it by itself.
func TestMoveUndoAfterTheDisarmIsAskedUntilAAnswers(t *testing.T) {
	for _, viaHello := range []bool{false, true} {
		t.Run(map[bool]string{false: "next round", true: "helper connects"}[viaHello], func(t *testing.T) {
			m := newMoveWorld(t)
			ctx := context.Background()
			var mu sync.Mutex
			away := true
			m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
				if j.MoveQuiet == nil {
					return proto.JobResult{}, false
				}
				switch j.MoveQuiet.Op {
				case proto.MoveQuietStill:
					return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{Disarmed: true, NotQuiet: "a part restarted"}}, true
				case proto.MoveQuietUndo:
					mu.Lock()
					defer mu.Unlock()
					if away {
						return proto.JobResult{ID: j.ID, OK: false, Message: "The server is not connected."}, true
					}
				}
				return proto.JobResult{}, false
			})
			id := m.start(t)
			m.letSwitch()
			got := m.waitEnd(t, id, false)
			if got.state != "failed" || !strings.Contains(got.err, "main-01 did not answer; Stackstead keeps asking it to end the quiet time until it does.") ||
				strings.Contains(got.err, "by itself") {
				t.Fatalf("move = %+v", got)
			}
			undos := func() int {
				n := 0
				for _, op := range m.quietOps() {
					if op == proto.MoveQuietUndo {
						n++
					}
				}
				return n
			}
			undone := func() bool {
				var u bool
				_ = m.pool.QueryRow(ctx, `select coalesce((detail->>'undone')::boolean, false) from moves where id = $1`, id).Scan(&u)
				return u
			}
			tried := undos()
			if tried != 3 || undone() {
				t.Fatalf("undo asked %d times, undone %v", tried, undone())
			}
			// Still away: asked again on the next rounds, never given up.
			for range 2 {
				m.tick(t, m.getNow())
				m.d.WaitRestores()
			}
			if n := undos(); n <= tried || undone() {
				t.Fatalf("undo asked %d times after the rounds, undone %v", n, undone())
			}
			mu.Lock()
			away = false
			mu.Unlock()
			if viaHello {
				m.d.HelperBack(m.server)
			} else {
				m.tick(t, m.getNow())
			}
			m.d.WaitRestores()
			if !undone() {
				t.Fatal("A answered, but the move does not say so")
			}
			var n int
			_ = m.pool.QueryRow(ctx, `select count(*) from activity where action = 'move.undone' and summary like '% is writable on main-01 again%'`).Scan(&n)
			if n != 1 {
				t.Fatalf("activity = %d", n)
			}
			// Done: never asked again.
			before := undos()
			m.tick(t, m.getNow())
			m.d.HelperBack(m.server)
			m.d.WaitRestores()
			if undos() != before {
				t.Fatal("A was asked again after it answered")
			}
		})
	}
}

// #1433 review, blocker 2: the control server restarted between ending a
// move and asking A to give the writes back. The next round asks A.
func TestMoveEndedByARestartBeforeTheUndoAsksA(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	id := uuid.Must(uuid.NewV7())
	ended := m.getNow().Add(-time.Minute)
	if _, err := m.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state, step, detail, error, created_at, updated_at, ended_at)
		values ($1, $2, $3, $4, $5, 'failed', 'switch', '{"armed": true, "disarmed": true}', 'Stopped by o@example.com.', $6, $6, $6)`,
		id, m.ws, m.env, m.server, m.to, ended); err != nil {
		t.Fatal(err)
	}
	m.tick(t, m.getNow())
	m.d.WaitRestores()
	if ops := m.quietOps(); !slices.Equal(ops, []string{proto.MoveQuietUndo}) {
		t.Fatalf("quiet ops = %v", ops)
	}
	m.mu.Lock()
	why := m.quiet[0].Why
	m.mu.Unlock()
	var undone bool
	_ = m.pool.QueryRow(ctx, `select coalesce((detail->>'undone')::boolean, false) from moves where id = $1`, id).Scan(&undone)
	if !undone || why != "Stopped by o@example.com." {
		t.Fatalf("undone %v, why %q", undone, why)
	}
}

// Stop and the switch never both win: a Stop that takes the move's row
// first leaves the environment on A.
func TestMoveStoppedJustBeforeTheSwitchNeverSwitches(t *testing.T) {
	m := newMoveWorld(t)
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet == nil || j.MoveQuiet.Op != proto.MoveQuietStill {
			return proto.JobResult{}, false
		}
		var id uuid.UUID
		_ = m.pool.QueryRow(context.Background(), `select id from moves`).Scan(&id)
		if _, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id, "name": m.app(t)}); err != nil {
			t.Error(err)
		}
		return proto.JobResult{ID: j.ID, OK: true, MoveQuiet: &proto.MoveQuietResult{Quiet: true, Disarmed: true}}, true
	})
	id := m.start(t)
	m.letSwitch()
	got := m.waitEnd(t, id, false)
	if got.state != "failed" || !strings.HasPrefix(got.err, "The quiet time on main-01 was ended by ") {
		t.Fatalf("move = %+v", got)
	}
	if s := m.serverOf(t); s != m.server {
		t.Fatal("the environment left A")
	}
	if ops := m.quietOps(); slices.Contains(ops, proto.MoveQuietCommit) || !slices.Contains(ops, proto.MoveQuietUndo) {
		t.Fatalf("quiet ops = %v", ops)
	}
}

// Must 3 (#1397): a commit A refuses for a reason that says nothing of its
// quiet time (it could not keep it on disk) is never read as a put back.
// The switch stands, the move says it needs attention and tries again, and
// ends once A takes it.
func TestMoveCommitRefusedAfterTheSwitchIsNeverAPutBack(t *testing.T) {
	m := newMoveWorld(t)
	var refuse sync.Mutex
	refusing := true
	pushFails := true
	push := m.d.Push
	m.d.Push = func(ctx context.Context, server uuid.UUID) error {
		refuse.Lock()
		fail := pushFails && server == m.server
		refuse.Unlock()
		if fail {
			var switched bool
			_ = m.pool.QueryRow(ctx, `select exists (select 1 from moves where state = 'switched')`).Scan(&switched)
			if switched {
				return errors.New("the server is not connected")
			}
		}
		return push(ctx, server)
	}
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		refuse.Lock()
		defer refuse.Unlock()
		if j.MoveQuiet != nil && j.MoveQuiet.Op == proto.MoveQuietCommit && refusing {
			return proto.JobResult{ID: j.ID, OK: false, Message: "Could not keep the lease: the disk is full.",
				MoveQuiet: &proto.MoveQuietResult{Quiet: true, Disarmed: true}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	m.letSwitch()
	got := m.waitEnd(t, id, true)
	if got.state != "switched" || !strings.Contains(got.err, "needs attention") || !strings.Contains(got.err, "the disk is full") ||
		!strings.Contains(got.err, "Could not send main-01 its new state: The server is not connected.") {
		t.Fatalf("move = %+v", got)
	}
	if s := m.serverOf(t); s != m.to {
		t.Fatal("the switch was undone")
	}
	if ops := m.quietOps(); slices.Contains(ops, proto.MoveQuietUndo) {
		t.Fatalf("A was told to undo after the switch: %v", ops)
	}
	// Tried again, round after round, until A takes it.
	refuse.Lock()
	refusing, pushFails = false, false
	refuse.Unlock()
	got = m.waitEnd(t, id, false)
	if got.state != "done" || got.err != "" {
		t.Fatalf("move = %+v", got)
	}
	if ops := m.quietOps(); slices.Contains(ops, proto.MoveQuietUndo) {
		t.Fatalf("A was told to undo after the switch: %v", ops)
	}
}

// #1433 review, blocker 1: A's helper refuses the commit because its quiet
// time for the move is over ("writes may have reached it"), after a restart
// or "move end". Nothing carries on: the switch stands, nothing is undone or
// removed, both servers stop the app, the owners are alerted, and the move
// waits for the owner to keep the copy on B (Keep A is not offered, #1470).
func TestMoveCommitRefusedAfterTheSwitchWaitsForAChoice(t *testing.T) {
	m := newMoveWorld(t)
	why := "This server holds no quiet time for this move, so writes may have reached it."
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet != nil && j.MoveQuiet.Op == proto.MoveQuietCommit {
			return proto.JobResult{ID: j.ID, OK: false, Message: why, MoveQuiet: &proto.MoveQuietResult{NotQuiet: why}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	m.letSwitch()
	got := m.waitState(t, id, "choose")
	app := m.app(t)
	if !strings.Contains(got.err, app+" may have writes on both servers since") || !strings.Contains(got.err, `on main-01, which said: "`+strings.TrimSuffix(why, ".")+`"`) ||
		!strings.Contains(got.err, "It runs on neither until an owner keeps the copy on apps-02") {
		t.Fatalf("move = %+v", got)
	}
	if s := m.serverOf(t); s != m.to {
		t.Fatal("the switch was undone")
	}
	for range 100 {
		if m.ev.count("move-choose "+app) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if n := m.ev.count("move-choose " + app); n != 1 {
		t.Fatalf("the owners were alerted %d times", n)
	}
	// Rounds go by: nothing carries the move on, puts it back or removes
	// anything, on either server.
	removes := func(s string) int {
		n := 0
		for _, k := range m.on(s) {
			if k == proto.JobVolumeRemove {
				n++
			}
		}
		return n
	}
	onA, onB := removes("A"), removes("B") // the move's own, before the switch
	for range 5 {
		m.tick(t, m.getNow())
		time.Sleep(10 * time.Millisecond)
	}
	if r := m.row(t, id); r.state != "choose" {
		t.Fatalf("move = %+v", r)
	}
	if removes("A") != onA || removes("B") != onB {
		t.Fatalf("volumes were removed while the owner chooses: A %v, B %v", m.on("A"), m.on("B"))
	}
	if ops := m.quietOps(); slices.Contains(ops, proto.MoveQuietUndo) {
		t.Fatalf("A was told to undo after the switch: %v", ops)
	}
	m.mu.Lock()
	m.pushesToB = nil
	m.mu.Unlock()
	if _, err := m.exec(t, owner, "move.keep", map[string]any{"moveId": id, "server": m.to, "name": app}); err != nil {
		t.Fatal(err)
	}
	m.d.WaitRestores()
	if r := m.row(t, id); r.state != "done" {
		t.Fatalf("move = %+v", r)
	}
	if m.ev.count("move-chosen") != 1 {
		t.Fatal("the alert was not resolved")
	}
	m.mu.Lock()
	pushes := len(m.pushesToB)
	m.mu.Unlock()
	if pushes == 0 {
		t.Fatal("B was not told to run the app again")
	}
}

// stopNow stops the open move as an owner, from inside a helper's answer.
func (m *moveWorld) stopNow(t *testing.T) {
	var id uuid.UUID
	_ = m.pool.QueryRow(context.Background(), `select id from moves where state = 'running'`).Scan(&id)
	// Its name typed: asked once A is disarmed ("End the quiet time on A").
	if _, err := m.exec(t, owner, "move.stop", map[string]any{"moveId": id, "name": m.app(t)}); err != nil {
		t.Error(err)
	}
}

// #1429 review: Stop while A is being armed. The put back waits for the
// arm's answer, then undoes it; nothing renews the lease after, and the
// move never goes on.
func TestMoveStoppedWhileAIsArmedUndoesTheArm(t *testing.T) {
	m := newMoveWorld(t)
	var once sync.Once
	var mu sync.Mutex
	var seen []string // the order the arm and the undo reached A
	// The arm is slow on its way to A: Stop comes meanwhile.
	m.d.Jobs = slowJobs{inner: m.d.Jobs, before: func(j proto.Job) {
		if j.MoveQuiet != nil && j.MoveQuiet.Op == proto.MoveQuietArm {
			once.Do(func() {
				m.stopNow(t)
				time.Sleep(100 * time.Millisecond)
			})
		}
	}}
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet != nil && (j.MoveQuiet.Op == proto.MoveQuietArm || j.MoveQuiet.Op == proto.MoveQuietUndo) {
			mu.Lock()
			seen = append(seen, j.MoveQuiet.Op)
			mu.Unlock()
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	got := m.waitEnd(t, id, false)
	if got.state != "failed" || !strings.HasPrefix(got.err, "Stopped by ") {
		t.Fatalf("move = %+v", got)
	}
	mu.Lock()
	order := slices.Clone(seen)
	mu.Unlock()
	if !slices.Equal(order, []string{proto.MoveQuietArm, proto.MoveQuietUndo}) {
		t.Fatalf("A saw %v, want the undo after the arm", order)
	}
	ops := m.quietOps()
	if len(ops) < 2 || ops[0] != proto.MoveQuietArm || !endsUndone(ops) {
		t.Fatalf("quiet ops = %v, want the arm undone last", ops)
	}
	n := len(m.quietOps())
	time.Sleep(150 * time.Millisecond) // several renewal periods
	if after := m.quietOps(); len(after) != n {
		t.Fatalf("the lease was renewed after the put back: %v", after)
	}
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
	if s := m.serverOf(t); s != m.server {
		t.Fatal("the environment left A")
	}
}

// #1429 review: Stop during the last restore. Nothing makes copies on B
// again after the put back removed them.
func TestMoveStoppedDuringTheLastRestoreLeavesNothingOnB(t *testing.T) {
	m := newMoveWorld(t)
	var once sync.Once
	// The last restore of the files over their copy is stopped while it
	// is on its way to B.
	m.d.Jobs = slowJobs{inner: m.d.Jobs, server: m.to, before: func(j proto.Job) {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Over {
			once.Do(func() {
				m.stopNow(t)
				time.Sleep(100 * time.Millisecond)
			})
		}
	}}
	id := m.start(t)
	got := m.waitEnd(t, id, false)
	if got.state != "failed" || !strings.HasPrefix(got.err, "Stopped by ") {
		t.Fatalf("move = %+v", got)
	}
	time.Sleep(100 * time.Millisecond)
	m.d.WaitRestores()
	if n := m.copies(t); n != 0 {
		t.Fatalf("copies = %d", n)
	}
	var running int
	_ = m.pool.QueryRow(context.Background(), `select count(*) from services where restore_of is not null and running_spec is not null`).Scan(&running)
	if running != 0 {
		t.Fatalf("%d copies run on B", running)
	}
	on := m.on("B")
	last := slices.Index(on, proto.JobVolumeRemove)
	for i := len(on) - 1; i >= 0; i-- {
		if on[i] == proto.JobVolumeRemove {
			last = i
			break
		}
	}
	if last < 0 {
		t.Fatalf("B's copies' volumes were not removed: %v", on)
	}
	for _, k := range on[last+1:] {
		if k == proto.JobBackupRestore {
			t.Fatalf("B restored again after the put back: %v", on)
		}
	}
	if ops := m.quietOps(); !endsUndone(ops) {
		t.Fatalf("quiet ops = %v", ops)
	}
}

// slowJobs runs before ahead of each job (to server, when set), outside
// the fake helper's lock: a job slow on its way.
type slowJobs struct {
	inner  backups.Jobs
	server uuid.UUID
	before func(proto.Job)
}

func (s slowJobs) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error) {
	if s.server == uuid.Nil || s.server == server {
		s.before(j)
	}
	return s.inner.RunJob(ctx, server, j, logs)
}

// #1546: a deploy queued after the move's check passed is found again in
// the move's own transaction: the move does not start beside it.
func TestMoveStartRefusesADeployQueuedAfterTheCheck(t *testing.T) {
	m := newMoveWorld(t)
	ctx := context.Background()
	var svc uuid.UUID
	if err := m.pool.QueryRow(ctx, `select id from services where environment_id = $1 order by created_at limit 1`, m.env).Scan(&svc); err != nil {
		t.Fatal(err)
	}
	if _, err := m.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'queued')`, uuid.Must(uuid.NewV7()), m.ws, m.env, svc); err != nil {
		t.Fatal(err)
	}
	_, err := m.d.StartMove(ctx, backups.MoveInput{WorkspaceID: m.ws, EnvID: m.env, To: m.to, StorageID: m.st})
	if err == nil || !strings.Contains(err.Error(), "is being deployed. Wait for the deploy to end.") {
		t.Fatalf("a move beside a queued deploy = %v", err)
	}
	var n int
	_ = m.pool.QueryRow(ctx, `select count(*) from moves`).Scan(&n)
	if n != 0 {
		t.Fatalf("%d moves were written", n)
	}
}

// #1467 item 4: a move waiting for a choice whose stop could not be pushed
// is pushed again, and its owners told again, each round until it is; then
// it is said once and left.
func TestMoveWaitingForAChoiceIsSaidUntilPushed(t *testing.T) {
	m := newMoveWorld(t)
	var mu sync.Mutex
	failing := true
	pushes := 0
	push := m.d.Push
	m.d.Push = func(ctx context.Context, server uuid.UUID) error {
		mu.Lock()
		defer mu.Unlock()
		var choosing bool
		_ = m.pool.QueryRow(ctx, `select exists (select 1 from moves where state = 'choose')`).Scan(&choosing)
		if choosing {
			pushes++
			if failing && server == m.server {
				return errors.New("the server is not connected")
			}
		}
		return push(ctx, server)
	}
	why := "This server holds no quiet time for this move, so writes may have reached it."
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet != nil && j.MoveQuiet.Op == proto.MoveQuietCommit {
			return proto.JobResult{ID: j.ID, OK: false, Message: why, MoveQuiet: &proto.MoveQuietResult{NotQuiet: why}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	m.letSwitch()
	m.waitState(t, id, "choose")
	said := func() bool {
		var b bool
		_ = m.pool.QueryRow(context.Background(), `select coalesce((detail->>'chooseSaid')::boolean, false) from moves where id = $1`, id).Scan(&b)
		return b
	}
	if said() {
		t.Fatal("marked said although a push failed")
	}
	m.tick(t, m.getNow())
	mu.Lock()
	failing = false
	mu.Unlock()
	m.tick(t, m.getNow())
	if !said() {
		t.Fatal("not said after the push went through")
	}
	mu.Lock()
	n := pushes
	mu.Unlock()
	m.tick(t, m.getNow())
	mu.Lock()
	defer mu.Unlock()
	if pushes != n {
		t.Fatalf("pushed again after it was said: %d then %d", n, pushes)
	}
}

// Review of #1554: a copy kept while a round's pushes run (which cleared
// the alert) is not followed by an alert left open: the round clears it
// again after its raise.
func TestMoveKeptDuringAChooseRoundLeavesNoAlert(t *testing.T) {
	m := newMoveWorld(t)
	var mu sync.Mutex
	failing, keepNow := true, false
	push := m.d.Push
	m.d.Push = func(ctx context.Context, server uuid.UUID) error {
		mu.Lock()
		f, k := failing, keepNow
		mu.Unlock()
		if k {
			// The owner keeps the copy on B while this round pushes.
			_, _ = m.pool.Exec(ctx, `update moves set state = 'done', ended_at = now() where state = 'choose'`)
		}
		var choosing bool
		_ = m.pool.QueryRow(ctx, `select exists (select 1 from moves where state = 'choose')`).Scan(&choosing)
		if f && choosing && server == m.server {
			return errors.New("the server is not connected")
		}
		return push(ctx, server)
	}
	why := "This server holds no quiet time for this move, so writes may have reached it."
	m.answer(func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.MoveQuiet != nil && j.MoveQuiet.Op == proto.MoveQuietCommit {
			return proto.JobResult{ID: j.ID, OK: false, Message: why, MoveQuiet: &proto.MoveQuietResult{NotQuiet: why}}, true
		}
		return proto.JobResult{}, false
	})
	id := m.start(t)
	m.letSwitch()
	m.waitState(t, id, "choose")
	time.Sleep(50 * time.Millisecond)
	chosen := m.ev.count("move-chosen")
	mu.Lock()
	failing, keepNow = false, true
	mu.Unlock()
	m.tick(t, m.getNow())
	if m.ev.count("move-chosen") <= chosen {
		t.Fatal("a round that raised after the copy was kept did not clear the alert again")
	}
}

// #1462 review (a): the switch's own transaction asks again whether B takes
// apps. An instance admin who takes apps off B during the quiet copy, after
// lastCopy asked, keeps the app on A: nothing switches, A is put back.
func TestMoveSwitchRefusedWhenBStoppedTakingApps(t *testing.T) {
	m := newMoveWorld(t)
	var inSwitch bool
	var started atomic.Bool // the move is under way: its start asked in a transaction too
	m.d.MayDeployServer = func(_ context.Context, q db.Querier, server uuid.UUID) error {
		if _, tx := q.(pgx.Tx); tx && started.Load() && server == m.to {
			inSwitch = true
			return actions.Invalid("apps-02 is the machine the control server itself runs on.")
		}
		return nil
	}
	id := m.start(t)
	started.Store(true)
	m.letSwitch()
	got := m.waitEnd(t, id, false)
	if !inSwitch {
		t.Fatal("the switch did not ask again")
	}
	if got.state != "failed" || !strings.Contains(got.err, "stays on") || !strings.Contains(got.err, "the machine the control server itself runs on") {
		t.Fatalf("move = %+v", got)
	}
	if s := m.serverOf(t); s != m.server {
		t.Fatal("the environment left A")
	}
	if ops := m.quietOps(); slices.Contains(ops, proto.MoveQuietCommit) || !endsUndone(ops) {
		t.Fatalf("quiet ops = %v", ops)
	}
}
