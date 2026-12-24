// Integration test for a build that runs out of memory: a build step that
// takes more memory than the builder has is killed, and the build says so
// in the plan's words, with the server's build memory (#180).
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

func TestBuild_OutOfMemorySaysSo(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	name, vol := "ss-test-builder-"+run, "ss-test-buildkit-"+run
	tag := "stackstead-test/oom-" + run + ":v1"
	raw, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_, _ = raw.ContainerRemove(ctx, name, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
		_, _ = raw.VolumeRemove(ctx, vol, client.VolumeRemoveOptions{Force: true})
		_ = raw.Close()
	})
	const mib = int64(1) << 20
	b := &agent.Builder{Driver: d, Name: name, Volume: vol, Logf: t.Logf}
	b.Set(&proto.BuildLimits{CPU: 1, MemoryBytes: 512 * mib, CacheBytes: 1024 * mib, Slots: 1}, "edge-01")
	sctx, cancel := context.WithTimeout(ctx, 5*time.Minute)
	defer cancel()
	release, err := b.Slot(sctx)
	if err != nil {
		t.Fatalf("no build slot: %v", err)
	}
	defer release()

	dir := t.TempDir()
	// awk doubles a string until it is killed: past the builder's memory and swap.
	_ = os.WriteFile(filepath.Join(dir, "Dockerfile"), []byte("FROM busybox:1.37\nRUN awk 'BEGIN { s = \"x\"; while (1) s = s s }'\n"), 0o644)
	_, err = b.Build(sctx, agent.ImageBuild{Dir: dir, Dockerfile: "Dockerfile", Context: ".", Tag: tag}, func(string) {})
	if err == nil {
		t.Fatal("a build past its memory succeeded")
	}
	msg := b.Explain(sctx, err).Error()
	if !strings.HasPrefix(msg, "The build ran out of memory (0.5 GB for builds on edge-01).") {
		t.Fatalf("the build said %q", msg)
	}
}
