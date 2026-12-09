// Tests for one-off containers (restic runs in them): stdin streams in and
// stdout out, secret files are copied in read-only and never in the
// environment, a read-only volume can't be written, a broken stdin stops the
// container, and nothing is left behind. They need Docker on Linux (make
// test-docker).
package docker_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
)

func oneShot(run string, cmd ...string) docker.OneShot {
	return docker.OneShot{Image: busybox, Cmd: cmd, Labels: map[string]string{"stackstead.test": run}}
}

func leftOver(t *testing.T, run string) int {
	t.Helper()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	list, err := c.ContainerList(context.Background(), client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", "stackstead.test="+run)})
	if err != nil {
		t.Fatal(err)
	}
	return len(list.Items)
}

func TestRunOnceStreamsStdinToStdout(t *testing.T) {
	d, _, run := setup(t)
	var out bytes.Buffer
	if _, err := d.RunOnce(context.Background(), oneShot(run, "cat"), strings.NewReader("hello restic"), &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "hello restic" {
		t.Fatalf("stdout = %q", out.String())
	}
	if n := leftOver(t, run); n != 0 {
		t.Fatalf("%d containers left behind", n)
	}
}

func TestRunOnceFilesReadOnlyAndNotInEnv(t *testing.T) {
	d, _, run := setup(t)
	o := oneShot(run, "sh", "-c", "stat -c %a /run/stackstead/password; cat /run/stackstead/password; echo; env")
	o.Files = map[string][]byte{"/run/stackstead/password": []byte("pw-9f3a")}
	var out bytes.Buffer
	if _, err := d.RunOnce(context.Background(), o, nil, &out); err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(out.String(), "\n")
	if lines[0] != "400" || lines[1] != "pw-9f3a" {
		t.Fatalf("output = %q", out.String())
	}
	if strings.Contains(strings.Join(lines[2:], "\n"), "pw-9f3a") {
		t.Fatal("the secret is in the environment")
	}
}

func TestRunOnceReadOnlyVolume(t *testing.T) {
	d, _, run := setup(t)
	vol := "ss-test-vol-" + run
	if err := d.EnsureVolume(context.Background(), vol, map[string]string{"stackstead.test": run}); err != nil {
		t.Fatal(err)
	}
	o := oneShot(run, "touch", "/data/x")
	o.Mounts = []docker.Mount{{Volume: vol, Target: "/data", ReadOnly: true}}
	_, err := d.RunOnce(context.Background(), o, nil, io.Discard)
	var ee *docker.ExitError
	if !errors.As(err, &ee) || ee.Code == 0 {
		t.Fatalf("err = %v, want an exit error", err)
	}
}

type brokenReader struct{ n int }

func (b *brokenReader) Read(p []byte) (int, error) {
	if b.n > 0 {
		b.n--
		return copy(p, "some bytes"), nil
	}
	return 0, errors.New("the dump failed")
}

func TestRunOnceBrokenStdinStops(t *testing.T) {
	d, _, run := setup(t)
	start := time.Now()
	_, err := d.RunOnce(context.Background(), oneShot(run, "sh", "-c", "cat > /dev/null; sleep 60"), &brokenReader{n: 2}, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "the dump failed") {
		t.Fatalf("err = %v, want the stdin error", err)
	}
	if time.Since(start) > 30*time.Second {
		t.Fatal("the container was not stopped")
	}
	if n := leftOver(t, run); n != 0 {
		t.Fatalf("%d containers left behind", n)
	}
}

// Not every kernel can weigh disk use; the container still runs without it.
func TestRunOnceDiskWeightFallsBack(t *testing.T) {
	d, _, run := setup(t)
	o := oneShot(run, "echo", "ran")
	o.BlkioWeight = 100
	var out bytes.Buffer
	if _, err := d.RunOnce(context.Background(), o, strings.NewReader("in"), &out); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(out.String()) != "ran" {
		t.Fatalf("stdout = %q", out.String())
	}
	if n := leftOver(t, run); n != 0 {
		t.Fatalf("%d containers left behind", n)
	}
}

// closedWriter takes n bytes, then fails, as a pipe whose reader stopped.
type closedWriter struct{ n int }

func (w *closedWriter) Write(p []byte) (int, error) {
	if w.n <= 0 {
		return 0, io.ErrClosedPipe
	}
	w.n -= len(p)
	return len(p), nil
}

// #1268: when whoever reads the output stops (pg_restore reading only a
// dump's table of contents), the container is stopped too, instead of
// hanging on a full output pipe until the job's time runs out.
func TestRunOnceStoppedReaderStops(t *testing.T) {
	d, _, run := setup(t)
	start := time.Now()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	_, err := d.RunOnce(ctx, oneShot(run, "sh", "-c", "yes 0123456789abcdef | head -c 200000000; sleep 60"), nil, &closedWriter{n: 1024})
	if err == nil || !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("err = %v, want the closed pipe", err)
	}
	if time.Since(start) > 30*time.Second {
		t.Fatal("the container was not stopped")
	}
	if n := leftOver(t, run); n != 0 {
		t.Fatalf("%d containers left behind", n)
	}
}

// #1290: a one-off keeps nothing in Docker's log: a restore's restic dump
// prints the whole database, which would otherwise sit under /var/lib/docker
// (twice the disk, and a plain copy of the data) until the container goes.
func TestRunOnceKeepsNoDockerLog(t *testing.T) {
	d, _, run := setup(t)
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	seen := make(chan string, 1)
	go func() {
		for range 100 {
			list, _ := c.ContainerList(context.Background(), client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", "stackstead.test="+run)})
			if len(list.Items) > 0 {
				in, err := c.ContainerInspect(context.Background(), list.Items[0].ID, client.ContainerInspectOptions{})
				if err == nil && in.Container.HostConfig != nil {
					seen <- in.Container.HostConfig.LogConfig.Type
					return
				}
			}
			time.Sleep(50 * time.Millisecond)
		}
		seen <- "not seen"
	}()
	if _, err := d.RunOnce(context.Background(), oneShot(run, "sh", "-c", "echo secret-dump; sleep 3"), nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	if got := <-seen; got != "none" {
		t.Fatalf("log driver = %q, want none", got)
	}
}

// #1290: a one-off whose time runs out ends then, even when it prints
// nothing more (a restic stalled on its storage).
func TestRunOnceEndsWhenItsTimeRunsOut(t *testing.T) {
	d, _, run := setup(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	var out bytes.Buffer
	_, err := d.RunOnce(ctx, oneShot(run, "sh", "-c", "echo started; sleep 600"), nil, &out)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want its time ran out", err)
	}
	if !strings.Contains(out.String(), "started") {
		t.Fatalf("output = %q: it ran out of time before it was running, so the stalled stream was not tested", out.String())
	}
	if time.Since(start) > 30*time.Second {
		t.Fatalf("it ended after %s, its time was 3s", time.Since(start))
	}
	if n := leftOver(t, run); n != 0 {
		t.Fatalf("%d containers left behind", n)
	}
}

// A job killed for memory at its cap says so (#306), from Docker's
// OOMKilled while the container is still there.
func TestRunOnceOutOfMemorySaysItsCap(t *testing.T) {
	d, _, run := setup(t)
	o := oneShot(run, "awk", `BEGIN { s = "x"; while (1) s = s s }`)
	o.Memory = 32 << 20
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	_, err := d.RunOnce(ctx, o, nil, nil)
	var ee *docker.ExitError
	if !errors.As(err, &ee) || !ee.OutOfMemory {
		t.Fatalf("err = %v, want out of memory", err)
	}
	if got := docker.OutOfMemoryAs(err, "The backup"); got != "The backup ran out of memory at its 32 MB cap." {
		t.Fatalf("words = %q", got)
	}
	if n := leftOver(t, run); n != 0 {
		t.Fatalf("%d containers left behind", n)
	}
}

// #1685: a one-off container that mounts a volume which does not exist yet
// (a backup of an app before its first deploy) must not leave Docker to make
// it: Docker makes it without Stackstead's label, and the app's first deploy
// then refuses it ("not created by Stackstead").
func TestRunOnceMissingVolumeIsMadeManaged(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	vol := "ss-test-missing-" + run
	t.Cleanup(func() {
		c, err := client.New(client.FromEnv)
		if err != nil {
			return
		}
		defer func() { _ = c.Close() }()
		_, _ = c.VolumeRemove(context.Background(), vol, client.VolumeRemoveOptions{Force: true})
	})
	o := oneShot(run, "ls", "/data")
	o.Mounts = []docker.Mount{{Volume: vol, Target: "/data", ReadOnly: true}}
	if _, err := d.RunOnce(ctx, o, nil, io.Discard); err != nil {
		t.Fatal(err)
	}
	if err := d.EnsureVolume(ctx, vol, nil); err != nil {
		t.Fatalf("the deploy refused the volume a one-off had made: %v", err)
	}
}
