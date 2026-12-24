// Integration tests for the Docker driver. They need a Docker Engine and a
// Linux host, because health checks reach containers at their network
// addresses. CI runs them on GitHub's Ubuntu runners; locally, run
// `make test-docker`, which runs them inside a Linux container.
package docker_test

import (
	"archive/tar"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const (
	whoami  = "traefik/whoami:v1.11"
	busybox = "busybox:1.37"
)

// setup returns a driver, a test network and a label value that marks
// everything this test creates, removed again when the test ends.
func setup(t *testing.T) (*docker.Driver, string, string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("Docker driver tests run on Linux (use make test-docker)")
	}
	ctx := context.Background()
	d, err := docker.New()
	if err != nil {
		t.Skip("Docker is not available:", err)
	}
	if err := d.Ping(ctx); err != nil {
		t.Skip("Docker is not available:", err)
	}
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	run := hex.EncodeToString(b)
	netName := "ss-test-" + run
	if err := d.EnsureNetwork(ctx, netName, map[string]string{"stackstead.test": run}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cleanup(run, netName) })
	for _, img := range []string{whoami, busybox} {
		if err := d.Pull(ctx, img, nil); err != nil {
			t.Fatal(err)
		}
	}
	return d, netName, run
}

func cleanup(run, netName string) {
	ctx := context.Background()
	c, err := client.New(client.FromEnv)
	if err != nil {
		return
	}
	defer func() { _ = c.Close() }()
	list, _ := c.ContainerList(ctx, client.ContainerListOptions{All: true, Filters: client.Filters{}.Add("label", "stackstead.test="+run)})
	for _, s := range list.Items {
		_, _ = c.ContainerRemove(ctx, s.ID, client.ContainerRemoveOptions{Force: true, RemoveVolumes: true})
	}
	_, _ = c.NetworkRemove(ctx, netName, client.NetworkRemoveOptions{})
}

func service(id, image, netName, run string) proto.DesiredService {
	return proto.DesiredService{
		ID: id, Name: id, Image: image, Network: netName, Replicas: 1,
		Labels: map[string]string{"stackstead.test": run},
	}
}

func TestDriver_StartHealthStop_HTTP(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	s := service("svc-http-"+run, whoami, netName, run)
	s.Health = proto.HealthCheck{Kind: "http", Path: "/", Port: 80}
	id, err := d.Start(ctx, s, "ss-test-http-"+run)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Health(ctx, id, s.Health, 30*time.Second); err != nil {
		t.Fatalf("health: %v", err)
	}
	list, err := d.List(ctx, s.ID)
	if err != nil || len(list) != 1 || list[0].State != "running" || list[0].Name != "ss-test-http-"+run {
		t.Fatalf("List = %+v, %v", list, err)
	}
	if err := d.Stop(ctx, id, 5*time.Second); err != nil {
		t.Fatal(err)
	}
	if err := d.Remove(ctx, id); err != nil {
		t.Fatal(err)
	}
	if list, _ := d.List(ctx, s.ID); len(list) != 0 {
		t.Fatalf("after remove, List = %+v", list)
	}
}

func TestDriver_HealthFailsWithinTimeout(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	s := service("svc-port-"+run, whoami, netName, run)
	id, err := d.Start(ctx, s, "ss-test-port-"+run)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = d.Health(ctx, id, proto.HealthCheck{Kind: "tcp", Port: 9999}, 3*time.Second)
	if err == nil || !strings.Contains(err.Error(), "9999") {
		t.Fatalf("health error = %v, want one naming port 9999", err)
	}
	if took := time.Since(start); took > 10*time.Second {
		t.Fatalf("health took %s with a 3 s timeout", took)
	}
	// A copy that stops is reported at once, with its exit code.
	s2 := service("svc-exit-"+run, busybox, netName, run)
	s2.Command = []string{"sh", "-c", "exit 4"}
	id2, err := d.Start(ctx, s2, "ss-test-exit-"+run)
	if err != nil {
		t.Fatal(err)
	}
	err = d.Health(ctx, id2, proto.HealthCheck{Kind: "stays-up"}, time.Minute)
	if err == nil || !strings.Contains(err.Error(), "exit code 4") {
		t.Fatalf("health of an exiting copy = %v", err)
	}
}

func TestDriver_StopRespectsGrace(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	// A copy that finishes its work on SIGTERM stops cleanly, well before its grace period.
	polite := service("svc-polite-"+run, busybox, netName, run)
	polite.Command = []string{"sh", "-c", `trap 'exit 0' TERM; while true; do sleep 0.1; done`}
	id, err := d.Start(ctx, polite, "ss-test-polite-"+run)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	start := time.Now()
	if err := d.Stop(ctx, id, 20*time.Second); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("polite copy took %s to stop", took)
	}
	c, _ := client.New(client.FromEnv)
	defer func() { _ = c.Close() }()
	in, _ := c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if in.Container.State.ExitCode != 0 {
		t.Fatalf("polite copy exit code = %d, want 0 (it was killed)", in.Container.State.ExitCode)
	}
	// A copy that ignores SIGTERM is killed when the grace period ends, not before.
	stubborn := service("svc-stubborn-"+run, busybox, netName, run)
	stubborn.Command = []string{"sh", "-c", `trap '' TERM; while true; do sleep 0.1; done`}
	id2, err := d.Start(ctx, stubborn, "ss-test-stubborn-"+run)
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	start = time.Now()
	if err := d.Stop(ctx, id2, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	if took := time.Since(start); took < 2*time.Second || took > 10*time.Second {
		t.Fatalf("stubborn copy stopped after %s, want about 2 s", took)
	}
}

func TestDriver_ExecReturnsOutputAndExitCode(t *testing.T) {
	d, netName, run := setup(t)
	s := service("svc-exec-"+run, busybox, netName, run)
	s.Env = map[string]string{"FOO": "bar"}
	out, code, err := d.Exec(context.Background(), busybox, s, []string{"sh", "-c", "echo hi $FOO; echo oops >&2; exit 3"}, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// Both streams are in the output. Docker reads stdout and stderr through
	// separate pipes, so their order relative to each other is not fixed.
	if code != 3 || len(out) != len("hi bar\noops\n") || !strings.Contains(out, "hi bar\n") || !strings.Contains(out, "oops\n") {
		t.Fatalf("Exec = %q, %d", out, code)
	}
	// The one-off copy is gone afterwards.
	if list, _ := d.List(context.Background(), s.ID); len(list) != 0 {
		t.Fatalf("one-off copy left behind: %+v", list)
	}
	_, _, err = d.Exec(context.Background(), busybox, s, []string{"sleep", "30"}, time.Second)
	if err == nil || !strings.Contains(err.Error(), "did not finish within 1s") {
		t.Fatalf("Exec past its timeout = %v", err)
	}
}

func TestDriver_NeverTouchesUnmanagedContainers(t *testing.T) {
	d, _, run := setup(t)
	ctx := context.Background()
	c, err := client.New(client.FromEnv)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	// Someone else's container, even one that copies our service label.
	res, err := c.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:   "ss-test-foreign-" + run,
		Config: &container.Config{Image: busybox, Cmd: []string{"sleep", "300"}, Labels: map[string]string{"stackstead.test": run, "stackstead.service": "svc-foreign"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.ContainerStart(ctx, res.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatal(err)
	}
	if err := d.Stop(ctx, res.ID, time.Second); !errors.Is(err, docker.ErrNotManaged) {
		t.Fatalf("Stop on a foreign container = %v, want ErrNotManaged", err)
	}
	if err := d.Remove(ctx, res.ID); !errors.Is(err, docker.ErrNotManaged) {
		t.Fatalf("Remove on a foreign container = %v, want ErrNotManaged", err)
	}
	if list, _ := d.List(ctx, "svc-foreign"); len(list) != 0 {
		t.Fatalf("List shows a foreign container: %+v", list)
	}
	in, err := c.ContainerInspect(ctx, res.ID, client.ContainerInspectOptions{})
	if err != nil || !in.Container.State.Running {
		t.Fatalf("foreign container was touched: %+v %v", in.Container.State, err)
	}
	// A network of the same name that Stackstead did not create is refused, not reused.
	foreign := "ss-test-foreignnet-" + run
	if _, err := c.NetworkCreate(ctx, foreign, client.NetworkCreateOptions{Labels: map[string]string{"stackstead.test": run}}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = c.NetworkRemove(context.Background(), foreign, client.NetworkRemoveOptions{}) })
	if err := d.EnsureNetwork(ctx, foreign, nil); !errors.Is(err, docker.ErrNotManaged) {
		t.Fatalf("EnsureNetwork on a foreign network = %v, want ErrNotManaged", err)
	}
}

func TestDriver_FilesMountedNotInEnv(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	s := service("svc-files-"+run, busybox, netName, run)
	s.Command = []string{"sleep", "300"}
	s.Env = map[string]string{"KEY_FILE": "/run/secrets/key"}
	s.Files = []proto.File{{Path: "/run/secrets/key", Content: []byte("s3cret-value"), Mode: 0o400}}
	id, err := d.Start(ctx, s, "ss-test-files-"+run)
	if err != nil {
		t.Fatal(err)
	}
	c, _ := client.New(client.FromEnv)
	defer func() { _ = c.Close() }()
	got, err := c.CopyFromContainer(ctx, id, client.CopyFromContainerOptions{SourcePath: "/run/secrets/key"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = got.Content.Close() }()
	tr := tar.NewReader(got.Content)
	h, err := tr.Next()
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(tr)
	if string(body) != "s3cret-value" || h.Mode&0o777 != 0o400 {
		t.Fatalf("file = %q mode %o", body, h.Mode)
	}
	in, _ := c.ContainerInspect(ctx, id, client.ContainerInspectOptions{})
	if slices.ContainsFunc(in.Container.Config.Env, func(e string) bool { return strings.Contains(e, "s3cret") }) {
		t.Fatalf("secret file content is in the environment: %v", in.Container.Config.Env)
	}
}

func TestDriver_UsageAndLogs(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	s := service("svc-logs-"+run, busybox, netName, run)
	s.Command = []string{"sh", "-c", "echo first; echo second >&2; sleep 300"}
	id, err := d.Start(ctx, s, "ss-test-logs-"+run)
	if err != nil {
		t.Fatal(err)
	}
	lctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	lines, err := d.Logs(lctx, id, time.Time{}, true)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]string{}
	for l := range lines {
		seen[l.Text] = l.Stream
		if l.At.IsZero() || l.Container != "ss-test-logs-"+run {
			t.Fatalf("line without time or container: %+v", l)
		}
		if len(seen) == 2 {
			break
		}
	}
	if seen["first"] != "stdout" || seen["second"] != "stderr" {
		t.Fatalf("log lines = %v", seen)
	}
	_, mem, err := d.Usage(ctx, id)
	if err != nil || mem <= 0 {
		t.Fatalf("Usage = %d, %v", mem, err)
	}
}

// A health path is always requested from the copy itself: text in the path
// cannot point the request at another host (issue #84).
func TestDriver_HealthPathCannotChangeHost(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	s := service("svc-hpath-"+run, whoami, netName, run)
	id, err := d.Start(ctx, s, "ss-test-hpath-"+run)
	if err != nil {
		t.Fatal(err)
	}
	// "@127.0.0.1:9/" would make 127.0.0.1:9 the host if glued onto "http://ip:80".
	// Nothing listens on port 9, so passing proves the copy itself was asked.
	if err := d.Health(ctx, id, proto.HealthCheck{Kind: "http", Port: 80, Path: "@127.0.0.1:9/"}, 20*time.Second); err != nil {
		t.Fatalf("health with a tricky path = %v", err)
	}
}

// Upstream lookup trusts Stackstead's own container names, not network
// aliases a service can copy (issue #85).
func TestDriver_ResolveIgnoresCopiedAliases(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	real := service("svc-real-"+run, whoami, netName, run)
	alias := proto.UpstreamAlias(real)
	real.Aliases = []string{alias} // as the helper starts every copy
	realID, err := d.Start(ctx, real, alias+"-1")
	if err != nil {
		t.Fatal(err)
	}
	c, _ := client.New(client.FromEnv)
	defer func() { _ = c.Close() }()
	in, _ := c.ContainerInspect(ctx, realID, client.ContainerInspectOptions{})
	realIP := in.Container.NetworkSettings.Networks[netName].IPAddress.String()
	impostor := service("svc-impostor-"+run, whoami, netName, run)
	impostor.Aliases = []string{alias} // claims the other service's alias
	if _, err := d.Start(ctx, impostor, "ss-test-impostor-"+run); err != nil {
		t.Fatal(err)
	}
	ips, err := d.Resolve(ctx, alias)
	if err != nil || len(ips) != 1 || ips[0] != realIP {
		t.Fatalf("Resolve = %v %v, want only the real copy %s", ips, err, realIP)
	}
}

func TestDriver_ListeningPorts(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	id, err := d.Start(ctx, service("svc-listen-"+run, whoami, netName, run), "ss-test-listen-"+run)
	if err != nil {
		t.Fatal(err)
	}
	var ports []int
	for range 50 {
		if ports, err = d.Listening(ctx, id); err == nil && slices.Contains(ports, 80) {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatalf("Listening = %v %v, want 80", ports, err)
}
