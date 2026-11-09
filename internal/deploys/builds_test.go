// Tests for what the control server tells a helper about builds: the
// server's build limits ride along with its desired state, and clearing the
// build cache is a job the helper answers with what it freed.
package deploys_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestDesired_CarriesBuildLimitsAndServerName(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	server := f.serverID(t)
	const gib = int64(1) << 30

	// A server whose size is not known yet does not build.
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	if d := h.lastDesired(); d.Builds != nil || d.ServerName != "main-01" {
		t.Fatalf("before the size is known: builds %+v, server name %q; want no limits and main-01", d.Builds, d.ServerName)
	}

	// 8 CPUs, 16 GiB, 200 GiB: half the CPUs, 40% of the memory, one build at
	// a time per 4 GiB of it, a tenth of the disk.
	if _, err := f.pool.Exec(ctx, `update servers set cpu_count = 8, mem_total_bytes = $2, disk_total_bytes = $3 where id = $1`, server, 16*gib, 200*gib); err != nil {
		t.Fatal(err)
	}
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	want := proto.BuildLimits{CPU: 4, MemoryBytes: 16 * gib * 4 / 10, CacheBytes: 20 * gib, Slots: 1}
	if d := h.lastDesired(); d.Builds == nil || *d.Builds != want {
		t.Fatalf("limits %+v, want %+v", d.Builds, want)
	}

	// What an admin saved wins over the server's size.
	if _, err := f.pool.Exec(ctx, `update servers set build_limits = '{"cpu": 2, "slots": 3}' where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	want.CPU, want.Slots = 2, 3
	if d := h.lastDesired(); d.Builds == nil || *d.Builds != want {
		t.Fatalf("saved limits %+v, want %+v", d.Builds, want)
	}
}

func TestClearBuildCache_SendsJobAndReturnsFreed(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	server := f.serverID(t)

	h.freed[proto.JobClearCache] = 31 << 30
	freed, err := e.ClearBuildCache(ctx, server)
	if err != nil || freed != 31<<30 {
		t.Fatalf("freed %d, %v; want 31 GiB", freed, err)
	}
	if got := h.kinds(); len(got) != 1 || got[0] != string(proto.JobClearCache) {
		t.Fatalf("sent %v, want one clear-cache job", got)
	}
	h.mu.Lock()
	timeout := h.jobs[0].Timeout
	h.mu.Unlock()
	if timeout <= 0 {
		t.Fatal("the job has no time limit, so the helper would give up at once while it waits for builds")
	}

	// The helper's own words come back when it could not.
	h.fail[proto.JobClearCache] = "BuildKit did not answer."
	if _, err := e.ClearBuildCache(ctx, server); err == nil || !strings.Contains(err.Error(), "BuildKit did not answer.") {
		t.Fatalf("a failed clear returned %v", err)
	}
}
