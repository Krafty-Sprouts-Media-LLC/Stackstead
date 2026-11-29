// Tests for what the control server tells a helper about builds: the
// server's build limits ride along with its desired state, and clearing the
// build cache is a job the helper answers with what it freed.
package deploys_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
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

func TestBuildImage_LogsGoToTheirStep(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	server := f.serverID(t)
	dep := f.newDeployment(t)
	key := "build:" + f.web.String()
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "NPM_TOKEN", "value": "npm_s3cret_t0ken", "secret": true})
	h.buildLines = []string{"#1 load build definition", "#5 RUN echo npm_s3cret_t0ken"}
	h.digest = "sha256:feed"
	job := proto.BuildJob{RepoURL: "https://github.com/acme/web.git", Commit: strings.Repeat("a", 40), Token: "ghs_x", Dockerfile: "Dockerfile", Context: ".", Tag: "stackstead/a:b", StepKey: key}

	digest, err := e.BuildImage(ctx, server, dep, job, time.Minute)
	if err != nil || digest != "sha256:feed" {
		t.Fatalf("build: %q, %v", digest, err)
	}
	h.mu.Lock()
	sent := h.jobs[len(h.jobs)-1]
	h.mu.Unlock()
	if sent.Kind != proto.JobBuild || sent.Build == nil || sent.Build.StepKey != key || sent.Build.Token != "ghs_x" || sent.Build.Commit != job.Commit || sent.Timeout != time.Minute {
		t.Fatalf("sent %+v", sent)
	}
	steps := deploys.NewSteps(f.pool, f.box)
	list, _ := steps.List(ctx, dep)
	if len(list) != 1 || list[0].Key != key || list[0].State != deploys.StepSucceeded || list[0].RunAt == nil {
		t.Fatalf("steps %+v", list)
	}
	if log, _ := steps.Log(ctx, dep, key); log != "#1 load build definition\n#5 RUN echo ••••\n" {
		t.Fatalf("log %q", log)
	}

	// A failed build fails its step with the helper's words.
	h.fail[proto.JobBuild] = "The build ran out of memory (4.8 GB for builds on main-01). Raise build memory in the server's settings, or build fewer images at once."
	if _, err := e.BuildImage(ctx, server, dep, job, time.Minute); err == nil || err.Error() != h.fail[proto.JobBuild] {
		t.Fatalf("a failed build returned %v", err)
	}
	list, _ = steps.List(ctx, dep)
	if list[0].State != deploys.StepFailed || list[0].Message != h.fail[proto.JobBuild] {
		t.Fatalf("after a failed build: %+v", list[0])
	}
}

// A server with builds turned off says so in its desired state, with no
// limits, so its helper removes its builder (#780). Turned on again it
// gets its saved limits back.
func TestDesired_BuildsOffReachesTheHelper(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	ctx := context.Background()
	server := f.serverID(t)
	const gib = int64(1) << 30
	if _, err := f.pool.Exec(ctx, `update servers set cpu_count = 1, mem_total_bytes = $2, disk_total_bytes = $3, build_limits = '{"off": true, "cpu": 1}' where id = $1`, server, gib, 25*gib); err != nil {
		t.Fatal(err)
	}
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	if d := h.lastDesired(); d.Builds != nil || !d.BuildsOff {
		t.Fatalf("off: builds %+v, off %v; want no limits and off", d.Builds, d.BuildsOff)
	}
	if _, err := f.pool.Exec(ctx, `update servers set build_limits = '{"off": false, "cpu": 1}' where id = $1`, server); err != nil {
		t.Fatal(err)
	}
	if err := e.PushDesired(ctx, server, nil); err != nil {
		t.Fatal(err)
	}
	if d := h.lastDesired(); d.Builds == nil || d.BuildsOff || d.Builds.CPU != 1 {
		t.Fatalf("on again: builds %+v, off %v; want its limits back", d.Builds, d.BuildsOff)
	}
}
