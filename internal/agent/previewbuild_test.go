// #1306 step 4c: a preview builds only in the preview builder, never in
// the app builder; an outside pull request's build reads no cache and
// leaves none.
package agent_test

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func previewSetup(t *testing.T) (r *agent.Reconciler, app, pv *agent.Builder, pvKit *fakeKit, d *fakeBuilderDocker) {
	t.Helper()
	r, app, d, _ = buildSetup(t)
	pv, pd, k := newBuilder(*agent.PreviewLimits(&ownersLimits))
	pv.Driver = d
	_ = pd
	pv.Name, pv.Volume, pv.Network = agent.PreviewBuilderName, agent.PreviewBuilderName, agent.PreviewBuilderNetwork
	pv.WorkDir = t.TempDir()
	r.PreviewBuilder = pv
	return r, app, pv, k, d
}

func previewJob(srv *gitServer, outside bool) proto.Job {
	return proto.Job{ID: "j1", Kind: proto.JobBuild, Timeout: time.Minute, Build: &proto.BuildJob{
		RepoURL: srv.URL, Commit: srv.Commits[0], Token: testToken, Dockerfile: "Dockerfile", Context: ".",
		Tag: "stackstead/0190aaaa:pr-7", StepKey: "build:svc1", Preview: true, NoCache: outside,
	}}
}

func TestPreviewBuild_OnlyInThePreviewBuilder(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, app, pv, _, d := previewSetup(t)
	app.Solve = func(context.Context, agent.ImageBuild, func(string)) error {
		t.Error("a preview was built in the app builder")
		return errors.New("wrong builder")
	}
	pv.Solve = func(_ context.Context, req agent.ImageBuild, _ func(string)) error {
		if req.NoCache {
			t.Error("an inside preview's build was told to skip the cache")
		}
		d.addImage(req.Tag, "sha256:feed")
		return nil
	}
	if res := r.RunJobWith(context.Background(), previewJob(srv, false), (&logSink{}).send); !res.OK {
		t.Fatalf("preview build: %+v", res)
	}
	// The preview builder's container is its own, on its own network.
	if d.countCalls("network "+agent.PreviewBuilderNetwork) == 0 {
		t.Fatalf("the preview builder's network was not made first: %v", d.calls)
	}

	// No preview builder: refused, never the app builder.
	r.PreviewBuilder = nil
	if res := r.RunJobWith(context.Background(), previewJob(srv, false), (&logSink{}).send); res.OK || !strings.Contains(res.Message, "can't build previews") {
		t.Fatalf("without a preview builder: %+v", res)
	}
	// An app build never skips the cache, and a preview is never pushed.
	j := previewJob(srv, true)
	j.Build.Preview = false
	if res := r.RunJobWith(context.Background(), j, (&logSink{}).send); res.OK {
		t.Fatal("an app build ran without the cache")
	}
	r.PreviewBuilder = pv
	j = previewJob(srv, false)
	j.Build.Push = &proto.RegistryPush{Image: "registry.example/app:x"}
	if res := r.RunJobWith(context.Background(), j, (&logSink{}).send); res.OK {
		t.Fatal("a preview's image was pushed")
	}
}

func TestPreviewBuild_OutsideLeavesNoCache(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, _, pv, k, d := previewSetup(t)
	pv.Solve = func(_ context.Context, req agent.ImageBuild, _ func(string)) error {
		if !req.NoCache {
			t.Error("an outside pull request's build reads the cache")
		}
		d.addImage(req.Tag, "sha256:feed")
		return nil
	}
	var prunedBefore int
	inner := pv.Solve
	pv.Solve = func(ctx context.Context, req agent.ImageBuild, line func(string)) error {
		prunedBefore = len(k.pruned())
		return inner(ctx, req, line)
	}
	if res := r.RunJobWith(context.Background(), previewJob(srv, true), (&logSink{}).send); !res.OK {
		t.Fatalf("outside build: %+v", res)
	}
	// Emptied before (cache mounts survive BuildKit's no-cache) and after.
	if p := k.pruned(); prunedBefore != 1 || len(p) != 2 || p[0] != 0 || p[1] != 0 {
		t.Fatalf("prunes before the build %d, all %v", prunedBefore, p)
	}
}

func TestPreviewLimits(t *testing.T) {
	l := agent.PreviewLimits(&ownersLimits)
	if l.Slots != 1 || l.MemoryBytes != proto.PreviewBuilderMemoryBytes || l.CacheBytes != proto.PreviewBuilderCacheBytes || l.CPU != 1 {
		t.Fatalf("preview limits %+v", l)
	}
	if agent.PreviewLimits(nil) != nil || agent.PreviewLimits(&proto.BuildLimits{}) != nil {
		t.Fatal("a server that doesn't build builds previews")
	}
}

// flakyKit fails its first clean-ups.
type flakyKit struct {
	fakeKit
	fails int
}

func (k *flakyKit) Prune(ctx context.Context, olderThan time.Duration) (int64, error) {
	k.mu.Lock()
	if k.fails > 0 {
		k.fails--
		k.mu.Unlock()
		return 0, errors.New("buildkit is not answering")
	}
	k.mu.Unlock()
	return k.fakeKit.Prune(ctx, olderThan)
}

// A cache an outside build could not empty is emptied before the next
// preview build reads it, or that build doesn't run.
func TestPreviewBuild_DirtyCacheEmptiedFirst(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, _, pv, _, d := previewSetup(t)
	k := &flakyKit{fakeKit: fakeKit{used: 1 << 30}}
	pv.Kit = func(context.Context) (agent.Kit, error) { return k, nil }
	built := 0
	pv.Solve = func(_ context.Context, req agent.ImageBuild, _ func(string)) error {
		built++
		if built == 1 {
			k.mu.Lock()
			k.fails = 2 // the emptying after this build fails, and the next try
			k.mu.Unlock()
		}
		d.addImage(req.Tag, "sha256:feed")
		return nil
	}
	if res := r.RunJobWith(context.Background(), previewJob(srv, true), (&logSink{}).send); !res.OK {
		t.Fatalf("outside build: %+v", res)
	}
	// The emptying failed (1); the next build tries again first, fails (2),
	// and doesn't build.
	if res := r.RunJobWith(context.Background(), previewJob(srv, false), (&logSink{}).send); res.OK || built != 1 {
		t.Fatalf("a build read a cache an outside build left: %+v (built %d)", res, built)
	}
	// Then it empties and builds.
	if res := r.RunJobWith(context.Background(), previewJob(srv, false), (&logSink{}).send); !res.OK || built != 2 {
		t.Fatalf("after emptying: %+v (built %d)", res, built)
	}
	if p := k.pruned(); len(p) != 2 {
		t.Fatalf("prunes %v", p)
	}
}

// The cache outlives the helper: a new helper empties it before its first
// preview build, whatever ran before it.
func TestPreviewBuild_NewHelperEmptiesFirst(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, _, old, k, d := previewSetup(t)
	pv := agent.NewPreviewBuilder(d, t.Logf)
	pv.Limits, pv.Disk, pv.Kit, pv.WorkDir = old.Limits, old.Disk, old.Kit, old.WorkDir
	r.PreviewBuilder = pv
	pruned := -1
	pv.Solve = func(_ context.Context, req agent.ImageBuild, _ func(string)) error {
		pruned = len(k.pruned())
		d.addImage(req.Tag, "sha256:feed")
		return nil
	}
	if res := r.RunJobWith(context.Background(), previewJob(srv, false), (&logSink{}).send); !res.OK || pruned != 1 {
		t.Fatalf("first build after a start: %+v, emptied before it: %d", res, pruned)
	}
	if res := r.RunJobWith(context.Background(), previewJob(srv, false), (&logSink{}).send); !res.OK || len(k.pruned()) != 1 {
		t.Fatalf("an inside build after an inside build emptied the cache again: %v", k.pruned())
	}
}

// Owner's review of #1401, 4: previews need Docker 26 or newer.
func TestPreviewDocker(t *testing.T) {
	for v, want := range map[string]bool{"26.0.0": true, "27.5.1": true, "29.1.0": true, "25.0.5": false, "24.0.7": false, "": false, "x": false} {
		if got := agent.PreviewDocker(v); got != want {
			t.Errorf("PreviewDocker(%q) = %v", v, got)
		}
		if why := agent.NoPreviewsWhy(v); (why == "") != want || !want && !strings.Contains(why, "26") {
			t.Errorf("NoPreviewsWhy(%q) = %q", v, why)
		}
	}
}

// wallFailDocker fails to wall the preview builder's network when fail is set.
type wallFailDocker struct {
	*fakeBuilderDocker
	fail atomic.Bool
}

func (w *wallFailDocker) EnsureNetwork(ctx context.Context, name string, labels map[string]string) error {
	if name == agent.PreviewBuilderNetwork && w.fail.Load() {
		return errors.New("iptables: the walls can't be made")
	}
	return w.fakeBuilderDocker.EnsureNetwork(ctx, name, labels)
}

// Owner's review of #1401, 2, for the preview builder: once it has run,
// every heal puts its walls back (so a firewalld reload is undone at once),
// and when they can't be, the builder is stopped, never left unwalled.
func TestPreviewBuilder_HealKeepsItWalledOrStopsIt(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	r, _, pv, _, d := previewSetup(t)
	w := &wallFailDocker{fakeBuilderDocker: d}
	pv.Driver = w
	pv.Solve = func(_ context.Context, req agent.ImageBuild, _ func(string)) error {
		d.addImage(req.Tag, "sha256:feed")
		return nil
	}
	ctx := context.Background()

	// A helper that never built a preview makes no preview network.
	want := desired(1)
	want.Builds, want.ServerName = &ownersLimits, "edge-01"
	if err := r.Apply(ctx, want); err != nil {
		t.Fatal(err)
	}
	if n := d.countCalls("network " + agent.PreviewBuilderNetwork); n != 0 {
		t.Fatalf("heal made the preview builder's network with no preview build: %d", n)
	}

	if res := r.RunJobWith(ctx, previewJob(srv, false), (&logSink{}).send); !res.OK {
		t.Fatalf("preview build: %+v", res)
	}
	if st, _ := d.BuilderState(ctx, agent.PreviewBuilderName); !st.Exists {
		t.Fatal("the preview builder was not made")
	}
	before := d.countCalls("network " + agent.PreviewBuilderNetwork)
	_ = r.Heal(ctx)
	if d.countCalls("network "+agent.PreviewBuilderNetwork) != before+1 {
		t.Fatal("heal did not put the preview builder's walls back")
	}

	w.fail.Store(true)
	err := r.Heal(ctx)
	if err == nil || !strings.Contains(err.Error(), "preview builder") {
		t.Fatalf("heal with the builder's walls failing: %v", err)
	}
	if st, _ := d.BuilderState(ctx, agent.PreviewBuilderName); st.Exists {
		t.Fatal("the preview builder keeps running without its walls")
	}
	// And no preview builds until the walls are back.
	if res := r.RunJobWith(ctx, previewJob(srv, false), (&logSink{}).send); res.OK {
		t.Fatal("a preview built without the builder's walls")
	}
	w.fail.Store(false)
	if res := r.RunJobWith(ctx, previewJob(srv, false), (&logSink{}).send); !res.OK {
		t.Fatalf("preview build once walled again: %+v", res)
	}
}

// Owner's review of #1403, 4: a preview builder left by an earlier run of
// the helper is walled at the first heal, or stopped, not left until the
// next preview build.
func TestPreviewBuilder_LeftoverCheckedAtStart(t *testing.T) {
	srv := newGitServer(t, testToken, map[string]string{"Dockerfile": "FROM busybox:1.37\n"})
	for _, fail := range []bool{false, true} {
		// An earlier run of the helper built a preview, so its builder
		// container is there.
		r, _, pv, _, d := previewSetup(t)
		pv.Solve = func(_ context.Context, req agent.ImageBuild, _ func(string)) error {
			d.addImage(req.Tag, "sha256:feed")
			return nil
		}
		if res := r.RunJobWith(context.Background(), previewJob(srv, false), (&logSink{}).send); !res.OK {
			t.Fatalf("preview build: %+v", res)
		}
		// This run: a new helper, a new preview builder.
		w := &wallFailDocker{fakeBuilderDocker: d}
		w.fail.Store(fail)
		again, _, _ := newBuilder(*agent.PreviewLimits(&ownersLimits))
		again.Driver = w
		again.Name, again.Volume, again.Network = agent.PreviewBuilderName, agent.PreviewBuilderName, agent.PreviewBuilderNetwork
		r.PreviewBuilder = again
		before := d.countCalls("network " + agent.PreviewBuilderNetwork)
		want := desired(1)
		want.Builds, want.ServerName = &ownersLimits, "edge-01"
		_ = r.Apply(context.Background(), want)
		st, _ := d.BuilderState(context.Background(), agent.PreviewBuilderName)
		switch {
		case !fail && d.countCalls("network "+agent.PreviewBuilderNetwork) != before+1:
			t.Fatal("the leftover preview builder's walls were not checked at the first heal")
		case !fail && !st.Exists:
			t.Fatal("a walled leftover builder was removed")
		case fail && st.Exists:
			t.Fatal("a leftover preview builder runs without its walls")
		}
	}
}
