// Integration test for building without a Dockerfile: Railpack, at its
// pinned version, makes the plan for a small Node app, and the builder
// container builds it inside its limits with Railpack's frontend.
package docker_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// toolsDir is where the test keeps Railpack. STACKSTEAD_TEST_TOOLS_DIR points
// it at a folder that lasts between runs (a Docker volume, a CI cache), so the
// test does not wait on GitHub every time; the helper checks the archive's
// checksum either way. Otherwise it is a fresh folder.
func toolsDir(t *testing.T) string {
	if d := os.Getenv("STACKSTEAD_TEST_TOOLS_DIR"); d != "" {
		return d
	}
	return t.TempDir()
}

func TestRailpack_NodeAppBuildsWithinLimits(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	name, vol := "ss-test-builder-"+run, "ss-test-buildkit-"+run
	tag := "stackstead-test/railpack-" + run + ":v1"
	raw, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = raw.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		_, _ = raw.VolumeRemove(ctx, vol, client.VolumeRemoveOptions{Force: true})
		_, _ = raw.ImageRemove(ctx, tag, client.ImageRemoveOptions{Force: true, PruneChildren: true})
		_ = raw.Close()
	})

	const mib = int64(1) << 20
	// Railpack in a folder of the test's own: the helper's /var/lib/stackstead
	// is root's, and CI does not run as root.
	b := &agent.Builder{Driver: d, Name: name, Volume: vol, Logf: t.Logf, WorkDir: t.TempDir(), Railpack: &agent.Railpack{Dir: toolsDir(t)}}
	b.Set(&proto.BuildLimits{CPU: 1, MemoryBytes: 1536 * mib, CacheBytes: 2048 * mib, Slots: 1}, "test-01")
	sctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	release, err := b.Slot(sctx)
	if err != nil {
		t.Fatalf("no build slot: %v", err)
	}
	defer release()

	// The app, with no Dockerfile, in a folder of the checkout.
	dir := t.TempDir()
	app := filepath.Join(dir, "apps", "web")
	_ = os.MkdirAll(app, 0o755)
	for _, f := range []string{"package.json", "index.js"} {
		b, err := os.ReadFile(filepath.Join("testdata", "railpack-node", f))
		if err != nil {
			t.Fatal(err)
		}
		_ = os.WriteFile(filepath.Join(app, f), b, 0o644)
	}
	var log []string
	line := func(l string) { log = append(log, l) }
	plan, err := b.RailpackPlan(sctx, agent.ImageBuild{Dir: dir, Context: "apps/web", Tag: tag}, line)
	if err != nil {
		t.Fatalf("plan: %v\n%s", err, strings.Join(log, "\n"))
	}
	id, err := b.Build(sctx, agent.ImageBuild{Dir: dir, Context: "apps/web", Tag: tag, Plan: plan}, line)
	if err != nil {
		t.Fatalf("build: %v\n%s", err, strings.Join(log, "\n"))
	}
	if got, err := d.ImageID(ctx, tag); err != nil || got != id {
		t.Fatalf("image %s: %q, %v", tag, got, err)
	}
	if !strings.Contains(strings.Join(log, "\n"), "Railpack "+agent.RailpackVersion) {
		t.Fatalf("the log does not say Railpack built it:\n%s", strings.Join(log, "\n"))
	}
	// The build ran in the builder container, inside its limits.
	in, err := raw.ContainerInspect(ctx, name, client.ContainerInspectOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if in.Container.HostConfig.Memory != 1536*mib || in.Container.HostConfig.NanoCPUs != 1e9 {
		t.Fatalf("builder limits: memory %d, CPUs %d", in.Container.HostConfig.Memory, in.Container.HostConfig.NanoCPUs)
	}

	// Nothing to build: the message says what to do.
	empty := filepath.Join(dir, "docs")
	_ = os.MkdirAll(empty, 0o755)
	_ = os.WriteFile(filepath.Join(empty, "notes.txt"), []byte("not an app"), 0o644)
	if _, err := b.RailpackPlan(sctx, agent.ImageBuild{Dir: dir, Context: "docs", Tag: tag}, line); err == nil || !strings.Contains(err.Error(), "Railpack found no supported language in docs") {
		t.Fatalf("nothing to build: %v", err)
	}
}
