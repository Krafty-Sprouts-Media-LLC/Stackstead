// #546: while a move of an environment is open, its databases' Memory &
// CPU, Stop and Start are refused, and its deploys wait and run once the
// move ends.
package deploys_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// openMove opens a move of the fixture's environment to a new server.
func (f *fixture) openMove(t *testing.T) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	to, id := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-02')`, to, f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state)
		select $1, $2, e.id, e.server_id, $3, 'running' from environments e where e.id = $4`, id, f.ws, to, f.env); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestMoveRefusesDatabaseControls(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	db := oldDatabase(t, f, "db", "postgres")
	if d := f.deploy(t, e, deploys.Request{ServiceID: &db, Tag: "18", Trigger: deploys.TriggerDashboard}); d.Status != deploys.StatusSucceeded {
		t.Fatalf("first deploy = %+v", d)
	}
	admin := dev
	admin.Role = tenancy.RoleAdmin
	move := f.openMove(t)
	const want = "Booking is moving to apps-02. Changing its size, Stop and Start wait until the move ends."
	for name, in := range map[string]map[string]any{
		"database.size": {"databaseId": db, "memoryBytes": 512 << 20},
		"database.stop": {"databaseId": db},
	} {
		if _, err := f.call(admin, name, in); err == nil || err.Error() != want {
			t.Fatalf("%s during a move = %v, want %q", name, err, want)
		}
	}
	// Start: stopped before the move began.
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update services set settings = settings || '{"paused": true}', live_settings = live_settings || '{"paused": true}' where id = $1`, db); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(admin, "database.start", map[string]any{"databaseId": db}); err == nil || err.Error() != want {
		t.Fatalf("database.start during a move = %v, want %q", err, want)
	}
	// Once it ends, they open again.
	if _, err := f.pool.Exec(ctx, `update moves set state = 'done', ended_at = now() where id = $1`, move); err != nil {
		t.Fatal(err)
	}
	if _, err := f.call(admin, "database.start", map[string]any{"databaseId": db}); err != nil {
		t.Fatalf("database.start after the move = %v", err)
	}
}

func TestMoveHoldsDeploys(t *testing.T) {
	defer deploys.SetMoveWaitEvery(20 * time.Millisecond)()
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	move := f.openMove(t)
	id, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, ServiceID: &f.web, Tag: "v2", Actor: dev, Trigger: deploys.TriggerDashboard})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if d, err := deploys.Get(ctx, f.pool, f.ws, id); err != nil || d.Status != deploys.StatusQueued {
		t.Fatalf("a deploy during a move = %+v %v, want it to wait queued", d, err)
	}
	var said string
	_ = f.pool.QueryRow(ctx, `select coalesce(string_agg(reason, ' | '), '') from trigger_events where deployment_id = $1`, id).Scan(&said)
	if !strings.Contains(said, "Booking is moving to apps-02. This deploy waits until the move ends.") {
		t.Fatalf("its trigger log = %q, want the move's words", said)
	}
	if _, err := f.pool.Exec(ctx, `update moves set state = 'put_back', ended_at = now() where id = $1`, move); err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, id); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("the deploy after the move = %+v %v, want it to run", d, err)
	}
}

// While an owner keeps the copy on the new server after "move end" ran on A past
// the switch, the server the environment is on runs nothing of it and
// routes none of its addresses: neither copy takes a write meanwhile.
func TestMoveWaitingForAChoiceRunsNothing(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard})
	var server uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	runs := func() bool {
		if err := e.PushDesired(ctx, server, nil); err != nil {
			t.Fatal(err)
		}
		for _, s := range h.lastDesired().Services {
			if s.ID == f.web.String() {
				return true
			}
		}
		return false
	}
	if !runs() {
		t.Fatal("the part is not in the server's state before the move")
	}
	id := f.openMove(t)
	if _, err := f.pool.Exec(ctx, `update moves set state = 'choose' where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if runs() {
		t.Fatal("the part runs while the owner chooses a copy")
	}
	if _, err := f.pool.Exec(ctx, `update moves set state = 'done', ended_at = now() where id = $1`, id); err != nil {
		t.Fatal(err)
	}
	if !runs() {
		t.Fatal("the part does not run again once the owner chose")
	}
}

// #1388 item 2: a deploy that was waiting for a move when the control
// server restarted is said as such, with what to do, not as an ordinary
// interruption; the others are as before.
func TestRestartEndsAMoveWaitWithItsOwnWords(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	f.openMove(t)
	queued, running := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status)
			values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'queued')`, []any{queued, f.ws, f.env, f.web}},
		// Running: it may have started before the move did (review of #1545).
		{`insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status)
			values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'running')`, []any{running, f.ws, f.env, f.web}},
	} {
		if _, err := f.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	n, err := deploys.FailInterrupted(ctx, f.pool, deploys.InterruptedReason)
	if err != nil || n != 2 {
		t.Fatalf("FailInterrupted = %d %v", n, err)
	}
	for id, want := range map[uuid.UUID]string{queued: deploys.MoveInterruptedReason, running: deploys.InterruptedReason} {
		var reason string
		_ = f.pool.QueryRow(ctx, `select reason from deployments where id = $1`, id).Scan(&reason)
		if reason != want {
			t.Fatalf("reason = %q, want %q", reason, want)
		}
	}
}

// #141: a control server that restarts after the switch, while the old copies
// stop, says the deploy succeeded: its version is live and can be rolled back.
func TestRestartAfterTheSwitchIsASuccess(t *testing.T) {
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v2", Trigger: deploys.TriggerDashboard})
	var switched bool
	if err := f.pool.QueryRow(ctx, `select switched_at is not null from deployments where id = $1`, d.ID).Scan(&switched); err != nil || !switched {
		t.Fatalf("the switch was not recorded: %v %v", switched, err)
	}
	// As it stood when the restart came: live, its old copies stopping.
	for _, q := range []string{`update deployments set status = 'running', finished_at = null where id = $1`,
		`update deployment_steps set state = 'running', finished_at = null where deployment_id = $1 and key = 'stop'`} {
		if _, err := f.pool.Exec(ctx, q, d.ID); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := deploys.FailInterrupted(ctx, f.pool, deploys.InterruptedReason); err != nil || n != 0 {
		t.Fatalf("FailInterrupted = %d %v", n, err)
	}
	var status, reason string
	var open int
	_ = f.pool.QueryRow(ctx, `select status, coalesce(reason, '') from deployments where id = $1`, d.ID).Scan(&status, &reason)
	_ = f.pool.QueryRow(ctx, `select count(*) from deployment_steps where deployment_id = $1 and state in ('running', 'waiting')`, d.ID).Scan(&open)
	if status != "succeeded" || reason != "" || open != 0 {
		t.Fatalf("status %q, reason %q, %d steps open", status, reason, open)
	}
}

// #1546: a move that begins after a deploy looked for one, and commits
// while the deploy waits to go running, holds it: the deploy takes the
// environment's row for share before going running, and the move's start
// holds it for no key update.
func TestMoveStartingAsADeployGoesRunningHoldsIt(t *testing.T) {
	defer deploys.SetMoveWaitEvery(20 * time.Millisecond)()
	f := setup(t)
	e, _ := newEngine(t, f)
	ctx := context.Background()
	// A move's start, its row locked and its move written, not committed.
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `select 1 from environments where id = $1 for no key update`, f.env); err != nil {
		t.Fatal(err)
	}
	to, move := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-02')`, to, f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state)
		select $1, $2, e.id, e.server_id, $3, 'running' from environments e where e.id = $4`, move, f.ws, to, f.env); err != nil {
		t.Fatal(err)
	}
	// The deploy sees no move yet (not committed), and waits on the row.
	id, err := e.Deploy(ctx, deploys.Request{WorkspaceID: f.ws, ServiceID: &f.web, Tag: "v2", Actor: dev, Trigger: deploys.TriggerDashboard})
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	time.Sleep(300 * time.Millisecond)
	if d, err := deploys.Get(ctx, f.pool, f.ws, id); err != nil || d.Status != deploys.StatusQueued {
		t.Fatalf("a deploy as a move began = %+v %v, want it to wait queued", d, err)
	}
	if _, err := f.pool.Exec(ctx, `update moves set state = 'put_back', ended_at = now() where id = $1`, move); err != nil {
		t.Fatal(err)
	}
	wctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wctx, id); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("the deploy after the move = %+v %v, want it to run", d, err)
	}
}
