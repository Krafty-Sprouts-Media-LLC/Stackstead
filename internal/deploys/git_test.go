// Tests for deploying on push: which services a push affects (branch, watch
// paths since each service's last deploy, pushes that are not ordinary),
// one deployment per environment with groups kept together, a commit never
// queued twice, and a newer push replacing an older one.
package deploys_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// commit is a full commit id made of one hex digit.
func commit(c byte) string { return strings.Repeat(string(c), 40) }

// fakeGitHub answers the parts of GitHub's API a deploy uses, for
// harbourpine/booking.
type fakeGitHub struct {
	mu     sync.Mutex
	srv    *httptest.Server
	client *github.Client
	// files are the changed files of a comparison, by "base...head"; a
	// comparison not listed is not found (its base is gone).
	files         map[string][]string
	compareStatus string // ahead unless set
	// compareBy is the status of a comparison by "base...head", answered
	// whether or not files are listed for it.
	compareBy   map[string]string
	compared    []string
	runs        map[string][]github.CheckRun // other apps' checks, by commit
	heads       map[string]string            // branch to commit
	gone        bool                         // the repository was removed from the installation
	down        bool                         // GitHub fails every write
	created     []map[string]any             // check runs added
	updated     []map[string]any             // check run changes, with "id"
	deployments []map[string]any
	statuses    []map[string]any
	nextID      int64
}

func newFakeGitHub(t *testing.T) *fakeGitHub {
	g := &fakeGitHub{files: map[string][]string{}, compareBy: map[string]string{}, runs: map[string][]github.CheckRun{}, heads: map[string]string{}, nextID: 900}
	g.srv = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.srv.Close)
	g.client = &github.Client{API: g.srv.URL, Web: g.srv.URL, HTTP: g.srv.Client()}
	return g
}

func (g *fakeGitHub) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	const base = "/repos/harbourpine/booking"
	p := r.URL.Path
	answer := func(v any) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(v)
	}
	if g.gone || !strings.HasPrefix(p, base+"/") {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	if g.down && r.Method != http.MethodGet {
		http.Error(w, `{"message":"Server Error"}`, http.StatusInternalServerError)
		return
	}
	p = strings.TrimPrefix(p, base)
	var body map[string]any
	_ = json.NewDecoder(r.Body).Decode(&body)
	switch {
	case strings.HasPrefix(p, "/compare/"):
		key := strings.TrimPrefix(p, "/compare/")
		g.compared = append(g.compared, key)
		files, ok := g.files[key]
		by, byKey := g.compareBy[key]
		if !ok && !byKey {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		status := g.compareStatus
		if byKey {
			status = by
		}
		if status == "" {
			status = "ahead"
		}
		var list []map[string]string
		for _, f := range files {
			list = append(list, map[string]string{"filename": f})
		}
		answer(map[string]any{"status": status, "total_commits": 1, "files": list})
	case strings.HasPrefix(p, "/branches/"):
		head, ok := g.heads[strings.TrimPrefix(p, "/branches/")]
		if !ok {
			http.Error(w, `{"message":"Branch not found"}`, http.StatusNotFound)
			return
		}
		answer(map[string]any{"name": strings.TrimPrefix(p, "/branches/"), "commit": map[string]any{"sha": head}})
	case strings.HasSuffix(p, "/check-runs") && strings.HasPrefix(p, "/commits/"):
		sha := strings.TrimSuffix(strings.TrimPrefix(p, "/commits/"), "/check-runs")
		answer(map[string]any{"total_count": len(g.runs[sha]), "check_runs": g.runs[sha]})
	case strings.HasSuffix(p, "/status"):
		answer(map[string]any{"state": "pending", "statuses": []any{}})
	case strings.HasSuffix(p, "/check-suites"):
		answer(map[string]any{"total_count": 0, "check_suites": []any{}})
	case p == "/check-runs" && r.Method == http.MethodPost:
		g.nextID++
		body["id"] = g.nextID
		g.created = append(g.created, body)
		answer(map[string]any{"id": g.nextID})
	case strings.HasPrefix(p, "/check-runs/") && r.Method == http.MethodPatch:
		id, _ := strconv.ParseInt(strings.TrimPrefix(p, "/check-runs/"), 10, 64)
		body["id"] = id
		g.updated = append(g.updated, body)
		answer(map[string]any{"id": id})
	case p == "/deployments" && r.Method == http.MethodPost:
		g.nextID++
		g.deployments = append(g.deployments, body)
		answer(map[string]any{"id": g.nextID})
	case strings.HasPrefix(p, "/deployments/") && strings.HasSuffix(p, "/statuses"):
		g.statuses = append(g.statuses, body)
		answer(map[string]any{})
	default:
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}
}

func (g *fakeGitHub) set(fn func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	fn()
}

// testTokens gives an installation token, or err once access is gone.
type testTokens struct {
	mu  sync.Mutex
	err error
}

func (t *testTokens) Token(context.Context, int64) (string, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if t.err != nil {
		return "", t.err
	}
	return "ghs_test", nil
}

// ReadToken is the narrow token a builder clones with: it can read one
// repository, and it says which.
func (t *testTokens) ReadToken(ctx context.Context, id int64, repo string) (string, error) {
	if _, err := t.Token(ctx, id); err != nil {
		return "", err
	}
	return "ghs_read:" + repo, nil
}

type gitFixture struct {
	*fixture
	e   *deploys.Engine
	h   *fakeHelper
	gh  *fakeGitHub
	tok *testTokens
}

// setupGit is the fixture with GitHub connected (installation 42,
// harbourpine/booking) and web building from it.
func setupGit(t *testing.T, opts ...func(*deploys.EngineDeps)) *gitFixture {
	t.Helper()
	f := setup(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `insert into github_installations (id, workspace_id, installation_id, account_login, account_type)
		values ($1, $2, 42, 'harbourpine', 'Organization')`, uuid.Must(uuid.NewV7()), f.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `insert into github_repositories (installation_id, repo_id, full_name, default_branch, private)
		values (42, 7, 'harbourpine/booking', 'main', true)`); err != nil {
		t.Fatal(err)
	}
	g := &gitFixture{fixture: f, gh: newFakeGitHub(t), tok: &testTokens{}}
	g.h = newHelper()
	g.h.digest = "sha256:b1d"
	deps := deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: g.h, GitHub: &deploys.GitHub{
		Client:     g.gh.client,
		Tokens:     g.tok,
		Slug:       func(context.Context) string { return "stackstead" },
		DetailsURL: func(ws, dep uuid.UUID) string { return "https://panel.example.com/deployments/" + dep.String() },
		Wait:       github.WaitOptions{Grace: 150 * time.Millisecond, Poll: 20 * time.Millisecond},
	}}
	for _, o := range opts {
		o(&deps)
	}
	e, err := deploys.NewEngine(ctx, deps)
	if err != nil {
		t.Fatal(err)
	}
	g.h.eng, g.e = e, e
	e.RegisterActions(f.reg)
	g.fromGit(t, f.web, nil)
	return g
}

// fromGit makes a service build from harbourpine/booking.
func (g *gitFixture) fromGit(t *testing.T, svc uuid.UUID, watch []string, wait ...bool) {
	t.Helper()
	src := map[string]any{"installationId": 42, "repoId": 7, "fullName": "harbourpine/booking", "dockerfile": "Dockerfile", "context": ".", "watchPaths": watch}
	if len(wait) > 0 {
		src["waitForChecks"] = wait[0]
	}
	raw, _ := json.Marshal(map[string]any{"active": "git", "git": src})
	if _, err := g.pool.Exec(context.Background(), `update services set source = $2 where id = $1`, svc, raw); err != nil {
		t.Fatal(err)
	}
}

// service adds a service to an environment.
func (g *gitFixture) service(t *testing.T, env uuid.UUID, name string) uuid.UUID {
	t.Helper()
	return g.must(t, dev, "service.create", map[string]any{"environmentId": env, "name": name, "image": "ghcr.io/org/" + name, "tag": "v1", "settings": map[string]any{"port": 3000}})["id"].(uuid.UUID)
}

// environment adds an environment of the same project, following branch.
func (g *gitFixture) environment(t *testing.T, name, branch string) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	owner := dev
	owner.Role = "owner"
	cur, err := projects.GetEnvironment(ctx, g.pool, owner, g.ws, g.env)
	if err != nil {
		t.Fatal(err)
	}
	id := g.must(t, owner, "environment.create", map[string]any{"projectId": cur.ProjectID, "name": name, "serverId": g.serverID(t)})["id"].(uuid.UUID)
	if _, err := g.pool.Exec(ctx, `update environments set git_branch = $2 where id = $1`, id, branch); err != nil {
		t.Fatal(err)
	}
	return id
}

// deployed records a past deployment of svc that built commit.
func (g *gitFixture) deployed(t *testing.T, svc uuid.UUID, sha string, status deploys.Status, ago time.Duration) {
	t.Helper()
	digests, _ := json.Marshal(map[string]any{svc.String(): map[string]any{"image": "stackstead/web:x", "commit": sha, "repo": "harbourpine/booking", "installationId": 42}})
	if _, err := g.pool.Exec(context.Background(), `insert into deployments (id, workspace_id, environment_id, service_id, service_ids, trigger, status, source, commit_sha, image_digests, created_at, finished_at)
		values ($1, $2, $3, $4, array[$4]::uuid[], 'git', $5, 'git', $6, $7, now() - $8::interval, now() - $8::interval)`,
		uuid.Must(uuid.NewV7()), g.ws, g.env, svc, status, sha, digests, fmt.Sprintf("%d seconds", int(ago.Seconds()))); err != nil {
		t.Fatal(err)
	}
}

func push(after string) github.Push {
	return github.Push{InstallationID: 42, RepoID: 7, FullName: "harbourpine/booking", Ref: "refs/heads/main", Before: commit('0'), After: after, Pusher: "kofi"}
}

func (g *gitFixture) affected(t *testing.T, p github.Push) ([]string, string) {
	t.Helper()
	svcs, reason, err := g.e.Affected(context.Background(), g.pool, p)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range svcs {
		names = append(names, s.Name)
	}
	slices.Sort(names)
	return names, reason
}

func (g *gitFixture) wait(t *testing.T, id uuid.UUID) deploys.Deployment {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	d, err := g.e.Wait(ctx, id)
	if err != nil {
		t.Fatalf("deployment %s did not finish: %v", id, err)
	}
	return d
}

func (g *gitFixture) get(t *testing.T, id uuid.UUID) deploys.Deployment {
	t.Helper()
	d, err := deploys.Get(context.Background(), g.pool, g.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func (g *gitFixture) onPush(t *testing.T, delivery string, p github.Push) ([]uuid.UUID, string) {
	t.Helper()
	ids, outcome, err := g.e.OnPush(context.Background(), delivery, p)
	if err != nil {
		t.Fatal(err)
	}
	return ids, outcome
}

// eventually waits up to 10 seconds for cond.
func eventually(t *testing.T, what string, cond func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(10 * time.Millisecond) {
		if cond() {
			return
		}
	}
	t.Fatalf("timed out waiting: %s", what)
}

func (h *fakeHelper) count(kind proto.JobKind) int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, j := range h.jobs {
		if j.Kind == kind {
			n++
		}
	}
	return n
}

func (h *fakeHelper) jobsOf(kind proto.JobKind) []proto.Job {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []proto.Job
	for _, j := range h.jobs {
		if j.Kind == kind {
			out = append(out, j)
		}
	}
	return out
}

func TestAffected_BranchAndWatchPathsSinceLastDeploy(t *testing.T) {
	g := setupGit(t)
	g.fromGit(t, g.web, []string{"api/**", "!api/docs/**"})
	worker := g.service(t, g.env, "worker")
	g.fromGit(t, worker, nil) // no watch paths: every push
	staging := g.environment(t, "staging", "dev")
	preview := g.service(t, staging, "preview")
	g.fromGit(t, preview, nil)
	g.service(t, g.env, "cache") // from a registry: never deployed by a push

	// Nothing deployed yet, so everything counts as changed.
	if got, _ := g.affected(t, push(commit('a'))); !slices.Equal(got, []string{"web", "worker"}) {
		t.Fatalf("first push to main affected %v, want web and worker", got)
	}
	devPush := push(commit('a'))
	devPush.Ref = "refs/heads/dev"
	if got, _ := g.affected(t, devPush); !slices.Equal(got, []string{"preview"}) {
		t.Fatalf("a push to dev affected %v, want preview (staging follows dev)", got)
	}

	// web last went live with a; b failed, so its changes still count: the
	// comparison runs from a, not b.
	g.deployed(t, g.web, commit('a'), deploys.StatusSucceeded, 2*time.Hour)
	g.deployed(t, g.web, commit('b'), deploys.StatusFailed, time.Hour)
	g.gh.set(func() {
		g.gh.files[commit('a')+"..."+commit('c')] = []string{"api/docs/readme.md", "README.md"}
		g.gh.files[commit('a')+"..."+commit('d')] = []string{"README.md", "api/routes/web.php"}
	})
	got, reason := g.affected(t, push(commit('c')))
	if !slices.Equal(got, []string{"worker"}) {
		t.Fatalf("a push changing only docs affected %v, want worker", got)
	}
	if !strings.Contains(reason, "web") || !strings.Contains(reason, "watch") {
		t.Fatalf("why web was left out: %q", reason)
	}
	if got, _ := g.affected(t, push(commit('d'))); !slices.Equal(got, []string{"web", "worker"}) {
		t.Fatalf("a push changing api/routes affected %v, want web and worker", got)
	}
	g.gh.mu.Lock()
	compared := slices.Clone(g.gh.compared)
	g.gh.mu.Unlock()
	if slices.ContainsFunc(compared, func(k string) bool { return strings.HasPrefix(k, commit('b')) }) {
		t.Fatalf("compared from the failed deploy's commit: %v", compared)
	}
}

func TestAffected_ForcePushOrLongCompareMeansEverything(t *testing.T) {
	g := setupGit(t)
	g.fromGit(t, g.web, []string{"api/"})
	g.deployed(t, g.web, commit('a'), deploys.StatusSucceeded, time.Hour)
	g.gh.set(func() { g.gh.files[commit('a')+"..."+commit('b')] = []string{"README.md"} })

	if got, _ := g.affected(t, push(commit('b'))); len(got) != 0 {
		t.Fatalf("an ordinary push changing README.md affected %v", got)
	}
	forced := push(commit('b'))
	forced.Forced = true
	if got, _ := g.affected(t, forced); !slices.Equal(got, []string{"web"}) {
		t.Fatalf("a force push affected %v, want web", got)
	}
	g.gh.set(func() { g.gh.compareStatus = "diverged" })
	if got, _ := g.affected(t, push(commit('b'))); !slices.Equal(got, []string{"web"}) {
		t.Fatalf("a diverged comparison affected %v, want web", got)
	}
	g.gh.set(func() {
		g.gh.compareStatus = ""
		var many []string
		for i := range 300 {
			many = append(many, fmt.Sprintf("docs/page-%d.md", i))
		}
		g.gh.files[commit('a')+"..."+commit('c')] = many
	})
	if got, _ := g.affected(t, push(commit('c'))); !slices.Equal(got, []string{"web"}) {
		t.Fatalf("a comparison GitHub cut at 300 files affected %v, want web", got)
	}
	// The last deployed commit is gone from the repository.
	if got, _ := g.affected(t, push(commit('d'))); !slices.Equal(got, []string{"web"}) {
		t.Fatalf("a comparison with a missing base affected %v, want web", got)
	}
}

func TestAffected_DeleteAndTagPushDeployNothing(t *testing.T) {
	g := setupGit(t)
	del := push(commit('0'))
	del.Deleted = true
	got, reason := g.affected(t, del)
	if len(got) != 0 || !strings.Contains(reason, "deleted") {
		t.Fatalf("a deleted branch affected %v (%q)", got, reason)
	}
	tag := push(commit('a'))
	tag.Ref = "refs/tags/v2.0.0"
	got, reason = g.affected(t, tag)
	if len(got) != 0 || !strings.Contains(reason, "tag") {
		t.Fatalf("a tag push affected %v (%q)", got, reason)
	}

	// Through the webhook: nothing queued, and web's trigger log says why.
	ids, outcome := g.onPush(t, "d-del", del)
	if len(ids) != 0 || !strings.Contains(outcome, "deleted") {
		t.Fatalf("a deleted branch queued %v (%q)", ids, outcome)
	}
	events, err := deploys.Triggers(context.Background(), g.pool, g.ws, nil, &g.web, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Outcome != deploys.OutcomeIgnored || !strings.Contains(events[0].Reason, "deleted") || events[0].Source != "GitHub" {
		t.Fatalf("trigger log %+v", events)
	}
	if n := g.h.count(proto.JobBuild); n != 0 {
		t.Fatalf("%d builds after a deleted branch", n)
	}
}

func TestPush_OneDeploymentPerEnvironmentAndGroupTogether(t *testing.T) {
	g := setupGit(t)
	api := g.service(t, g.env, "api")
	g.fromGit(t, api, []string{"api/**"})
	g.fromGit(t, g.web, []string{"web/**"})
	worker := g.service(t, g.env, "worker")
	g.fromGit(t, worker, nil)
	if _, err := g.pool.Exec(context.Background(), `update services set source = jsonb_set(source, '{git,target}', '"worker"') where id = $1`, worker); err != nil {
		t.Fatal(err)
	}
	g.group(t, nil, g.web, api)
	staging := g.environment(t, "staging", "main")
	preview := g.service(t, staging, "preview")
	g.fromGit(t, preview, nil)

	// Only web/ changed, but web's group goes together: api is built too.
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 2 {
		t.Fatalf("queued %d deployments, want one per environment (2)", len(ids))
	}
	envs := map[uuid.UUID]deploys.Deployment{}
	for _, id := range ids {
		d := g.wait(t, id)
		if d.Status != deploys.StatusSucceeded {
			t.Fatalf("deployment %s = %s at %s: %s", id, d.Status, d.FailedStep, d.Reason)
		}
		if d.Trigger != deploys.TriggerGit || d.Source != services.SourceGit || d.CommitSHA != commit('a') || d.StartedBy != "kofi" || d.Delivery != "d-1" {
			t.Fatalf("deployment %+v", d)
		}
		envs[d.EnvironmentID] = d
	}
	prod := envs[g.env]
	if len(prod.ServiceIDs) != 3 || !slices.Contains(prod.ServiceIDs, api) || !slices.Contains(prod.ServiceIDs, worker) {
		t.Fatalf("production deployment has %v, want web, api and worker together", prod.ServiceIDs)
	}
	for _, s := range []uuid.UUID{g.web, api, worker} {
		if b := prod.Images[s]; b.Commit != commit('a') || b.Digest != "sha256:b1d" || !strings.HasPrefix(b.Image, "stackstead/") {
			t.Fatalf("built image of %s = %+v", s, b)
		}
	}
	if st := envs[staging]; len(st.ServiceIDs) != 1 || st.ServiceIDs[0] != preview {
		t.Fatalf("staging deployment has %v", st.ServiceIDs)
	}
	// web and api build the same Dockerfile at the same commit: one build,
	// both run it (#729). worker's own target is its own build; staging's
	// preview is another deployment.
	if n := g.h.count(proto.JobBuild); n != 3 {
		t.Fatalf("%d builds, want 3", n)
	}
	// Each build is given its own stage (#1296).
	var targets []string
	for _, j := range g.h.jobsOf(proto.JobBuild) {
		targets = append(targets, j.Build.Target)
	}
	slices.Sort(targets)
	if strings.Join(targets, ",") != ",,worker" {
		t.Fatalf("build targets %q", targets)
	}
	if prod.Images[g.web].Image != prod.Images[api].Image || prod.Images[worker].Image == prod.Images[g.web].Image {
		t.Fatalf("images: web %s, api %s, worker %s", prod.Images[g.web].Image, prod.Images[api].Image, prod.Images[worker].Image)
	}
	// And api is started from that image, not from a name of its own that was
	// never built (owner's Telema test, 2026-11-30: "could not download
	// stackstead/...: pull access denied").
	started := map[string]string{}
	g.h.mu.Lock()
	for _, j := range g.h.jobs {
		if j.Kind == proto.JobStart {
			started[j.Service.ID] = j.Service.Image
		}
	}
	g.h.mu.Unlock()
	if started[api.String()] != prod.Images[g.web].Image || started[g.web.String()] != prod.Images[g.web].Image {
		t.Fatalf("started: web %s, api %s; want both %s", started[g.web.String()], started[api.String()], prod.Images[g.web].Image)
	}
	// The registry settings stay as they were; only what runs changed.
	s := g.svc(t)
	if s.Image != "ghcr.io/org/web" || s.Tag != "v1" || !strings.HasPrefix(s.LiveImage, "stackstead/") || s.Status != "running" {
		t.Fatalf("web after the deploy: image %s:%s, live %s:%s", s.Image, s.Tag, s.LiveImage, s.LiveTag)
	}
}

func TestPush_SameCommitNotQueuedTwice(t *testing.T) {
	g := setupGit(t)
	gate := make(chan struct{})
	g.h.gate[proto.JobBuild] = gate
	first, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(first) != 1 {
		t.Fatalf("queued %v", first)
	}
	// GitHub delivers the same push again (the brain was slow to answer).
	again, outcome := g.onPush(t, "d-1", push(commit('a')))
	if !slices.Equal(again, first) {
		t.Fatalf("a redelivery queued %v (%q), want %v", again, outcome, first)
	}
	// Another delivery of the same commit while it builds.
	other, outcome := g.onPush(t, "d-2", push(commit('a')))
	if len(other) != 0 && !slices.Equal(other, first) {
		t.Fatalf("the same commit was queued again: %v (%q)", other, outcome)
	}
	if !strings.Contains(outcome, "already") {
		t.Fatalf("outcome %q", outcome)
	}
	close(gate)
	if d := g.wait(t, first[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment %s: %s", d.Status, d.Reason)
	}
	var n int
	_ = g.pool.QueryRow(context.Background(), `select count(*) from deployments`).Scan(&n)
	if n != 1 {
		t.Fatalf("%d deployments, want 1", n)
	}
	// A redelivery after the deploy finished (the brain restarted) is still the same push.
	if again, _ := g.onPush(t, "d-1", push(commit('a'))); !slices.Equal(again, first) {
		t.Fatalf("a late redelivery queued %v", again)
	}
}

// Owner's review of #1378: a preview copy deploys its pull request's
// commit, never a push to the branch it was copied from.
func TestPush_PreviewCopyIsNotDeployed(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	if _, err := g.pool.Exec(ctx, `update projects set production_env_id = null`); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(ctx, `update environments set pull_request = 3 where id = (select environment_id from services where id = $1)`, g.web); err != nil {
		t.Fatal(err)
	}
	ids, outcome := g.onPush(t, "d-preview", push(commit('a')))
	if len(ids) != 0 {
		t.Fatalf("a push deployed a preview copy: %v (%q)", ids, outcome)
	}
}

// #588: a push that arrives after a newer one (or is redelivered days
// later) deploys nothing.
func TestPush_OlderThanTheBranchDeploysNothing(t *testing.T) {
	g := setupGit(t)
	g.gh.heads["main"] = commit('b')
	g.gh.files[commit('b')+"..."+commit('a')] = nil
	g.gh.compareStatus = "behind"
	ids, outcome := g.onPush(t, "d-old", push(commit('a')))
	if len(ids) != 0 || !strings.Contains(outcome, "older than the newest commit on main") {
		t.Fatalf("an older push queued %v (%q)", ids, outcome)
	}
}

func TestPush_NewerPushReplacesQueuedAndSupersedesWaiting(t *testing.T) {
	g := setupGit(t)
	gate := make(chan struct{})
	g.h.gate[proto.JobBuild] = gate
	g.gh.set(func() {
		g.gh.files[commit('0')+"..."+commit('a')] = []string{"x"}
		g.gh.runs[commit('a')] = []github.CheckRun{{Name: "tests", Status: "in_progress"}}
	})
	one, _ := g.onPush(t, "d-1", push(commit('a')))
	eventually(t, "the first build to start", func() bool { return g.h.count(proto.JobBuild) == 1 })

	two, _ := g.onPush(t, "d-2", push(commit('b')))   // waits for the first
	three, _ := g.onPush(t, "d-3", push(commit('c'))) // replaces the second
	if len(one) != 1 || len(two) != 1 || len(three) != 1 {
		t.Fatalf("queued %v %v %v", one, two, three)
	}
	if d := g.wait(t, two[0]); d.Status != deploys.StatusCancelled || !strings.Contains(d.Reason, "replaced by a newer push (ccccccc)") {
		t.Fatalf("the queued deployment = %s: %q", d.Status, d.Reason)
	}
	close(gate)
	// The first one built, then stopped waiting for checks: a newer push replaced it.
	if d := g.wait(t, one[0]); d.Status != deploys.StatusCancelled || !strings.Contains(d.Reason, "replaced by a newer push") {
		t.Fatalf("the first deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	if d := g.wait(t, three[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("the newest deployment = %s at %s: %q", d.Status, d.FailedStep, d.Reason)
	}
	if n := g.h.count(proto.JobBuild); n != 2 {
		t.Fatalf("%d builds, want 2 (the replaced deployment never builds)", n)
	}
	if s := g.svc(t); !strings.Contains(s.LiveTag, "ccccccc") {
		t.Fatalf("live tag %q, want the newest commit's", s.LiveTag)
	}
	if n := g.h.count(proto.JobStart); n != 1 {
		t.Fatalf("%d starts, want 1", n)
	}
}

// accessRemoved is what the token source says once the app is uninstalled.
var errAccessRemoved = fmt.Errorf("%w: GitHub said 404", github.ErrAccessRemoved)

func TestPush_SkipCommitIsLoggedNotDeployed(t *testing.T) {
	g := setupGit(t)
	if err := g.e.OnSkipped(context.Background(), g.pool, push(commit('a'))); err != nil {
		t.Fatal(err)
	}
	events, err := deploys.Triggers(context.Background(), g.pool, g.ws, nil, &g.web, 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].Outcome != deploys.OutcomeIgnored || !strings.Contains(events[0].Reason, "aaaaaaa asks not to deploy") {
		t.Fatalf("trigger log %+v", events)
	}
}

func TestPush_DeploymentKeepsTheCommitMessage(t *testing.T) {
	g := setupGit(t)
	p := push(commit('a'))
	p.HeadMessage = "Add SMS booking reminders\n\nLonger body that is not kept."
	ids, _ := g.onPush(t, "d-msg", p)
	if len(ids) != 1 {
		t.Fatalf("queued %v", ids)
	}
	d := g.wait(t, ids[0])
	if d.CommitMessage != "Add SMS booking reminders" {
		t.Fatalf("commit message %q", d.CommitMessage)
	}
}

// The workspace's list is polled often: it reads no deployment's log.
func TestForWorkspace_ListsWithoutLogs(t *testing.T) {
	g := setupGit(t)
	ids, _ := g.onPush(t, "d-log", push(commit('b')))
	if len(ids) != 1 {
		t.Fatalf("queued %v", ids)
	}
	g.wait(t, ids[0])
	ctx := context.Background()
	id := ids[0]
	if err := deploys.AppendLog(ctx, g.pool, g.ws, id, "a long build log\n"); err != nil {
		t.Fatal(err)
	}
	list, err := deploys.ForWorkspace(ctx, g.pool, g.ws, []uuid.UUID{g.env}, nil, "", 10)
	if err != nil || len(list) != 1 {
		t.Fatalf("list = %v, %v", list, err)
	}
	if list[0].Log != "" {
		t.Fatalf("the list read the log: %q", list[0].Log)
	}
	if one, _ := deploys.Get(ctx, g.pool, g.ws, id); one.Log == "" {
		t.Fatal("one deployment should still read its log")
	}
}

// A server where builds are turned off never builds: a Git deploy there fails
// at the build step with a sentence that says where to build instead, and no
// build job reaches the helper (#780).
func TestPush_ServerWithBuildsOffRefusesTheBuild(t *testing.T) {
	g := setupGit(t)
	if _, err := g.pool.Exec(context.Background(), `update servers set build_limits = '{"off": true}' where id = $1`, g.serverID(t)); err != nil {
		t.Fatal(err)
	}
	ids, _ := g.onPush(t, "d-off", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments, want 1", len(ids))
	}
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusFailed || !strings.HasPrefix(d.FailedStep, "build:") ||
		!strings.Contains(d.Reason, "does not build images") || !strings.Contains(d.Reason, "GitHub Actions or on another server") {
		t.Fatalf("deployment = %s at %q: %q, want a failed build step that says to build elsewhere", d.Status, d.FailedStep, d.Reason)
	}
	if n := g.h.count(proto.JobBuild); n != 0 {
		t.Fatalf("%d builds reached a server that does not build", n)
	}
}

// When Stackstead cannot read whether builds are on, it does not build on a
// guess: the build step fails with a sentence, and no build reaches the
// helper (#1014).
func TestPush_UnreadableBuildSettingRefusesTheBuild(t *testing.T) {
	g := setupGit(t)
	if _, err := g.pool.Exec(context.Background(), `update servers set build_limits = '"unreadable"' where id = $1`, g.serverID(t)); err != nil {
		t.Fatal(err)
	}
	ids, _ := g.onPush(t, "d-unreadable", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments, want 1", len(ids))
	}
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusFailed || !strings.HasPrefix(d.FailedStep, "build:") || !strings.Contains(d.Reason, "could not check whether builds are turned on") {
		t.Fatalf("deployment = %s at %q: %q, want a failed build step that says it could not check", d.Status, d.FailedStep, d.Reason)
	}
	if n := g.h.count(proto.JobBuild); n != 0 {
		t.Fatalf("%d builds reached the helper on a guess", n)
	}
}

// The deploy dialog's check knows a part that builds from Git has no
// registry image: it checked the empty name ":" and blocked the deploy of
// every Git-built app ("\":\" is not an image name", owner's Telema test,
// 2026-11-30).
func TestCheck_GitPartIsNotCheckedInARegistry(t *testing.T) {
	var saw []bool
	g := setupGit(t, func(d *deploys.EngineDeps) {
		d.Checks = []deploys.Check{func(_ context.Context, _ db.Querier, p deploys.Plan) []deploys.Problem {
			saw = append(saw, p.Built)
			if !p.Built {
				return []deploys.Problem{{What: "\"" + p.Snapshot.Image + ":" + p.Snapshot.Tag + "\" is not an image name."}}
			}
			return nil
		}}
	})
	g.fromGit(t, g.web, nil)
	probs, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, Actor: dev, ServiceID: &g.web, IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	if len(probs) != 0 || len(saw) != 1 || !saw[0] {
		t.Fatalf("problems %+v, built seen %v: a part built from Git was checked as a registry image", probs, saw)
	}
}

// The release step runs in the image built from the repository, not in a
// ready-made one of the same group (#1195): Add an app puts an app's MinIO
// in its group, and its image has no `npx`.
func TestPush_ReleaseStepRunsInTheBuiltImage(t *testing.T) {
	g := setupGit(t)
	files := g.service(t, g.env, "aaa-files")
	g.group(t, []string{"npx", "prisma", "migrate", "deploy"}, files, g.web)
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments", len(ids))
	}
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	var ran []string
	g.h.mu.Lock()
	for _, j := range g.h.jobs {
		if j.Kind == proto.JobRelease {
			ran = append(ran, j.Service.Image)
		}
	}
	g.h.mu.Unlock()
	if len(ran) != 1 || ran[0] != d.Images[g.web].Image {
		t.Fatalf("release step ran in %v, want once in the built image %s", ran, d.Images[g.web].Image)
	}
}

// Review of #1267: the release step runs in the image of the part the deploy
// group names, not the first part built from the repository.
func TestPush_ReleaseStepRunsInTheNamedPart(t *testing.T) {
	g := setupGit(t)
	admin := g.service(t, g.env, "aaa-admin")
	g.fromGit(t, admin, nil)
	gid := g.group(t, []string{"npx", "prisma", "migrate", "deploy"}, admin, g.web)
	if _, err := g.pool.Exec(context.Background(), `update deploy_groups set release_part = (select name from services where id = $2) where id = $1`, gid, g.web); err != nil {
		t.Fatal(err)
	}
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments", len(ids))
	}
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	var ran []string
	g.h.mu.Lock()
	for _, j := range g.h.jobs {
		if j.Kind == proto.JobRelease {
			ran = append(ran, j.Service.ID)
		}
	}
	g.h.mu.Unlock()
	if len(ran) != 1 || ran[0] != g.web.String() {
		t.Fatalf("release step ran in %v, want once in web %s", ran, g.web)
	}
}

// Review of #1276: a release step whose named part was left out on Add an
// app, or deleted later, runs in the first part built from the repository,
// and the deploy log says so rather than staying silent.
func TestPush_ReleaseStepNamedPartGoneIsSaid(t *testing.T) {
	g := setupGit(t)
	gid := g.group(t, []string{"npx", "prisma", "migrate", "deploy"}, g.web)
	if _, err := g.pool.Exec(context.Background(), `update deploy_groups set release_part = 'migrate' where id = $1`, gid); err != nil {
		t.Fatal(err)
	}
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments", len(ids))
	}
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	var log string
	_ = g.pool.QueryRow(context.Background(), `select log from deployments where id = $1`, ids[0]).Scan(&log)
	if !strings.Contains(log, "Warning: the release step names migrate, which is not a part in this deploy, so it runs in web's image") {
		t.Fatalf("log = %s", log)
	}
}

// A push's deployment keeps the branch it came from when it is made (#859):
// following another branch later does not change it, and a deployment that
// was not a push has none.
func TestPush_KeepsTheBranchItCameFrom(t *testing.T) {
	g := setupGit(t)
	g.fromGit(t, g.web, nil)
	ids, _ := g.onPush(t, "d-branch", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments, want 1", len(ids))
	}
	d := g.wait(t, ids[0])
	if d.Branch != "main" {
		t.Fatalf("branch = %q, want main", d.Branch)
	}
	if _, err := g.pool.Exec(context.Background(), `update environments set git_branch = 'release' where id = $1`, g.env); err != nil {
		t.Fatal(err)
	}
	again, err := deploys.Get(context.Background(), g.pool, d.WorkspaceID, d.ID)
	if err != nil || again.Branch != "main" {
		t.Fatalf("after the environment follows another branch: %q (%v), want main", again.Branch, err)
	}
	l, err := deploys.Entries(context.Background(), g.pool, d.WorkspaceID, g.env, deploys.EntryFilter{Limit: 10})
	if err != nil || len(l.Deploys) == 0 || l.Deploys[0].Branch != "main" {
		t.Fatalf("the app's deploy line: %+v (%v), want branch main", l, err)
	}
	var stored *string
	_ = g.pool.QueryRow(context.Background(), `select git_branch from deployments where id = $1`, d.ID).Scan(&stored)
	if stored == nil || *stored != "main" {
		t.Fatalf("stored branch = %v", stored)
	}
}

// #947: a part chosen for the release step runs it, also one that runs an
// image (the app's own, built by its CI), not the first part built here.
func TestPush_ReleaseStepRunsInAChosenImagePart(t *testing.T) {
	g := setupGit(t)
	worker := g.service(t, g.env, "worker")
	gid := g.group(t, []string{"npx", "prisma", "migrate", "deploy"}, g.web, worker)
	if _, err := g.pool.Exec(context.Background(), `update deploy_groups set release_part = 'worker' where id = $1`, gid); err != nil {
		t.Fatal(err)
	}
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments", len(ids))
	}
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	var ran []string
	g.h.mu.Lock()
	for _, j := range g.h.jobs {
		if j.Kind == proto.JobRelease {
			ran = append(ran, j.Service.ID)
		}
	}
	g.h.mu.Unlock()
	if len(ran) != 1 || ran[0] != worker.String() {
		t.Fatalf("release step ran in %v, want once in worker %s", ran, worker)
	}
}

// #925: the deploy log follows the build's own steps as they start, once
// each, not only "Still building" each minute.
func TestPush_DeployLogFollowsTheBuildSteps(t *testing.T) {
	g := setupGit(t)
	g.h.mu.Lock()
	g.h.buildLines = []string{
		"#1 [internal] load build definition from Dockerfile",
		"#1 DONE 0.0s",
		"#5 [build 2/4] RUN npm ci",
		"#5 12.31 added 812 packages",
		"#5 [build 2/4] RUN npm ci",
		"#5 DONE 14.2s",
		"#6 [build 3/4] RUN npm run build",
		"#6 CACHED",
		"#8 [stage-1 2/2] COPY --from=build /app/dist /srv",
	}
	g.h.mu.Unlock()
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments", len(ids))
	}
	if d := g.wait(t, ids[0]); d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	var log string
	_ = g.pool.QueryRow(context.Background(), `select log from deployments where id = $1`, ids[0]).Scan(&log)
	for _, want := range []string{"Building web: build 2/4, RUN npm ci", "Building web: build 3/4, RUN npm run build", "Building web: stage-1 2/2, COPY --from=build /app/dist /srv"} {
		if strings.Count(log, want) != 1 {
			t.Fatalf("log has %q %d times:\n%s", want, strings.Count(log, want), log)
		}
	}
	if strings.Contains(log, "added 812 packages") || strings.Contains(log, "load build definition") {
		t.Fatalf("the build's own output is in the deploy log:\n%s", log)
	}
}

// #1195 low items: the deploy dialog's checks say it too, before the
// deploy, not only its log.
func TestCheck_ReleaseStepNamedPartGoneIsSaid(t *testing.T) {
	g := setupGit(t)
	gid := g.group(t, []string{"npx", "prisma", "migrate", "deploy"}, g.web)
	if _, err := g.pool.Exec(context.Background(), `update deploy_groups set release_part = 'migrate' where id = $1`, gid); err != nil {
		t.Fatal(err)
	}
	ps, err := g.e.Check(context.Background(), deploys.Request{WorkspaceID: g.ws, GroupID: &gid, IncludeStaged: true})
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range ps {
		if p.Warning && strings.HasPrefix(p.What, "The release step names migrate, which is not a part in this deploy, so it runs in web's image") &&
			p.ToDo == "If that image cannot run it, change the step in the app's Settings, Deploy behaviour." {
			return
		}
	}
	t.Fatalf("problems %+v", ps)
}

// #1710: with no part named, the release step runs in the app's main part
// (on the web, built from the repository), not the first by name; and a
// part's own entrypoint is not put in front of the release command.
func TestPush_ReleaseStepRunsInTheMainPartAsWritten(t *testing.T) {
	g := setupGit(t)
	installer := g.must(t, dev, "service.create", map[string]any{"environmentId": g.env, "name": "aaa-installer", "image": "ghcr.io/org/installer", "tag": "v1",
		"settings": map[string]any{"entrypoint": []string{"php", "artisan", "teme:installer"}}})["id"].(uuid.UUID)
	g.fromGit(t, installer, nil)
	g.group(t, []string{"php", "artisan", "teme:deploy"}, installer, g.web)
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	if len(ids) != 1 {
		t.Fatalf("queued %d deployments", len(ids))
	}
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	var ran []proto.DesiredService
	g.h.mu.Lock()
	for _, j := range g.h.jobs {
		if j.Kind == proto.JobRelease {
			ran = append(ran, j.Service)
		}
	}
	g.h.mu.Unlock()
	if len(ran) != 1 || ran[0].ID != g.web.String() {
		t.Fatalf("release step ran in %v, want once in web %s", ran, g.web)
	}
}

// #1710: a named part with its own entrypoint runs the release command as
// written, without that entrypoint.
func TestPush_ReleaseStepDropsThePartsEntrypoint(t *testing.T) {
	g := setupGit(t)
	installer := g.must(t, dev, "service.create", map[string]any{"environmentId": g.env, "name": "aaa-installer", "image": "ghcr.io/org/installer", "tag": "v1",
		"settings": map[string]any{"entrypoint": []string{"php", "artisan", "teme:installer"}}})["id"].(uuid.UUID)
	g.fromGit(t, installer, nil)
	gid := g.group(t, []string{"php", "artisan", "teme:deploy"}, installer, g.web)
	if _, err := g.pool.Exec(context.Background(), `update deploy_groups set release_part = 'aaa-installer' where id = $1`, gid); err != nil {
		t.Fatal(err)
	}
	ids, _ := g.onPush(t, "d-1", push(commit('a')))
	d := g.wait(t, ids[0])
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("deployment = %s at %s: %s", d.Status, d.FailedStep, d.Reason)
	}
	g.h.mu.Lock()
	defer g.h.mu.Unlock()
	for _, j := range g.h.jobs {
		if j.Kind == proto.JobRelease {
			if len(j.Service.Entrypoint) != 0 || strings.Join(j.Service.Command, " ") != "php artisan teme:deploy" {
				t.Fatalf("release step entrypoint %v command %v, want the command alone", j.Service.Entrypoint, j.Service.Command)
			}
			return
		}
	}
	t.Fatal("no release step ran")
}

// #1800: with the app set to build on GitHub, a push builds nothing on the
// server, whichever source a part still says it has; the workflow's own call
// deploys. The push says so in its reason.
func TestPush_AppBuildingOnGitHubBuildsNothingOnTheServer(t *testing.T) {
	g := setupGit(t)
	ctx := context.Background()
	if names, _ := g.affected(t, push(commit('a'))); !slices.Equal(names, []string{"web"}) {
		t.Fatalf("before the switch, a push affects %v, want web", names)
	}
	if _, err := g.pool.Exec(ctx, `update projects set build_where = 'github', production_env_id = $1
		where id = (select project_id from environments where id = $1)`, g.env); err != nil {
		t.Fatal(err)
	}
	names, reason := g.affected(t, push(commit('b')))
	if len(names) != 0 || !strings.Contains(reason, "GitHub") || !strings.Contains(reason, "web") {
		t.Fatalf("on GitHub, a push affects %v (%q), want nothing, and the reason names GitHub", names, reason)
	}
	ids, outcome := g.onPush(t, "d-github", push(commit('b')))
	if len(ids) != 0 || !strings.Contains(outcome, "GitHub") {
		t.Fatalf("a push built %v (%q) on the server of an app that builds on GitHub", ids, outcome)
	}
	if g.h.count(proto.JobBuild) != 0 {
		t.Fatalf("the helper was asked to build %d times", g.h.count(proto.JobBuild))
	}
	// Production is the stored mark, never a copy's name (#1351): a copy
	// named production but not marked is a copy like any other, so a push
	// to it builds on the server.
	if _, err := g.pool.Exec(ctx, `update environments set name = 'production' where id = $1`, g.env); err != nil {
		t.Fatal(err)
	}
	if _, err := g.pool.Exec(ctx, `update projects set production_env_id = null`); err != nil {
		t.Fatal(err)
	}
	if names, _ := g.affected(t, push(commit('b'))); !slices.Equal(names, []string{"web"}) {
		t.Fatalf("a copy named production with no stored mark: a push affects %v, want web", names)
	}
	// Back on the server, the same push builds again.
	if _, err := g.pool.Exec(ctx, `update projects set build_where = 'server'`); err != nil {
		t.Fatal(err)
	}
	if names, _ := g.affected(t, push(commit('c'))); !slices.Equal(names, []string{"web"}) {
		t.Fatalf("after switching back, a push affects %v, want web", names)
	}
}
