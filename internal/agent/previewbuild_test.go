// #1306 step 4c: a preview builds only in the preview builder, never in
// the app builder; an outside pull request's build reads no cache and
// leaves none.
package agent_test

import (
	"context"
	"errors"
	"strings"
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
	before := len(k.pruned())
	if res := r.RunJobWith(context.Background(), previewJob(srv, true), (&logSink{}).send); !res.OK {
		t.Fatalf("outside build: %+v", res)
	}
	p := k.pruned()
	if len(p) != before+1 || p[len(p)-1] != 0 {
		t.Fatalf("the cache was not emptied after the outside build: %v", p)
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
	k := &flakyKit{fakeKit: fakeKit{used: 1 << 30}, fails: 2}
	pv.Kit = func(context.Context) (agent.Kit, error) { return k, nil }
	built := 0
	pv.Solve = func(_ context.Context, req agent.ImageBuild, _ func(string)) error {
		built++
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
	if p := k.pruned(); len(p) != 1 || p[0] != 0 {
		t.Fatalf("prunes %v", p)
	}
}
