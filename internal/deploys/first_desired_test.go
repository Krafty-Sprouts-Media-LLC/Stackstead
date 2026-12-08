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
