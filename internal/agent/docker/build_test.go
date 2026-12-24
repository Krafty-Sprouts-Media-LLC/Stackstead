// Integration test for a real build: the helper's builder runs BuildKit in
// its own container, builds a Dockerfile with a build argument and a secret,
// and the image lands in Docker with the secret nowhere in it.
package docker_test

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const buildSecret = "k3y-s3cret-v4lue-9f2c"

func TestBuild_SecretBuildArgsNotInImageHistory(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	name, vol := "ss-test-builder-"+run, "ss-test-buildkit-"+run
	tag := "stackstead-test/build-" + run + ":v1"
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

	// The builder under names of this test's own, so a real one is left alone.
	b := &agent.Builder{Driver: d, Name: name, Volume: vol, Logf: t.Logf}
	const mib = int64(1) << 20
	b.Set(&proto.BuildLimits{CPU: 1, MemoryBytes: 1024 * mib, CacheBytes: 2048 * mib, Slots: 1}, "test-01")
	sctx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()
	release, err := b.Slot(sctx)
	if err != nil {
		t.Fatalf("no build slot: %v", err)
	}
	defer release()

	dir := t.TempDir()
	dockerfile := "FROM busybox:1.37\n" +
		"ARG GREETING\n" +
		"RUN echo \"greeting=$GREETING\" > /greeting\n" +
		// The secret is only in the mount: the step keeps its length, to show
		// it was there.
		"RUN --mount=type=secret,id=API_KEY sh -c 'echo secret-was-there-$(wc -c < /run/secrets/API_KEY) > /proof'\n" +
		"CMD [\"cat\", \"/greeting\", \"/proof\"]\n"
	if err := os.MkdirAll(filepath.Join(dir, "app"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "app", "Dockerfile"), []byte(dockerfile), 0o644); err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var lines []string
	id, err := b.Build(sctx, agent.ImageBuild{
		Dir: dir, Dockerfile: "app/Dockerfile", Context: "app", Tag: tag,
		Args: map[string]string{"GREETING": "hello"}, Secrets: map[string]string{"API_KEY": buildSecret},
	}, func(l string) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, l)
	})
	if err != nil {
		t.Fatalf("build: %v\n%s", err, strings.Join(lines, "\n"))
	}

	// The image is in Docker under its tag, and its ID is what came back.
	in, err := raw.ImageInspect(ctx, tag)
	if err != nil || in.ID != id || !strings.HasPrefix(id, "sha256:") {
		t.Fatalf("image %q, %v; the build returned %q", in.ID, err, id)
	}
	text := strings.Join(lines, "\n")
	// BuildKit shows each step with its build arguments filled in.
	if !strings.Contains(text, "RUN echo \"greeting=hello\"") || !strings.Contains(text, "#7 exporting to docker image format") {
		t.Errorf("the build's progress lines are missing:\n%s", text)
	}

	// The secret reached the build (the RUN step checked it) and nothing
	// kept it: not the image's history, not its settings, not its layers.
	out, code, err := d.Exec(ctx, tag, service("build-run-"+run, tag, netName, run), nil, time.Minute)
	if err != nil || code != 0 || !strings.Contains(out, "greeting=hello") || !strings.Contains(out, "secret-was-there-21") {
		t.Fatalf("running the image: %q, exit %d, %v", out, code, err)
	}
	hist, err := raw.ImageHistory(ctx, tag)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range hist.Items {
		if strings.Contains(h.CreatedBy, buildSecret) {
			t.Errorf("the image's history holds the secret: %s", h.CreatedBy)
		}
	}
	for _, e := range in.Config.Env {
		if strings.Contains(e, buildSecret) {
			t.Errorf("the image's settings hold the secret: %s", e)
		}
	}
	saved, err := raw.ImageSave(ctx, []string{tag})
	if err != nil {
		t.Fatal(err)
	}
	all, err := io.ReadAll(saved)
	_ = saved.Close()
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(all, []byte(buildSecret)) {
		t.Error("the saved image holds the secret")
	}
	if strings.Contains(text, buildSecret) {
		t.Error("a progress line holds the secret")
	}
}
