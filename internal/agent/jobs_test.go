// Tests for deploy steps on the helper: start, health (with the port the app
// really listens on), release, one-copy services, and the two kinds of stop.
package agent_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func job(kind proto.JobKind, s proto.DesiredService, old ...string) proto.Job {
	return proto.Job{ID: "j-" + string(kind), Kind: kind, Service: s, Old: old, Timeout: time.Minute}
}

func TestJobs_StartNamesCopiesAndHoldsTheService(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "web:v1", 2)
	_ = r.Apply(ctx, desired(1, v1))
	v2 := svc("aaaaaaaa-0000", "web:v2", 2)
	res := r.RunJob(ctx, job(proto.JobStart, v2))
	want := []string{proto.ContainerName(v2, 1), proto.ContainerName(v2, 2)}
	if !res.OK || !slices.Equal(res.Containers, want) {
		t.Fatalf("start = %+v, want copies %v", res, want)
	}
	// Until the switch, healing leaves both versions running.
	_ = r.Heal(ctx)
	if got := f.names(v1.ID); len(got) != 4 {
		t.Fatalf("during the deploy, copies = %v", got)
	}
}

func TestJobs_WrongPortMessageNamesListeningPort(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("did not answer on port 3000 at / within 5m0s")
	f.listening = []int{8080}
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "booking-api:v2", 1)
	s.Name = "booking-api"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 5 * time.Minute}
	// Up for minutes without a restart: its port can be trusted.
	f.containers[proto.ContainerName(s, 1)] = &proto.ContainerState{Name: proto.ContainerName(s, 1), ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-5 * time.Minute)}
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, proto.ContainerName(s, 1)))
	want := "booking-api did not answer on port 3000 within 5 min. It listens on 8080: set the port to 8080."
	if res.OK || res.Message != want {
		t.Fatalf("health = %+v\nwant message %q", res, want)
	}
}

// A part that crashes while starting, restarting again and again, may open a
// short-lived port (a migration tool's). That port is not suggested, and the
// app's own last line is quoted (#1058).
func TestJobs_CrashingCopyGetsNoPortSuggestionAndItsErrorFirst(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("did not answer on port 3000 at / within 5m0s")
	f.listening = []int{43755}
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "telema:v2", 1)
	s.Name = "web"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 5 * time.Minute}
	name := proto.ContainerName(s, 1)
	f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-5 * time.Minute), Restarts: 7}
	f.said = map[string][]string{name: {"Prisma schema loaded", "Error: P1000: Authentication failed against database server", ""}}
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
	// It ran out the wait, restarting: the wait and the numbers stay (#1173).
	want := `web did not answer on port 3000 at / within 5 min, so Stackstead stopped it. It restarted 7 times while it waited. Its last line was "Error: P1000: Authentication failed against database server".`
	if res.OK || res.Message != want {
		t.Fatalf("health = %+v\nwant message %q", res, want)
	}
	if strings.Contains(res.Message, "43755") || !strings.Contains(res.Output, "Prisma schema loaded") {
		t.Fatalf("message %q output %q", res.Message, res.Output)
	}
}

func TestJobs_FailedHealthCheckReturnsTheCopysOwnOutput(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("the copy stopped (exit code 1) before it was ready")
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "telema:v2", 1)
	s.Name = "telema"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: time.Minute}
	name := proto.ContainerName(s, 1)
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
	if res.OK || !strings.Contains(res.Output, "hello from "+name) {
		t.Fatalf("health = %+v, want the copy's own output in Output", res)
	}
}

func TestJobs_ReleaseOutputReturned(t *testing.T) {
	f := newFakeDocker()
	f.execOut, f.execCode = "Migrating: 2026_11_06_add_email\nSQLSTATE[42701]: column already exists\n", 1
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "app:v2", 1)
	s.Command = []string{"php", "artisan", "migrate", "--force"}
	res := r.RunJob(context.Background(), job(proto.JobRelease, s))
	if res.OK || !strings.Contains(res.Output, "column already exists") || !strings.HasPrefix(res.Message, "The release step exited with code 1. The new version did not start") {
		t.Fatalf("release = %+v", res)
	}
}

// #1842: an app's first deploy from GitHub can reach the release step before
// anything has started on the environment's network, so the step makes the
// network itself, before its container is made; a host network has none.
func TestJobs_ReleaseMakesTheNetworkFirst(t *testing.T) {
	for _, tc := range []struct {
		network string
		made    bool
	}{{"ss-env-fe89679728de", true}, {"", false}, {"host", false}} {
		f := newFakeDocker()
		r := newReconciler(t, f, t.TempDir())
		s := svc("aaaaaaaa-0000", "app:v2", 1)
		s.Network = tc.network
		s.Command = []string{"npx", "prisma", "migrate", "deploy"}
		if res := r.RunJob(context.Background(), job(proto.JobRelease, s)); !res.OK {
			t.Fatalf("network %q: release = %+v", tc.network, res)
		}
		var net, exec = -1, -1
		for i, c := range f.calls {
			switch {
			case c == "network "+tc.network:
				net = i
			case strings.HasPrefix(c, "exec"):
				exec = i
			}
		}
		if tc.made && (net < 0 || exec >= 0 && net > exec) {
			t.Fatalf("network %q: calls = %v, want the network made before the step runs", tc.network, f.calls)
		}
		if !tc.made && net >= 0 {
			t.Fatalf("network %q: calls = %v, want no network made", tc.network, f.calls)
		}
	}
}

func TestJobs_OneCopyAtATime(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "sqlite-app:v1", 1)
	v1.OneCopyAtATime = true
	_ = r.Apply(ctx, desired(1, v1))
	v2 := v1
	v2.Image = "sqlite-app:v2"
	if res := r.RunJob(ctx, job(proto.JobStart, v2)); !res.OK {
		t.Fatalf("start = %+v", res)
	}
	if f.maxRunning[v1.ID] != 1 || !slices.Equal(f.names(v1.ID), []string{proto.ContainerName(v2, 1)}) {
		t.Fatalf("most at once %d, copies %v", f.maxRunning[v1.ID], f.names(v1.ID))
	}
}

func TestJobs_StopCleanupVersusRetire(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "web:v1", 1)
	_ = r.Apply(ctx, desired(1, v1))
	v2 := svc("aaaaaaaa-0000", "web:v2", 1)
	started := r.RunJob(ctx, job(proto.JobStart, v2)).Containers
	// After a failed health check: only the new copies go, the current version stays.
	if res := r.RunJob(ctx, job(proto.JobStop, v2, started...)); !res.OK {
		t.Fatalf("cleanup stop = %+v", res)
	}
	if got := f.names(v1.ID); !slices.Equal(got, []string{proto.ContainerName(v1, 1)}) {
		t.Fatalf("after cleanup, copies = %v", got)
	}
	// After a switch: every copy of an older version goes, even ones the brain did not list.
	r.RunJob(ctx, job(proto.JobStart, v2))
	if res := r.RunJob(ctx, job(proto.JobStop, v2)); !res.OK {
		t.Fatalf("retire stop = %+v", res)
	}
	if got := f.names(v1.ID); !slices.Equal(got, []string{proto.ContainerName(v2, 1)}) {
		t.Fatalf("after retiring, copies = %v", got)
	}
}

// The stop after a switch waits until the helper has applied the desired
// state that moves the routes (AfterRevision): stopping old copies before the
// web proxy points at the new ones drops requests (found in the Phase 2
// acceptance run: one failed request in most deploys).
func TestJobs_StopWaitsForTheSwitch(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "web:v1", 1)
	_ = r.Apply(ctx, desired(1, v1))
	v2 := svc("aaaaaaaa-0000", "web:v2", 1)
	r.RunJob(ctx, job(proto.JobStart, v2))
	stopped := make(chan proto.JobResult, 1)
	go func() {
		j := job(proto.JobStop, v2)
		j.AfterRevision = 2
		stopped <- r.RunJob(ctx, j)
	}()
	time.Sleep(300 * time.Millisecond)
	f.mu.Lock()
	early := slices.Contains(f.calls, "stop "+proto.ContainerName(v1, 1))
	f.mu.Unlock()
	if early {
		t.Fatal("the old copy was stopped before the switch was applied")
	}
	if err := r.Apply(ctx, desired(2, v2)); err != nil {
		t.Fatal(err)
	}
	select {
	case res := <-stopped:
		if !res.OK {
			t.Fatalf("stop = %+v", res)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stop did not go ahead once the switch was applied")
	}
	if got := f.names(v1.ID); !slices.Equal(got, []string{proto.ContainerName(v2, 1)}) {
		t.Fatalf("copies = %v", got)
	}
}

// A push that does not switch the service (another service's deploy, a new
// domain, a resend) keeps the deploy's hold, so the new copies being checked
// stay. Only the switch to the held version ends the hold (#132).
func TestJobs_UnrelatedPushKeepsTheDeploysCopies(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	v1 := svc("aaaaaaaa-0000", "web:v1", 1)
	other := svc("bbbbbbbb-0000", "api:v1", 1)
	_ = r.Apply(ctx, desired(1, v1, other))
	v2 := svc("aaaaaaaa-0000", "web:v2", 1)
	if res := r.RunJob(ctx, job(proto.JobStart, v2)); !res.OK {
		t.Fatalf("start = %+v", res)
	}
	// Something else changes while v2 is health-checked: web is still v1.
	other2 := svc("bbbbbbbb-0000", "api:v2", 1)
	_ = r.Apply(ctx, desired(2, v1, other2))
	if got := f.names(v1.ID); !slices.Contains(got, proto.ContainerName(v2, 1)) {
		t.Fatalf("an unrelated push removed the deploy's new copy: %v", got)
	}
	// The switch ends the hold, and the old version retires.
	_ = r.Apply(ctx, desired(3, v2, other2))
	if got := f.names(v1.ID); !slices.Equal(got, []string{proto.ContainerName(v2, 1)}) {
		t.Fatalf("after the switch, copies = %v", got)
	}
}

// A copy that stays up and never answers is stopped; the failure says so with
// the wait and the copy's last line, and a migration at start points to the
// Release command (#1159).
func TestJobs_NeverAnsweringCopySaysWhyItWasStopped(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("did not answer on port 3000 at / within 5m0s")
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "telema:v2", 1)
	s.Name = "web"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 5 * time.Minute}
	name := proto.ContainerName(s, 1)
	f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-5 * time.Minute)}
	f.said = map[string][]string{name: {"[telema] entrypoint: web path", "[telema] Running prisma migrate deploy"}}
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
	for _, want := range []string{
		"web did not answer on port 3000 at / within 5 min",
		"Stackstead stopped it while it was still running",
		`Its last line was "[telema] Running prisma migrate deploy"`,
		"Release command (Settings, Deploy behaviour)",
	} {
		if res.OK || !strings.Contains(res.Message, want) {
			t.Fatalf("message %q lacks %q", res.Message, want)
		}
	}
}

func TestJobs_NeverAnsweringCopyWithoutMigrationGetsNoReleaseHint(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("did not answer on port 3000 at / within 5m0s")
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "api:v2", 1)
	s.Name = "api"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 5 * time.Minute}
	name := proto.ContainerName(s, 1)
	f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-5 * time.Minute)}
	f.said = map[string][]string{name: {"warming caches"}}
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
	if res.OK || !strings.Contains(res.Message, `Its last line was "warming caches"`) || strings.Contains(res.Message, "Release command") {
		t.Fatalf("message %q", res.Message)
	}
}

// With a health wait under 30 s, a wrong-port app that stayed up the whole wait
// still gets the port hint (#1145).
func TestJobs_ShortHealthWaitStillTrustsAStayingCopy(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("did not answer on port 3000 at / within 10s")
	f.listening = []int{8080}
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "booking-api:v2", 1)
	s.Name = "booking-api"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 10 * time.Second}
	name := proto.ContainerName(s, 1)
	f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-11 * time.Second)}
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
	if res.OK || !strings.Contains(res.Message, "set the port to 8080") {
		t.Fatalf("message %q", res.Message)
	}
}

// #1173: the migration hint reads only the last few lines, and only wording
// of a migration still running. An app that logged "migrations complete"
// long before and then never answered gets no Release command hint.
func TestJobs_FinishedMigrationGetsNoReleaseHint(t *testing.T) {
	for _, said := range [][]string{
		{"Running migrations", "Migrations applied", "migrated 4 tables", "listening on 127.0.0.1:3000"},
		{"booting", "migrations complete", "server ready"},
		{"Running prisma migrate deploy", "All migrations have been successfully applied.", "a", "b", "c", "listening on 127.0.0.1:3000"},
		// #1173 review: the last lines say it started and also that it
		// finished, so it is not still running.
		{"booting", "Running migrations", "Migrations applied"},
		{"Applying migration 0042_orders", "done"},
		{"Running migrate up", "migrations complete"},
	} {
		f := newFakeDocker()
		f.healthErr = errors.New("did not answer on port 3000 at / within 5m0s")
		r := newReconciler(t, f, t.TempDir())
		s := svc("aaaaaaaa-0000", "api:v2", 1)
		s.Name = "api"
		s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 5 * time.Minute}
		name := proto.ContainerName(s, 1)
		f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-5 * time.Minute)}
		f.said = map[string][]string{name: said}
		res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
		if res.OK || strings.Contains(res.Message, "Release command") {
			t.Fatalf("output %q: message %q, want no Release command hint", said, res.Message)
		}
	}
	// Still running at the end: the hint stays.
	for _, last := range []string{"Applying migration 0041_users ... done\nApplying migration 0042_orders", "Applying migration 0042_orders", "Migrating: 2026_11_06_add_email", "INFO  [alembic.runtime.migration] Running upgrade abc -> def"} {
		f := newFakeDocker()
		f.healthErr = errors.New("did not answer on port 3000 at / within 5m0s")
		r := newReconciler(t, f, t.TempDir())
		s := svc("aaaaaaaa-0000", "api:v2", 1)
		s.Name = "api"
		s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 5 * time.Minute}
		name := proto.ContainerName(s, 1)
		f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-5 * time.Minute)}
		f.said = map[string][]string{name: append([]string{"booting"}, strings.Split(last, "\n")...)}
		res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
		if res.OK || !strings.Contains(res.Message, "Release command") {
			t.Fatalf("last line %q: message %q, want the Release command hint", last, res.Message)
		}
	}
}

// #1173: the last line is quoted without escape codes, and other letters
// show as themselves, not as \x1b[…] or \u….
func TestJobs_LastLineQuotedPlainly(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("did not answer on port 3000 at / within 5m0s")
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "api:v2", 1)
	s.Name = "api"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 5 * time.Minute}
	name := proto.ContainerName(s, 1)
	f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-5 * time.Minute)}
	f.said = map[string][]string{name: {"\x1b[32mServeur prêt\x1b[0m ✓"}}
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
	if want := `Its last line was "Serveur prêt ✓".`; !strings.Contains(res.Message, want) {
		t.Fatalf("message %q, want %q", res.Message, want)
	}
}

// #1173: a copy that timed out but restarted meanwhile is not told it
// "stopped while starting": it keeps the wait and the numbers.
func TestJobs_TimedOutRestartingCopyKeepsTheWait(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("did not answer on port 3000 at / within 5m0s")
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "api:v2", 1)
	s.Name = "api"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: 5 * time.Minute}
	name := proto.ContainerName(s, 1)
	f.containers[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running", StartedAt: time.Now().Add(-time.Minute), Restarts: 3}
	f.said = map[string][]string{name: {"out of memory, restarting"}}
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
	for _, want := range []string{"api did not answer on port 3000 at / within 5 min", "restarted 3 times", `"out of memory, restarting"`} {
		if res.OK || !strings.Contains(res.Message, want) {
			t.Fatalf("message %q lacks %q", res.Message, want)
		}
	}
	if strings.Contains(res.Message, "stopped while starting") || strings.Contains(res.Message, "while it was still running") {
		t.Fatalf("message %q", res.Message)
	}
}

// A copy that crashed (it exited before it was ready) is told it stopped
// while starting, with what the app last said, made plain.
func TestJobs_CrashedCopyStoppedWhileStarting(t *testing.T) {
	f := newFakeDocker()
	f.healthErr = errors.New("the copy stopped (exit code 1) before it was ready")
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "telema:v2", 1)
	s.Name = "web"
	s.Health = proto.HealthCheck{Kind: "http", Port: 3000, Path: "/", Timeout: time.Minute}
	name := proto.ContainerName(s, 1)
	f.said = map[string][]string{name: {"\x1b[31mError: P1000: Authentication failed\x1b[0m"}}
	res := r.RunJob(context.Background(), job(proto.JobHealth, s, name))
	if want := "web stopped while starting: Error: P1000: Authentication failed"; res.OK || res.Message != want {
		t.Fatalf("message %q, want %q", res.Message, want)
	}
}

// #1902: the release step mounts the app's volumes; Docker would make a
// missing one itself with no labels, and the start then refuses it. The step
// makes each volume first, labelled, so the start that follows succeeds.
func TestJobs_ReleaseMakesTheVolumesFirst(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	ctx := context.Background()
	s := svc("aaaaaaaa-0000", "app:v2", 1)
	s.Labels = map[string]string{"stackstead.service": s.ID}
	s.Command = []string{"php", "artisan", "migrate", "--force"}
	s.Volumes = []proto.Mount{{Volume: "ss-vol-ec80f514eedb-extensions", Path: "/app/extensions"}}
	if res := r.RunJob(ctx, job(proto.JobRelease, s)); !res.OK {
		t.Fatalf("release = %+v", res)
	}
	got := f.volumes["ss-vol-ec80f514eedb-extensions"]
	if got["stackstead.managed"] != "true" || got["stackstead.service"] != s.ID {
		t.Fatalf("volume labels = %v, want it made labelled by the release step", got)
	}
	if res := r.RunJob(ctx, job(proto.JobStart, s)); !res.OK {
		t.Fatalf("start after release = %+v", res)
	}
}

// A volume the release step cannot make stops it before anything runs.
func TestJobs_ReleaseStopsWhenAVolumeIsSomeoneElses(t *testing.T) {
	f := newFakeDocker()
	f.volumes = map[string]map[string]string{"data": {}}
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "app:v2", 1)
	s.Volumes = []proto.Mount{{Volume: "data", Path: "/data"}}
	res := r.RunJob(context.Background(), job(proto.JobRelease, s))
	if res.OK || !strings.HasPrefix(res.Message, "The release step did not start: ") || !strings.HasSuffix(res.Message, "Nothing was changed.") {
		t.Fatalf("release = %+v", res)
	}
	if f.countCalls("exec "+s.ID) != 0 {
		t.Fatal("the step ran on a volume it does not own")
	}
}

// #1976: a release step killed for memory says so, with its cap, and how to
// give it more; a step that failed does not claim it changed nothing, since
// what it ran before it stopped (a migration, say) stays.
func TestJobs_ReleaseStepSaysWhyItStopped(t *testing.T) {
	f := newFakeDocker()
	f.execOut, f.execCode = "Killed", 137
	f.execErr = &docker.ExitError{Code: 137, OutOfMemory: true, Memory: 512 << 20}
	r := newReconciler(t, f, t.TempDir())
	s := svc("aaaaaaaa-0000", "app:v2", 1)
	res := r.RunJob(context.Background(), job(proto.JobRelease, s))
	if res.OK || !strings.Contains(res.Message, "ran out of memory at its 512 MB cap") || !strings.Contains(res.Message, "memory limit") || res.Output != "Killed" {
		t.Fatalf("killed for memory: %+v", res)
	}

	f.execErr, f.execCode = nil, 1
	res = r.RunJob(context.Background(), job(proto.JobRelease, s))
	if res.OK || strings.Contains(res.Message, "Nothing was changed") || !strings.Contains(res.Message, "exited with code 1") {
		t.Fatalf("exited with 1: %+v", res)
	}
}
