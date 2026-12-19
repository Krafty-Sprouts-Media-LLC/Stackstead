package deploys_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// A server that just joined has revision 0, as its helper has: it is sent its
// first desired state when it first reports, with its build limits, so a
// first deploy from Git can build on it. It said "This server is not set up
// for builds yet" until something else pushed.
func TestNewServerGetsItsFirstDesiredState(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var server uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update servers set desired_revision = 0, mem_total_bytes = 4294967296, disk_total_bytes = 64424509440, cpu_count = 2
		where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	h := newHelper()
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	report := func(rev int64) {
		raw, _ := json.Marshal(proto.Actual{Revision: rev})
		e.HandleMessage(ctx, server, proto.Envelope{V: proto.Version, Type: proto.TypeActual, Body: raw})
	}
	sent := func() []proto.Desired {
		h.mu.Lock()
		defer h.mu.Unlock()
		return append([]proto.Desired(nil), h.desired...)
	}
	report(0)
	deadline := time.Now().Add(5 * time.Second)
	for len(sent()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	got := sent()
	if len(got) != 1 || got[0].Builds == nil || got[0].Builds.MemoryBytes <= 0 || got[0].ServerName == "" {
		t.Fatalf("first desired state = %+v", got)
	}
	// Once it has it, it is not sent again.
	report(got[0].Revision)
	time.Sleep(200 * time.Millisecond)
	if n := len(sent()); n != 1 {
		t.Fatalf("sent %d desired states to a helper that is up to date", n)
	}
}

// freshServer is a server that just joined (revision 0) with an engine and
// a fake helper wired together, and a way to say what its helper reports.
func freshServer(t *testing.T, f *fixture) (server uuid.UUID, report func(rev int64), sent func() []proto.Desired) {
	t.Helper()
	ctx := context.Background()
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update servers set desired_revision = 0, mem_total_bytes = 4294967296, disk_total_bytes = 64424509440, cpu_count = 2
		where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	h := newHelper()
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	report = func(rev int64) {
		raw, _ := json.Marshal(proto.Actual{Revision: rev})
		e.HandleMessage(ctx, server, proto.Envelope{V: proto.Version, Type: proto.TypeActual, Body: raw})
	}
	sent = func() []proto.Desired {
		h.mu.Lock()
		defer h.mu.Unlock()
		return append([]proto.Desired(nil), h.desired...)
	}
	return server, report, sent
}

// #1612: two reports at once from a server at revision 0 (a helper that
// connects twice) send its first state once, at revision 1. Both reports
// read revision 0; a transaction holds the server's row so that both reach
// the update together, as they would on a busy connection.
func TestFirstDesiredStateIsSentOnceWhenReportsOverlap(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	server, report, sent := freshServer(t, f)
	tx, err := f.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `update servers set desired_revision = desired_revision where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	report(0)
	report(0)
	time.Sleep(500 * time.Millisecond) // both have read revision 0 and wait for the row
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for len(sent()) == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(500 * time.Millisecond)
	got := sent()
	if len(got) != 1 || got[0].Revision != 1 {
		t.Fatalf("sent %d first states, revisions %v; want one, at revision 1", len(got), revisionsOf(got))
	}
	var rev int64
	if err := f.pool.QueryRow(ctx, `select desired_revision from servers where id = $1`, server).Scan(&rev); err != nil || rev != 1 {
		t.Fatalf("revision = %d (%v), want 1", rev, err)
	}
}

func revisionsOf(ds []proto.Desired) []int64 {
	var out []int64
	for _, d := range ds {
		out = append(out, d.Revision)
	}
	return out
}

// #1612: a server that was removed is sent nothing when something reports
// for it.
func TestRemovedServerIsNotSentItsFirstDesiredState(t *testing.T) {
	f := setup(t)
	server, report, sent := freshServer(t, f)
	if _, err := f.pool.Exec(context.Background(), `update servers set removed_at = now() where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	report(0)
	time.Sleep(300 * time.Millisecond)
	if got := sent(); len(got) != 0 {
		t.Fatalf("a removed server was sent %d desired states", len(got))
	}
	var rev int64
	if err := f.pool.QueryRow(context.Background(), `select desired_revision from servers where id = $1`, server).Scan(&rev); err != nil || rev != 0 {
		t.Fatalf("revision = %d (%v), want it left at 0", rev, err)
	}
}

// #1961: a helper's word that Docker is not running is kept on its server, with
// Docker's own words and since when; its next report clears it.
func TestDockerDownIsKeptUntilTheNextReport(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var server uuid.UUID
	if err := f.pool.QueryRow(ctx, `select server_id from environments where id = $1`, f.env).Scan(&server); err != nil {
		t.Fatal(err)
	}
	h := newHelper()
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	read := func() (*string, *time.Time) {
		var msg *string
		var at *time.Time
		if err := f.pool.QueryRow(ctx, `select docker_error, docker_error_at from servers where id = $1`, server).Scan(&msg, &at); err != nil {
			t.Fatal(err)
		}
		return msg, at
	}
	down, _ := json.Marshal(proto.DockerDown{Error: "Cannot connect to the Docker daemon. Is the docker daemon running?"})
	e.HandleMessage(ctx, server, proto.Envelope{V: proto.Version, Type: proto.TypeDockerDown, Body: down})
	msg, first := read()
	if msg == nil || *msg != "Cannot connect to the Docker daemon. Is the docker daemon running?" || first == nil {
		t.Fatalf("docker_error %v at %v; want Docker's words and a time", msg, first)
	}
	// Said again, it keeps the time it was first said.
	e.HandleMessage(ctx, server, proto.Envelope{V: proto.Version, Type: proto.TypeDockerDown, Body: down})
	if _, again := read(); again == nil || !again.Equal(*first) {
		t.Fatalf("since %v, then %v; want the first time kept", first, again)
	}
	raw, _ := json.Marshal(proto.Actual{Revision: 1})
	e.HandleMessage(ctx, server, proto.Envelope{V: proto.Version, Type: proto.TypeActual, Body: raw})
	if msg, at := read(); msg != nil || at != nil {
		t.Fatalf("docker_error %v at %v after a report; want both cleared", msg, at)
	}
}
