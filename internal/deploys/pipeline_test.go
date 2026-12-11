// Tests for the pipeline of a deploy from Git: builds side by side, the
// wait for GitHub checks (a failure stops it, an owner can go live without
// it), retry with the images already built, GitHub access going away
// mid-flight, and what goes back to GitHub never failing a deploy.
package deploys_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// live makes web run v1 from its registry, as if deployed before.
func (g *gitFixture) live(t *testing.T) {
	t.Helper()
	if _, err := g.pool.Exec(context.Background(), `update services set live_image = image, live_tag = tag, live_settings = settings, status = 'running' where id = $1`, g.web); err != nil {
		t.Fatal(err)
	}
}

func (g *gitFixture) steps(t *testing.T, dep uuid.UUID) []deploys.Step {
	t.Helper()
	list, err := g.e.Steps().List(context.Background(), dep)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func (g *gitFixture) stepState(dep uuid.UUID, key string) deploys.StepState {
	st, _ := g.e.Steps().State(context.Background(), dep, key)
	return st
}

func (f *fixture) try(a actions.Actor, name string, in any) error {
	raw, _ := json.Marshal(in)
	_, err := f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: f.ws, Input: raw})
	return err
}

func (h *fakeHelper) setFail(kind proto.JobKind, msg string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if msg == "" {
		delete(h.fail, kind)
		return
	}
	h.fail[kind] = msg
}

var owner = actions.Actor{Kind: actions.ActorPerson, Label: "owner@example.com", Role: tenancy.RoleOwner}

func TestPipeline_BuildsSideBySideWithinSlots(t *testing.T) {
	g := setupGit(t)
	api := g.service(t, g.env, "api")
	g.fromGit(t, api, nil)
	// Its own target: the same Dockerfile and commit would be one build (#729).
	if _, err := g.pool.Exec(context.Background(), `update services set source = jsonb_set(source, '{git,target}', '"api"') where id = $1`, api); err != nil {
		t.Fatal(err)
	}
	g.group(t, nil, g.web, api)
	gate := make(chan struct{})
	g.h.gate[proto.JobBuild] = gate

	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %v", ids)
	}
	// Both builds go to the server at once; the server runs them as its
	// build slots allow, and each step waits until its build starts.
	eventually(t, "both builds to be sent before either finished", func() bool { return g.h.count(proto.JobBuild) == 2 })
	for _, s := range []uuid.UUID{g.web, api} {
		if st := g.stepState(ids[0], "build:"+s.String()); st != deploys.StepWaiting {
			t.Fatalf("build step of %s = %s while the server has not started it, want waiting", s, st)
		}
	}
	close(gate)
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}

	for _, j := range g.h.jobsOf(proto.JobBuild) {
		b := j.Build
		if b == nil || b.Commit != commit('a') || b.Token != "ghs_read:harbourpine/booking" || b.RepoURL != g.gh.srv.URL+"/harbourpine/booking.git" ||
			!strings.HasPrefix(b.Tag, "stackstead/") || !strings.Contains(b.Tag, "-aaaaaaa-d") || strings.Contains(b.Tag, "latest") || b.Dockerfile != "Dockerfile" || !strings.HasPrefix(b.StepKey, "build:") || j.Timeout <= 0 {
			t.Fatalf("build job %+v (%+v)", j, b)
		}
	}
	// The tag is the plan's: short ids of the service, the environment and
	// the deployment around the commit.
	want := "stackstead/" + proto.ShortID(g.web.String(), 8) + ":" + proto.ShortID(g.env.String(), 8) + "-aaaaaaa-d" + proto.ShortID(ids[0].String(), 8)
	if !slices.ContainsFunc(g.h.jobsOf(proto.JobBuild), func(j proto.Job) bool { return j.Build.Tag == want }) {
		t.Fatalf("no build tagged %s", want)
	}
	// Built images are on the server already: nothing is downloaded.
	if n := g.h.count(proto.JobPull); n != 0 {
		t.Fatalf("%d downloads of built images", n)
	}
	var rest []string
	builds := 0
	for _, s := range g.steps(t, ids[0]) {
		if s.State != deploys.StepSucceeded {
			t.Fatalf("step %s = %s (%s)", s.Key, s.State, s.Message)
		}
		if strings.HasPrefix(s.Key, "build:") {
			builds++
			continue
		}
		rest = append(rest, s.Key)
	}
	starts := []string{"start:" + g.web.String(), "start:" + api.String()}
	slices.Sort(starts)
	if len(rest) == 6 {
		slices.Sort(rest[2:4]) // the services start in the deploy's order
	}
	if want := append([]string{"checks", "start"}, append(starts, "switch", "stop")...); builds != 2 || !slices.Equal(rest, want) {
		t.Fatalf("steps: %d builds then %v, want 2 then %v", builds, rest, want)
	}
	if des := g.h.lastDesired(); !strings.HasPrefix(des.Services[0].Image, "stackstead/") {
		t.Fatalf("the server runs %s", des.Services[0].Image)
	}
}

func TestPipeline_DeployLogSaysABuildIsUnderWay(t *testing.T) {
	g := setupGit(t)
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	if !strings.Contains(d.Log, "Building web from aaaaaaa") || !strings.Contains(d.Log, "Its progress is in the Build step") || !strings.Contains(d.Log, "Built web in ") {
		t.Fatalf("the deploy log says nothing of the build: %q", d.Log)
	}
}

func TestPipeline_FailedCheckStopsNothingChanges(t *testing.T) {
	g := setupGit(t)
	g.live(t)
	g.gh.set(func() {
		g.gh.runs[commit('a')] = []github.CheckRun{
			{Name: "lint", Status: "completed", Conclusion: "failure", HTMLURL: "https://github.com/harbourpine/booking/runs/77"},
			{Name: "tests", Status: "in_progress"},
		}
	})
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusFailed || d.FailedStep != "checks" || !strings.Contains(d.Reason, "lint") || !strings.Contains(d.Reason, "https://github.com/harbourpine/booking/runs/77") {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	if got := g.h.kinds(); !slices.Equal(got, []string{"build"}) {
		t.Fatalf("steps sent to the server: %v, want only the build", got)
	}
	if s := g.svc(t); s.LiveImage != "ghcr.io/org/web" || s.LiveTag != "v1" {
		t.Fatalf("web runs %s:%s after a failed check", s.LiveImage, s.LiveTag)
	}
	// Each GitHub check is a step of its own under checks.
	if st := g.stepState(ids[0], "checks:lint"); st != deploys.StepFailed {
		t.Fatalf("checks:lint = %s, want failed", st)
	}
	if st := g.stepState(ids[0], "checks:tests"); st != deploys.StepCancelled {
		t.Fatalf("checks:tests = %s, want cancelled (no longer waited on)", st)
	}
	g.gh.mu.Lock()
	defer g.gh.mu.Unlock()
	last := g.gh.updated[len(g.gh.updated)-1]
	if last["conclusion"] != "failure" {
		t.Fatalf("the check on GitHub ended %v", last)
	}
}

func TestPipeline_GoLiveWithoutWaitingAndCancel(t *testing.T) {
	g := setupGit(t)
	g.gh.set(func() {
		g.gh.runs[commit('a')] = []github.CheckRun{{Name: "tests", Status: "in_progress"}}
		g.gh.runs[commit('b')] = []github.CheckRun{{Name: "tests", Status: "in_progress"}}
	})
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	eventually(t, "the wait for checks", func() bool { return g.stepState(ids[0], "checks") == deploys.StepRunning })
	if err := g.try(dev, "deploy.skip_checks", map[string]any{"deploymentId": ids[0]}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer going live without waiting: %v", err)
	}
	g.must(t, owner, "deploy.skip_checks", map[string]any{"deploymentId": ids[0]})
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	if st := g.stepState(ids[0], "checks"); st != deploys.StepSkipped {
		t.Fatalf("checks step = %s, want skipped", st)
	}
	var n int
	_ = g.pool.QueryRow(context.Background(), `select count(*) from activity where summary = 'Went live without waiting for GitHub checks on aaaaaaa'`).Scan(&n)
	if n != 1 {
		t.Fatal("going live without waiting is not in Activity")
	}

	// Cancelled while it waits: nothing starts.
	starts := g.h.count(proto.JobStart)
	more, _ := g.onPush(t, "d-2", push(commit('b')))
	eventually(t, "the second wait for checks", func() bool { return g.stepState(more[0], "checks") == deploys.StepRunning })
	g.must(t, dev, "deploy.cancel", map[string]any{"deploymentId": more[0]})
	if d := g.wait(t, more[0]); d.Status != deploys.StatusCancelled {
		t.Fatalf("cancelled deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	if g.h.count(proto.JobStart) != starts {
		t.Fatal("a cancelled deployment started copies")
	}
	if err := g.try(dev, "deploy.cancel", map[string]any{"deploymentId": ids[0]}); err == nil {
		t.Fatal("a deployment that went live was cancelled")
	}
}

func TestPipeline_RetryReusesBuiltImages(t *testing.T) {
	g := setupGit(t)
	g.group(t, []string{"php", "artisan", "migrate"}, g.web)
	g.h.setFail(proto.JobHealth, "web did not answer on port 3000 within 5m0s")
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusFailed || d.FailedStep != "health" {
		t.Fatalf("deployment = %s at %s", d.Status, d.FailedStep)
	}
	if err := g.try(dev, "deploy.retry", map[string]any{"deploymentId": uuid.New()}); err == nil {
		t.Fatal("retried a deployment that does not exist")
	}

	g.h.setFail(proto.JobHealth, "")
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": ids[0]})
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("retried deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	if n := g.h.count(proto.JobBuild); n != 1 {
		t.Fatalf("%d builds after a retry, want 1: the image built before is used", n)
	}
	if n := g.h.count(proto.JobImage); n != 1 {
		t.Fatalf("%d image checks, want 1: the server is asked whether the image is still there", n)
	}
	if n := g.h.count(proto.JobRelease); n != 1 {
		t.Fatalf("the release step ran %d times; it succeeded before, so the retry starts after it", n)
	}
	if err := g.try(dev, "deploy.retry", map[string]any{"deploymentId": ids[0]}); err == nil {
		t.Fatal("retried a deployment that succeeded")
	}

	// The image is gone from the server: the retry builds it again.
	g.h.setFail(proto.JobHealth, "web did not answer")
	more, _ := g.onPush(t, "d-2", push(commit('b')))
	if d := g.wait(t, more[0]); d.Status != deploys.StatusFailed {
		t.Fatalf("second deployment = %s", d.Status)
	}
	g.h.setFail(proto.JobHealth, "")
	g.h.setFail(proto.JobImage, "No such image")
	g.must(t, dev, "deploy.retry", map[string]any{"deploymentId": more[0]})
	if d := g.wait(t, more[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("retried deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	if n := g.h.count(proto.JobBuild); n != 3 {
		t.Fatalf("%d builds, want 3: the missing image is built again", n)
	}
}

func TestPipeline_AccessLostMidFlight(t *testing.T) {
	g := setupGit(t)
	g.live(t)
	ctx := context.Background()
	g.gh.set(func() { g.gh.runs[commit('a')] = []github.CheckRun{{Name: "tests", Status: "in_progress"}} })
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	eventually(t, "the wait for checks", func() bool { return g.stepState(ids[0], "checks") == deploys.StepRunning })

	// The repository is removed from the app's installation.
	g.gh.set(func() { g.gh.gone = true })
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusFailed || d.FailedStep != "checks" || d.Reason != "GitHub access to harbourpine/booking was removed." {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	s := g.svc(t)
	if s.LiveTag != "v1" || s.SourceAccessLostAt == nil {
		t.Fatalf("web runs %s, access lost at %v", s.LiveTag, s.SourceAccessLostAt)
	}

	// The app is uninstalled: a deploy fails at its build, before anything changes.
	g.gh.set(func() { g.gh.gone, g.gh.heads["main"] = false, commit('b') })
	if _, err := g.pool.Exec(ctx, `update services set source_access_lost_at = null`); err != nil {
		t.Fatal(err)
	}
	g.tok.mu.Lock()
	g.tok.err = errAccessRemoved
	g.tok.mu.Unlock()
	out := g.must(t, dev, "deploy.start", map[string]any{"serviceId": g.web})
	d = g.wait(t, out["deploymentId"].(uuid.UUID))
	if d.Status != deploys.StatusFailed || d.FailedStep != "build:"+g.web.String() || d.Reason != "GitHub access to harbourpine/booking was removed." {
		t.Fatalf("deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	if n := g.h.count(proto.JobStart); n != 0 {
		t.Fatalf("%d starts after access was lost", n)
	}
}

func TestPipeline_ReportsToGitHubAndNeverFailsOnIt(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	g.gh.mu.Lock()
	created, updated, deps := slices.Clone(g.gh.created), slices.Clone(g.gh.updated), slices.Clone(g.gh.deployments)
	g.gh.mu.Unlock()
	if len(created) != 1 || created[0]["name"] != "Stackstead: web" || created[0]["head_sha"] != commit('a') || created[0]["status"] != "queued" ||
		!strings.Contains(created[0]["details_url"].(string), ids[0].String()) {
		t.Fatalf("check runs added: %v", created)
	}
	if len(updated) < 2 || updated[0]["status"] != "in_progress" || updated[len(updated)-1]["conclusion"] != "success" {
		t.Fatalf("check run changes: %v", updated)
	}
	if len(deps) != 1 || deps[0]["ref"] != commit('a') || deps[0]["environment"] != "stackstead/production" {
		t.Fatalf("GitHub deployments: %v", deps)
	}

	// "Re-run" on our check deploys that commit again.
	g.e.OnRerequest(ctx, created[0]["id"].(int64))
	var again uuid.UUID
	eventually(t, "a deployment from the re-run", func() bool {
		return g.pool.QueryRow(ctx, `select id from deployments where id <> $1`, ids[0]).Scan(&again) == nil
	})
	if d := g.wait(t, again); d.Status != deploys.StatusSucceeded || d.CommitSHA != commit('a') {
		t.Fatalf("re-run deployment = %s of %s: %s", d.Status, d.CommitSHA, d.Reason)
	}

	// GitHub fails every write: the deploy goes on.
	g.gh.set(func() { g.gh.down = true })
	more, _ := g.onPush(t, "d-2", push(commit('b')))
	if d := g.wait(t, more[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("with GitHub down the deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
}

// With a registry set to take every build, the helper is told where to
// push each image and with which login; a registry that refuses fails the
// build before it starts.
func TestPipeline_BuildPushedToTheRegistrySet(t *testing.T) {
	var refuse bool
	g := setupGit(t, func(d *deploys.EngineDeps) {
		d.BuildPush = func(_ context.Context, _ db.Querier, _ uuid.UUID, local string) (*proto.RegistryPush, error) {
			if refuse {
				return nil, errors.New("ghcr.io/harbourpine/stackstead does not exist or this login cannot push to it.")
			}
			repo, tag, _ := strings.Cut(strings.TrimPrefix(local, "stackstead/"), ":")
			return &proto.RegistryPush{Image: "ghcr.io/harbourpine/stackstead:" + repo + "-" + tag, Auth: proto.RegistryAuth{Server: "ghcr.io", Username: "kofi", Password: "ghp_push"}}, nil
		}
	})
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s: %s", d.Status, d.Reason)
	}
	b := g.h.jobsOf(proto.JobBuild)[0].Build
	if b.Push == nil || !strings.HasPrefix(b.Push.Image, "ghcr.io/harbourpine/stackstead:"+proto.ShortID(g.web.String(), 8)+"-") || b.Push.Auth.Password != "ghp_push" {
		t.Fatalf("push %+v", b.Push)
	}
	if strings.Contains(g.get(t, ids[0]).Log, "ghp_push") {
		t.Fatal("the registry password is in the deployment log")
	}

	refuse = true
	ids, _ = g.onPush(t, "d-2", push(commit('b')))
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusFailed || d.FailedStep != "build:"+g.web.String() || d.Reason != "ghcr.io/harbourpine/stackstead does not exist or this login cannot push to it." {
		t.Fatalf("with the registry refusing: %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
}

// Two retries at the same moment start the deploy once (#181).
func TestPipeline_RetryTwiceAtOnceRunsOnce(t *testing.T) {
	g := setupGit(t)
	for round := range 5 {
		g.h.setFail(proto.JobHealth, "web did not answer")
		ids, _ := g.onPush(t, fmt.Sprintf("d-%d", round), push(commit(byte('a'+round))))
		if d := g.wait(t, ids[0]); d.Status != deploys.StatusFailed {
			t.Fatalf("round %d: %s", round, d.Status)
		}
		g.h.setFail(proto.JobHealth, "")
		errs := make(chan error, 2)
		start := make(chan struct{})
		for range 2 {
			go func() {
				<-start
				errs <- g.try(dev, "deploy.retry", map[string]any{"deploymentId": ids[0]})
			}()
		}
		close(start)
		ok := 0
		for range 2 {
			if err := <-errs; err == nil {
				ok++
			}
		}
		if ok != 1 {
			t.Fatalf("round %d: %d retries were taken, want 1", round, ok)
		}
		g.wait(t, ids[0])
	}
}

// Cancelling a deploy while it builds tells the server to stop the build,
// so its build slot is not held for nothing (#175).
func TestPipeline_CancelStopsTheBuildOnTheServer(t *testing.T) {
	g := setupGit(t)
	gate := make(chan struct{})
	g.h.gate[proto.JobBuild] = gate
	defer close(gate)
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	eventually(t, "the build to be sent", func() bool { return g.h.count(proto.JobBuild) == 1 })
	build := g.h.jobsOf(proto.JobBuild)[0]
	g.must(t, dev, "deploy.cancel", map[string]any{"deploymentId": ids[0]})
	eventually(t, "a cancel of that build", func() bool {
		for _, j := range g.h.jobsOf(proto.JobCancel) {
			if j.Target == build.ID {
				return true
			}
		}
		return false
	})
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusCancelled {
		t.Fatalf("deployment = %s", d.Status)
	}
}
