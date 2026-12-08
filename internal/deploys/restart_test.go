// Tests for restarting parts: one part or every part of an environment,
// databases first, the first part that does not come back ending the run,
// and the refusals that change nothing.
package deploys_test

import (
	"context"
	"encoding/json"
	"errors"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// restarts records the parts a restart asked for, failing the one named fail.
type restarts struct {
	mu     sync.Mutex
	parts  []uuid.UUID
	fail   uuid.UUID
	online bool
	// after runs once a part restarted (a move beginning meanwhile, #1531).
	after func(uuid.UUID)
}

func (r *restarts) restart(_ context.Context, _, id uuid.UUID) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.parts = append(r.parts, id)
	if id == r.fail {
		return errors.New("copy 1 of worker restarted but is not healthy")
	}
	if r.after != nil {
		r.after(id)
	}
	return nil
}

func (r *restarts) got() []uuid.UUID {
	r.mu.Lock()
	defer r.mu.Unlock()
	return slices.Clone(r.parts)
}

type restartFixture struct {
	*fixture
	rs         *restarts
	db, worker uuid.UUID
	cron       uuid.UUID
}

// setupRestart is the Booking app with web, worker, a database and a
// scheduled job, all deployed, and an engine whose helper calls are recorded.
func setupRestart(t *testing.T) *restartFixture {
	t.Helper()
	f := setup(t)
	ctx := context.Background()
	rf := &restartFixture{fixture: f, rs: &restarts{online: true}}
	rf.worker = f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "worker", "image": "ghcr.io/org/web", "tag": "v1"})["id"].(uuid.UUID)
	rf.db = f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "db", "image": "postgres", "tag": "18"})["id"].(uuid.UUID)
	rf.cron = f.must(t, dev, "service.create", map[string]any{"environmentId": f.env, "name": "nightly", "image": "ghcr.io/org/web", "tag": "v1"})["id"].(uuid.UUID)
	if _, err := f.pool.Exec(ctx, `update services set kind = 'database' where id = $1`, rf.db); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update services set status = 'running', live_settings = settings where workspace_id = $1`, f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update services set live_settings = live_settings || '{"schedule": "0 3 * * *"}' where id = $1`, rf.cron); err != nil {
		t.Fatal(err)
	}
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: nopHub{},
		Connected: func(uuid.UUID) bool {
			rf.rs.mu.Lock()
			defer rf.rs.mu.Unlock()
			return rf.rs.online
		},
		RestartPart: rf.rs.restart})
	if err != nil {
		t.Fatal(err)
	}
	e.RegisterActions(f.reg)
	return rf
}

type nopHub struct{}

func (nopHub) Send(context.Context, uuid.UUID, string, any) error { return nil }

// followup waits for the second Activity record of action, the one saying how it went.
func (f *fixture) followup(t *testing.T, action string) string {
	t.Helper()
	for range 100 {
		rows, err := f.pool.Query(context.Background(), `select summary from activity where workspace_id = $1 and action = $2 order by id`, f.ws, action)
		if err != nil {
			t.Fatal(err)
		}
		var all []string
		for rows.Next() {
			var s string
			_ = rows.Scan(&s)
			all = append(all, s)
		}
		rows.Close()
		if len(all) >= 2 {
			return all[1]
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no follow-up Activity for %s", action)
	return ""
}

func TestRestartEveryPart_DatabasesFirstSkipsScheduledJobs(t *testing.T) {
	rf := setupRestart(t)
	out, err := rf.exec(dev, "environment.restart", map[string]any{"environmentId": rf.env})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(out["parts"].([]string), []string{"db", "web", "worker"}) {
		t.Fatalf("parts = %v", out["parts"])
	}
	got := rf.followup(t, "environment.restart")
	if got != "Restarted every part of Booking (production): db, web and worker." {
		t.Fatalf("follow-up = %q", got)
	}
	if want := []uuid.UUID{rf.db, rf.web, rf.worker}; !slices.Equal(rf.rs.got(), want) {
		t.Fatalf("restarted %v, want %v", rf.rs.got(), want)
	}
}

func TestRestartEveryPart_FirstFailureLeavesTheRestUntouched(t *testing.T) {
	rf := setupRestart(t)
	rf.rs.fail = rf.web
	if _, err := rf.exec(dev, "environment.restart", map[string]any{"environmentId": rf.env}); err != nil {
		t.Fatal(err)
	}
	got := rf.followup(t, "environment.restart")
	for _, want := range []string{"Could not restart Booking (production).", "web did not come back", "Already restarted: db.", "Not touched and still running as before: worker."} {
		if !strings.Contains(got, want) {
			t.Fatalf("follow-up = %q, want %q in it", got, want)
		}
	}
	if want := []uuid.UUID{rf.db, rf.web}; !slices.Equal(rf.rs.got(), want) {
		t.Fatalf("restarted %v, want %v and nothing after", rf.rs.got(), want)
	}
}

func TestRestartOnePart(t *testing.T) {
	rf := setupRestart(t)
	if _, err := rf.exec(dev, "service.restart", map[string]any{"serviceId": rf.worker}); err != nil {
		t.Fatal(err)
	}
	if got := rf.followup(t, "service.restart"); got != "Restarted worker of Booking (production)." {
		t.Fatalf("follow-up = %q", got)
	}
	if !slices.Equal(rf.rs.got(), []uuid.UUID{rf.worker}) {
		t.Fatalf("restarted %v", rf.rs.got())
	}
}

func TestRestart_RefusalsChangeNothing(t *testing.T) {
	rf := setupRestart(t)
	ctx := context.Background()
	var invalid *actions.InvalidError

	// A viewer may not restart; the same rule for one part and for all.
	viewer := dev
	viewer.Role = tenancy.RoleViewer
	if _, err := rf.exec(viewer, "service.restart", map[string]any{"serviceId": rf.web}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("viewer, one part: %v", err)
	}
	if _, err := rf.exec(viewer, "environment.restart", map[string]any{"environmentId": rf.env}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("viewer, every part: %v", err)
	}
	// A scheduled job has nothing running.
	if _, err := rf.exec(dev, "service.restart", map[string]any{"serviceId": rf.cron}); !errors.As(err, &invalid) {
		t.Fatalf("scheduled job: %v", err)
	}
	// The server is offline.
	rf.rs.online = false
	if _, err := rf.exec(dev, "environment.restart", map[string]any{"environmentId": rf.env}); !errors.As(err, &invalid) || !strings.Contains(err.Error(), "not connected") {
		t.Fatalf("offline: %v", err)
	}
	rf.rs.online = true
	// The app is moving (#1388 item 1).
	to, mv := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := rf.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-09')`, to, rf.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := rf.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state)
		select $1, $2, e.id, e.server_id, $4, 'running' from environments e where e.id = $3`, mv, rf.ws, rf.env, to); err != nil {
		t.Fatal(err)
	}
	for _, call := range []struct {
		name string
		in   map[string]any
	}{{"environment.restart", map[string]any{"environmentId": rf.env}}, {"service.restart", map[string]any{"serviceId": rf.web}}} {
		if _, err := rf.exec(dev, call.name, call.in); !errors.As(err, &invalid) || !strings.Contains(err.Error(), "Restarts wait until the move ends.") {
			t.Fatalf("%s during a move: %v", call.name, err)
		}
	}
	if _, err := rf.pool.Exec(ctx, `delete from moves where id = $1`, mv); err != nil {
		t.Fatal(err)
	}
	// A deploy is under way.
	if _, err := rf.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'dashboard', 'running')`, uuid.Must(uuid.NewV7()), rf.ws, rf.env, rf.worker); err != nil {
		t.Fatal(err)
	}
	if _, err := rf.exec(dev, "environment.restart", map[string]any{"environmentId": rf.env}); !errors.As(err, &invalid) || !strings.Contains(err.Error(), "deploy") {
		t.Fatalf("deploy under way: %v", err)
	}
	// Nothing deployed yet.
	if _, err := rf.pool.Exec(ctx, `update services set status = 'new', live_settings = null where workspace_id = $1`, rf.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := rf.exec(dev, "environment.restart", map[string]any{"environmentId": rf.env}); !errors.As(err, &invalid) {
		t.Fatalf("nothing deployed: %v", err)
	}
	if n := len(rf.rs.got()); n != 0 {
		t.Fatalf("refused restarts asked the server %d times", n)
	}
	var recorded int
	_ = rf.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and action like '%.restart'`, rf.ws).Scan(&recorded)
	if recorded != 0 {
		t.Fatalf("refused restarts left %d Activity records", recorded)
	}
}

// answerHelper answers every job with ok and records it.
type answerHelper struct {
	eng  *deploys.Engine
	ok   bool
	mu   sync.Mutex
	jobs []proto.Job
}

func (h *answerHelper) Send(_ context.Context, server uuid.UUID, typ string, body any) error {
	if typ != proto.TypeJob {
		return nil
	}
	j := body.(proto.Job)
	h.mu.Lock()
	h.jobs = append(h.jobs, j)
	h.mu.Unlock()
	go func() {
		raw, _ := json.Marshal(proto.JobResult{ID: j.ID, OK: h.ok, Step: string(j.Kind), Message: "web restarted but is not healthy."})
		h.eng.HandleMessage(context.Background(), server, proto.Envelope{V: proto.Version, Type: proto.TypeJobResult, Body: raw})
	}()
	return nil
}

func TestEngineRestartPart_AsksTheHelper(t *testing.T) {
	pool := dbtest.New(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "master.key"))
	h := &answerHelper{ok: true}
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: pool, Box: box, Hub: h})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	part := uuid.New()
	if err := e.RestartPart(context.Background(), uuid.New(), part); err != nil {
		t.Fatal(err)
	}
	if len(h.jobs) != 1 || h.jobs[0].Kind != proto.JobRestart || h.jobs[0].Service.ID != part.String() {
		t.Fatalf("jobs = %+v", h.jobs)
	}
	h.ok = false
	if err := e.RestartPart(context.Background(), uuid.New(), part); err == nil || err.Error() != "web restarted but is not healthy" {
		t.Fatalf("helper's refusal = %v", err)
	}
}

// #1531: a move that begins after the restart's check, while its parts
// restart one by one, stops the rest: none restarts mid-move.
func TestRestartStopsWhenAMoveBeginsMidway(t *testing.T) {
	rf := setupRestart(t)
	ctx := context.Background()
	to := uuid.Must(uuid.NewV7())
	if _, err := rf.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'apps-09')`, to, rf.ws); err != nil {
		t.Fatal(err)
	}
	rf.rs.after = func(id uuid.UUID) {
		if id != rf.db {
			return
		}
		if _, err := rf.pool.Exec(ctx, `insert into moves (id, workspace_id, environment_id, from_server, to_server, state)
			select $1, $2, e.id, e.server_id, $3, 'running' from environments e where e.id = $4`, uuid.Must(uuid.NewV7()), rf.ws, to, rf.env); err != nil {
			t.Error(err)
		}
	}
	if _, err := rf.exec(dev, "environment.restart", map[string]any{"environmentId": rf.env}); err != nil {
		t.Fatal(err)
	}
	got := rf.followup(t, "environment.restart")
	if !strings.Contains(got, "Restarts wait until the move ends.") || !strings.Contains(got, "Not touched and still running as before: web and worker.") {
		t.Fatalf("follow-up = %q", got)
	}
	if want := []uuid.UUID{rf.db}; !slices.Equal(rf.rs.got(), want) {
		t.Fatalf("restarted %v, want only %v", rf.rs.got(), want)
	}
}
