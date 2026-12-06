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
}

func newMoveWorld(t *testing.T) *moveWorld {
	t.Helper()
	backups.SetMovePoll(10 * time.Millisecond)
	t.Cleanup(func() { backups.SetMovePoll(2 * time.Second) })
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
		m.mu.Unlock()
		if more != nil {
			if res, ok := more(server, j); ok {
				return res, true
			}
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

// wait ticks the scheduler (which runs the move's backups) until the move
// reaches step copied or ends.
func (m *moveWorld) wait(t *testing.T, id uuid.UUID) moveRow {
	t.Helper()
	for range 500 {
		m.tick(t, m.getNow())
		r := m.row(t, id)
		if r.state != "running" || r.step == backups.MoveStepCopied {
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
	if got.state != "running" || got.step != backups.MoveStepCopied || got.restore == nil {
		t.Fatalf("move = %+v", got)
	}
	// Step 1: a backup of each part with data, on A, with no retention.
	for _, svc := range []uuid.UUID{m.notes, m.db} {
		var moveRuns []backups.Run
		for _, r := range m.runs(t, svc) {
			if r.Trigger == backups.TriggerMove {
				moveRuns = append(moveRuns, r)
			}
		}
		if len(moveRuns) != 1 || moveRuns[0].ServerID != m.server || moveRuns[0].StorageID != m.st || moveRuns[0].Status != backups.RunSucceeded {
			t.Fatalf("the move's runs of %s = %+v", svc, moveRuns)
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
	// Steps 3 and 4: restored on B only, into copies B is told to run.
	if n := strings.Count(kinds(m.on("B")), string(proto.JobBackupRestore)); n != 2 {
		t.Fatalf("restores on B = %d (%v)", n, m.on("B"))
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
	m.tick(t, at(3, 0).Add(25*time.Hour))
	m.d.WaitRestores()
	if n := m.copies(t); n != 2 {
		t.Fatalf("copies after 25 hours = %d", n)
	}

	// Putting back removes B's copies and their volumes on B.
	m.d.PutBackMove(ctx, id, "Stopped for the test.")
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
	if got := m.wait(t, again); got.step != backups.MoveStepCopied {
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
