// Tests for a service's two sources (design 8, "A service's source"): an
// image from a registry and a repository to build sit side by side, one is
// active, and switching changes nothing that runs.
package services_test

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// fakeRepos is GitHub as the switch sees it: which paths exist at which
// branch of which repository.
type fakeRepos struct {
	files map[string]bool
	err   error
	calls []string
}

func (r *fakeRepos) Exists(_ context.Context, installationID int64, repo, ref, path string) (bool, error) {
	r.calls = append(r.calls, fmt.Sprintf("%d %s@%s:%s", installationID, repo, ref, path))
	if r.err != nil {
		return false, r.err
	}
	return r.files[repo+"@"+ref+":"+path], nil
}

type sourceFixture struct {
	*fixture
	t     *testing.T
	repos *fakeRepos
	svc   uuid.UUID
}

// sourceSetup is a workspace whose GitHub installation 42 (harbourpine)
// covers repositories 7 (booking) and 8 (payroll), and one service,
// booking-api, running an image from a registry.
func sourceSetup(t *testing.T) *sourceFixture {
	t.Helper()
	ctx := context.Background()
	f := &sourceFixture{fixture: setup(t), t: t, repos: &fakeRepos{files: map[string]bool{
		"harbourpine/booking@main:":                      true,
		"harbourpine/booking@:":                          true,
		"harbourpine/booking@main:Dockerfile":            true,
		"harbourpine/booking@main:docker/Dockerfile.api": true,
		"harbourpine/payroll@main:":                      true,
		"harbourpine/payroll@main:Dockerfile":            true,
	}}}
	services.RegisterSourceActions(f.reg, f.repos)
	f.install(f.ws, 42, "harbourpine")
	f.repo(42, 7, "harbourpine/booking")
	f.repo(42, 8, "harbourpine/payroll")
	out, err := f.create(as(tenancy.RoleDeveloper), "booking-api", map[string]any{"port": 3000})
	if err != nil {
		t.Fatal(err)
	}
	f.svc = out["id"].(uuid.UUID)
	if _, err := f.pool.Exec(ctx, `update services set live_image = image, live_tag = tag, live_settings = settings, status = 'running' where id = $1`, f.svc); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *sourceFixture) install(ws uuid.UUID, installation int64, login string) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), `insert into github_installations (id, workspace_id, installation_id, account_login, account_type)
		values ($1, $2, $3, $4, 'Organization')`, uuid.Must(uuid.NewV7()), ws, installation, login); err != nil {
		f.t.Fatal(err)
	}
}

func (f *sourceFixture) repo(installation, id int64, name string) {
	f.t.Helper()
	if _, err := f.pool.Exec(context.Background(), `insert into github_repositories (installation_id, repo_id, full_name, default_branch, private)
		values ($1, $2, $3, 'main', true)`, installation, id, name); err != nil {
		f.t.Fatal(err)
	}
}

func (f *sourceFixture) get(id uuid.UUID) services.Service {
	f.t.Helper()
	s, err := services.Get(context.Background(), f.pool, as(tenancy.RoleDeveloper), f.ws, id)
	if err != nil {
		f.t.Fatal(err)
	}
	return s
}

// running is everything about the service that a deploy would have changed.
func (f *sourceFixture) running(id uuid.UUID) string {
	f.t.Helper()
	var out string
	if err := f.pool.QueryRow(context.Background(), `select concat_ws(' | ', image, tag, settings::text, live_settings::text, live_image, live_tag, status)
		from services where id = $1`, id).Scan(&out); err != nil {
		f.t.Fatal(err)
	}
	return out
}

func (f *sourceFixture) count(table string) int {
	f.t.Helper()
	var n int
	if err := f.pool.QueryRow(context.Background(), `select count(*) from `+table).Scan(&n); err != nil {
		f.t.Fatal(err)
	}
	return n
}

func (f *sourceFixture) lastActivity() string {
	f.t.Helper()
	var s string
	if err := f.pool.QueryRow(context.Background(), `select summary from activity order by id desc limit 1`).Scan(&s); err != nil {
		f.t.Fatal(err)
	}
	return s
}

func (f *sourceFixture) setGit(svc uuid.UUID, git map[string]any) error {
	_, err := f.exec(as(tenancy.RoleDeveloper), "service.set_source", map[string]any{"serviceId": svc, "git": git})
	return err
}

func (f *sourceFixture) switchTo(svc uuid.UUID, to string) error {
	_, err := f.exec(as(tenancy.RoleDeveloper), "service.switch_source", map[string]any{"serviceId": svc, "to": to})
	return err
}

// invalid is the message of a refusal a person can act on.
func invalid(t *testing.T, err error) string {
	t.Helper()
	var inv *actions.InvalidError
	if !errors.As(err, &inv) {
		t.Fatalf("err = %v, want a refusal with a message", err)
	}
	return inv.Error()
}

func TestSource_SwitchKeepsBothAndChangesNothingRunning(t *testing.T) {
	f := sourceSetup(t)
	before := f.running(f.svc)
	if s := f.get(f.svc); s.Source.Active != "registry" || s.Source.Registry.Image != "ghcr.io/org/booking-api" || s.Source.Registry.Tag != "v1.4.2" || s.Source.Git.RepoID != 0 {
		t.Fatalf("a new service's source = %+v", s.Source)
	}

	err := f.setGit(f.svc, map[string]any{"installationId": 42, "repoId": 7, "dockerfile": "docker/Dockerfile.api", "watchPaths": []string{" api/** ", "", "shared/**"},
		"buildArgs": map[string]string{"NODE_ENV": "production"}, "secretBuildArgs": []string{"NPM_TOKEN"}, "fullName": "someone-else/secret"})
	if err != nil {
		t.Fatal(err)
	}
	// Saving the Git source does not make it active, and does not ask GitHub.
	s := f.get(f.svc)
	want := services.GitSource{InstallationID: 42, RepoID: 7, FullName: "harbourpine/booking", Dockerfile: "docker/Dockerfile.api", Context: ".",
		WatchPaths: []string{"api/**", "shared/**"}, BuildArgs: map[string]string{"NODE_ENV": "production"}, SecretBuildArgs: []string{"NPM_TOKEN"}}
	if s.Source.Active != "registry" || !reflect.DeepEqual(s.Source.Git, want) {
		t.Fatalf("after saving the Git source = %+v", s.Source)
	}
	if len(f.repos.calls) != 0 {
		t.Fatalf("saving asked GitHub: %v", f.repos.calls)
	}

	if err := f.switchTo(f.svc, "git"); err != nil {
		t.Fatal(err)
	}
	s = f.get(f.svc)
	if s.Source.Active != "git" || !reflect.DeepEqual(s.Source.Git, want) || s.Source.Registry.Image != "ghcr.io/org/booking-api" || s.Source.Registry.Tag != "v1.4.2" {
		t.Fatalf("after switching = %+v", s.Source)
	}
	// Nothing that runs changed, and nothing was started.
	if after := f.running(f.svc); after != before {
		t.Fatalf("switching changed what runs:\n before %s\n after  %s", before, after)
	}
	if f.count("deployments") != 0 || f.count("job_runs") != 0 || f.count("trigger_events") != 0 {
		t.Fatalf("switching started something: %d deployments, %d jobs, %d triggers", f.count("deployments"), f.count("job_runs"), f.count("trigger_events"))
	}
	if got := f.lastActivity(); got != "Switched booking-api to build from Git (harbourpine/booking, main). Nothing changed yet: deploy to use it." {
		t.Fatalf("activity = %q", got)
	}
	// A viewer cannot switch; a database has no source to switch.
	if _, err := f.exec(as(tenancy.RoleViewer), "service.switch_source", map[string]any{"serviceId": f.svc, "to": "registry"}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("viewer = %v, want forbidden", err)
	}
	if _, err := f.pool.Exec(context.Background(), `update services set kind = 'database' where id = $1`, f.svc); err != nil {
		t.Fatal(err)
	}
	if msg := invalid(t, f.switchTo(f.svc, "registry")); !strings.Contains(msg, "This is a database") {
		t.Fatalf("a database = %q", msg)
	}
}

func TestSource_SwitchToGitChecksRepoAndDockerfile(t *testing.T) {
	f := sourceSetup(t)
	ctx := context.Background()
	// Nothing to build yet.
	if msg := invalid(t, f.switchTo(f.svc, "git")); !strings.Contains(msg, "Choose a repository") {
		t.Fatalf("no repository = %q", msg)
	}

	// The Dockerfile is not on the branch.
	if err := f.setGit(f.svc, map[string]any{"installationId": 42, "repoId": 7, "dockerfile": "docker/Dockerfile.web"}); err != nil {
		t.Fatal(err)
	}
	if msg := invalid(t, f.switchTo(f.svc, "git")); msg != "docker/Dockerfile.web was not found on main in harbourpine/booking." {
		t.Fatalf("missing Dockerfile = %q", msg)
	}
	if f.repos.calls[0] != "42 harbourpine/booking@main:docker/Dockerfile.web" {
		t.Fatalf("asked GitHub %v", f.repos.calls)
	}
	if s := f.get(f.svc); s.Source.Active != "registry" {
		t.Fatal("a failed check still switched the source")
	}

	// The branch the environment follows is not in the repository.
	if _, err := f.exec(as(tenancy.RoleAdmin), "environment.set_branch", map[string]any{"environmentId": f.env, "branch": "release"}); err != nil {
		t.Fatal(err)
	}
	if msg := invalid(t, f.switchTo(f.svc, "git")); !strings.Contains(msg, "The branch release was not found in harbourpine/booking") {
		t.Fatalf("missing branch = %q", msg)
	}
	if _, err := f.exec(as(tenancy.RoleAdmin), "environment.set_branch", map[string]any{"environmentId": f.env, "branch": "main"}); err != nil {
		t.Fatal(err)
	}

	// The repository cannot be read at all.
	f.repos.files = map[string]bool{}
	if msg := invalid(t, f.switchTo(f.svc, "git")); !strings.Contains(msg, "cannot read harbourpine/booking") {
		t.Fatalf("unreadable repository = %q", msg)
	}
	// GitHub took the app's access away.
	f.repos.err = fmt.Errorf("%w: 404", github.ErrAccessRemoved)
	if msg := invalid(t, f.switchTo(f.svc, "git")); !strings.Contains(msg, "GitHub access was removed") {
		t.Fatalf("access removed = %q", msg)
	}
	// GitHub is unreachable: say so, do not switch on a guess.
	f.repos.err = errors.New("dial tcp: connection refused")
	if msg := invalid(t, f.switchTo(f.svc, "git")); !strings.Contains(msg, "GitHub could not be reached") || strings.Contains(msg, "dial tcp") {
		t.Fatalf("GitHub down = %q", msg)
	}
	if s := f.get(f.svc); s.Source.Active != "registry" {
		t.Fatal("a failed check still switched the source")
	}

	// What can be saved as a Git source at all.
	other, _ := tenancy.NewStore(f.pool).CreateWorkspace(ctx, f.pool, "Other")
	f.install(other.ID, 43, "someone-else")
	f.repo(43, 9, "someone-else/secret")
	if err := f.setGit(f.svc, map[string]any{"installationId": 43, "repoId": 9}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("another workspace's installation = %v, want not found", err)
	}
	if msg := invalid(t, f.setGit(f.svc, map[string]any{"installationId": 42, "repoId": 99})); !strings.Contains(msg, "Add the repository") {
		t.Fatalf("a repository the app does not cover = %q", msg)
	}
	for _, bad := range []map[string]any{
		{"dockerfile": "../Dockerfile"},
		{"dockerfile": "/etc/passwd"},
		{"dockerfile": "docker\\Dockerfile"},
		{"context": "../.."},
		{"context": "/"},
		{"watchPaths": []string{"api/[**"}},
		{"buildArgs": map[string]string{"NODE ENV": "x"}},
		{"secretBuildArgs": []string{"npm-token"}},
	} {
		in := map[string]any{"installationId": 42, "repoId": 7}
		for k, v := range bad {
			in[k] = v
		}
		if err := f.setGit(f.svc, in); err == nil {
			t.Fatalf("%v was saved", bad)
		} else {
			invalid(t, err)
		}
	}
	if s := f.get(f.svc); s.Source.Git.Dockerfile != "docker/Dockerfile.web" {
		t.Fatalf("a refused change was saved: %+v", s.Source.Git)
	}
}

func TestSource_SwitchBackLosesNothing(t *testing.T) {
	f := sourceSetup(t)
	wait := false
	if err := f.setGit(f.svc, map[string]any{"installationId": 42, "repoId": 7, "context": "api", "watchPaths": []string{"api/**"}, "waitForChecks": wait}); err != nil {
		t.Fatal(err)
	}
	if err := f.switchTo(f.svc, "git"); err != nil {
		t.Fatal(err)
	}
	git := f.get(f.svc).Source.Git
	if git.Dockerfile != "Dockerfile" || git.Context != "api" || git.WaitForChecks == nil || *git.WaitForChecks {
		t.Fatalf("the Git source = %+v", git)
	}
	// Already there.
	if msg := invalid(t, f.switchTo(f.svc, "git")); !strings.Contains(msg, "already builds from Git") {
		t.Fatalf("switching to the active source = %q", msg)
	}

	before := f.running(f.svc)
	asked := len(f.repos.calls)
	if err := f.switchTo(f.svc, "registry"); err != nil {
		t.Fatal(err)
	}
	s := f.get(f.svc)
	if s.Source.Active != "registry" || !reflect.DeepEqual(s.Source.Git, git) || s.Source.Registry.Image != "ghcr.io/org/booking-api" || s.Source.Registry.Tag != "v1.4.2" {
		t.Fatalf("after switching back = %+v", s.Source)
	}
	if f.running(f.svc) != before || f.count("deployments") != 0 {
		t.Fatal("switching back changed what runs")
	}
	if len(f.repos.calls) != asked {
		t.Fatal("switching back to a registry image asked GitHub")
	}
	if got := f.lastActivity(); got != "Switched booking-api to an image from a registry (ghcr.io/org/booking-api:v1.4.2). Nothing changed yet: deploy to use it." {
		t.Fatalf("activity = %q", got)
	}

	// The registry side can be changed while Git is active, and the other way round.
	if err := f.switchTo(f.svc, "git"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(as(tenancy.RoleDeveloper), "service.set_source", map[string]any{"serviceId": f.svc, "registry": map[string]any{"image": "ghcr.io/org/booking-api", "tag": "v1.5.0"}}); err != nil {
		t.Fatal(err)
	}
	s = f.get(f.svc)
	if s.Source.Active != "git" || s.Source.Registry.Tag != "v1.5.0" || !reflect.DeepEqual(s.Source.Git, git) || s.LiveTag != "v1.4.2" {
		t.Fatalf("after changing the registry side = %+v (live %s)", s.Source, s.LiveTag)
	}
	if msg := invalid(t, f.switchTo(f.svc, "svn")); !strings.Contains(msg, "registry or git") {
		t.Fatalf("an unknown source = %q", msg)
	}
	if _, err := f.exec(as(tenancy.RoleDeveloper), "service.set_source", map[string]any{"serviceId": f.svc}); err == nil {
		t.Fatal("a change with neither source was accepted")
	}
}

func TestSource_AccessLostShowsOnService(t *testing.T) {
	f := sourceSetup(t)
	ctx := context.Background()
	f.install(f.ws, 50, "elsewhere")
	f.repo(50, 70, "elsewhere/site")
	mk := func(name string, inst, repo int64) uuid.UUID {
		out, err := f.create(as(tenancy.RoleDeveloper), name, nil)
		if err != nil {
			t.Fatal(err)
		}
		id := out["id"].(uuid.UUID)
		if err := f.setGit(id, map[string]any{"installationId": inst, "repoId": repo}); err != nil {
			t.Fatal(err)
		}
		return id
	}
	if err := f.setGit(f.svc, map[string]any{"installationId": 42, "repoId": 7}); err != nil {
		t.Fatal(err)
	}
	payroll, site, plain := mk("payroll", 42, 8), mk("site", 50, 70), f.must("worker")
	lost := func(id uuid.UUID) bool { return f.get(id).SourceAccessLostAt != nil }

	// One repository was taken out of the installation.
	if err := services.SourceAccessLost(ctx, f.pool, 42, 7); err != nil {
		t.Fatal(err)
	}
	if !lost(f.svc) || lost(payroll) || lost(site) || lost(plain) {
		t.Fatalf("after losing repository 7: booking %v payroll %v site %v plain %v", lost(f.svc), lost(payroll), lost(site), lost(plain))
	}
	first := *f.get(f.svc).SourceAccessLostAt

	// The whole app was uninstalled: every service on it, and the first
	// loss keeps its time.
	if err := services.SourceAccessLost(ctx, f.pool, 42, 0); err != nil {
		t.Fatal(err)
	}
	if !lost(f.svc) || !lost(payroll) || lost(site) || lost(plain) {
		t.Fatalf("after losing installation 42: booking %v payroll %v site %v", lost(f.svc), lost(payroll), lost(site))
	}
	if !f.get(f.svc).SourceAccessLostAt.Equal(first) {
		t.Fatal("a second loss moved the time of the first")
	}
	// Switching to Git while access is gone is refused by GitHub's answer, and the mark stays.
	f.repos.err = fmt.Errorf("%w: 404", github.ErrAccessRemoved)
	if err := f.switchTo(f.svc, "git"); err == nil || !lost(f.svc) {
		t.Fatalf("switch without access = %v, lost %v", err, lost(f.svc))
	}
	f.repos.err = nil

	// Access came back for one repository only; payroll's is still removed.
	if _, err := f.pool.Exec(ctx, `update github_repositories set removed_at = now() where repo_id = 8`); err != nil {
		t.Fatal(err)
	}
	if err := services.SourceAccessRestored(ctx, f.pool, 42, 0); err != nil {
		t.Fatal(err)
	}
	if lost(f.svc) || !lost(payroll) {
		t.Fatalf("after access came back: booking %v payroll %v", lost(f.svc), lost(payroll))
	}
	// A removed repository cannot be chosen again until it is back.
	if msg := invalid(t, f.setGit(payroll, map[string]any{"installationId": 42, "repoId": 8})); !strings.Contains(msg, "Add the repository") {
		t.Fatalf("a removed repository = %q", msg)
	}
	if _, err := f.pool.Exec(ctx, `update github_repositories set removed_at = null where repo_id = 8`); err != nil {
		t.Fatal(err)
	}
	// Choosing a repository the app can read again, or a switch GitHub answers, clears the mark.
	if err := f.setGit(payroll, map[string]any{"installationId": 42, "repoId": 8}); err != nil || lost(payroll) {
		t.Fatalf("saving a readable repository = %v, lost %v", err, lost(payroll))
	}
	_ = services.SourceAccessLost(ctx, f.pool, 42, 8)
	if err := f.switchTo(payroll, "git"); err != nil || lost(payroll) {
		t.Fatalf("a switch GitHub answered = %v, lost %v", err, lost(payroll))
	}
}

func (f *sourceFixture) must(name string) uuid.UUID {
	f.t.Helper()
	out, err := f.create(as(tenancy.RoleDeveloper), name, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return out["id"].(uuid.UUID)
}

func TestSource_EnvironmentBranch(t *testing.T) {
	f := sourceSetup(t)
	ctx := context.Background()
	branch := func() string {
		e, err := projects.GetEnvironment(ctx, f.pool, as(tenancy.RoleAdmin), f.ws, f.env)
		if err != nil {
			t.Fatal(err)
		}
		return e.GitBranch
	}
	if branch() != "main" {
		t.Fatalf("a new environment follows %q, want main", branch())
	}
	set := func(a actions.Actor, b string) error {
		_, err := f.exec(a, "environment.set_branch", map[string]any{"environmentId": f.env, "branch": b})
		return err
	}
	if err := set(as(tenancy.RoleAdmin), " refs/heads/release/2026 "); err != nil || branch() != "release/2026" {
		t.Fatalf("set = %v, branch %q", err, branch())
	}
	if got := f.lastActivity(); got != "Environment production of Booking now follows the branch release/2026" {
		t.Fatalf("activity = %q", got)
	}
	if err := set(as(tenancy.RoleDeveloper), "main"); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("developer = %v, want forbidden", err)
	}
	for _, bad := range []string{"", "a..b", "-x", "has space", "refs/tags/v1", "x.lock", "a//b", "trailing/", "ctl\x01", "a~1", "a:b", "@{u}", strings.Repeat("x", 300)} {
		if err := set(as(tenancy.RoleAdmin), bad); err == nil {
			t.Fatalf("branch %q was accepted", bad)
		} else {
			invalid(t, err)
		}
	}
	if branch() != "release/2026" {
		t.Fatalf("a refused branch was saved: %q", branch())
	}
	if err := set(as(tenancy.RoleAdmin), "release/2026"); err != nil {
		t.Fatalf("saving the same branch again = %v", err)
	}
}

// A Git source can build without a Dockerfile, with Railpack: switching to
// it checks the branch, not a Dockerfile, and says when a Dockerfile in the
// build folder will be ignored.
func TestSource_RailpackNeedsNoDockerfile(t *testing.T) {
	f := sourceSetup(t)
	if err := f.setGit(f.svc, map[string]any{"installationId": 42, "repoId": 8, "builder": "railpack", "context": "apps/web"}); err != nil {
		t.Fatal(err)
	}
	if err := f.switchTo(f.svc, "git"); err != nil {
		t.Fatalf("switching with Railpack and no Dockerfile: %v", err)
	}
	if s := f.get(f.svc); s.Source.Git.Builder != "railpack" {
		t.Fatalf("builder %q", s.Source.Git.Builder)
	}
	if a := f.lastActivity(); !strings.Contains(a, "Railpack") || strings.Contains(a, "ignored") {
		t.Fatalf("activity %q", a)
	}
	// With a Dockerfile in the build folder, the switch says it is ignored.
	_ = f.switchTo(f.svc, "registry")
	f.repos.files["harbourpine/payroll@main:apps/web/Dockerfile"] = true
	if err := f.switchTo(f.svc, "git"); err != nil {
		t.Fatal(err)
	}
	if a := f.lastActivity(); !strings.Contains(a, "The Dockerfile in apps/web is ignored") {
		t.Fatalf("activity %q", a)
	}
	if msg := invalid(t, f.setGit(f.svc, map[string]any{"installationId": 42, "repoId": 8, "builder": "nixpacks"})); !strings.Contains(msg, "Railpack") {
		t.Fatalf("an unknown builder = %q", msg)
	}
}

// #947: a part in a deploy group with no image repository that switches to
// an image gives the group its repository, so registry watching can start.
func TestSwitchToImageGivesTheGroupItsRepository(t *testing.T) {
	f := sourceSetup(t)
	dev := as(tenancy.RoleDeveloper)
	if err := f.setGit(f.svc, map[string]any{"installationId": 42, "repoId": 7, "dockerfile": "Dockerfile", "context": "."}); err != nil {
		t.Fatal(err)
	}
	if err := f.switchTo(f.svc, "git"); err != nil {
		t.Fatal(err)
	}
	g, err := f.exec(dev, "group.create", map[string]any{"environmentId": f.env, "name": "booking"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "service.set_group", map[string]any{"serviceId": f.svc, "groupId": g["id"]}); err != nil {
		t.Fatal(err)
	}
	if err := f.switchTo(f.svc, "registry"); err != nil {
		t.Fatal(err)
	}
	if x := groupOf(t, f.fixture, g["id"]); x.ImageRepo != "ghcr.io/org/booking-api" {
		t.Fatalf("image repository = %q", x.ImageRepo)
	}
	if a := f.lastActivity(); !strings.Contains(a, "The deploy group booking now takes its images from ghcr.io/org/booking-api") {
		t.Fatalf("activity = %q", a)
	}
	// A group that has one keeps it, and says so.
	if _, err := f.exec(dev, "group.update", map[string]any{"groupId": g["id"], "imageRepo": "ghcr.io/org/elsewhere"}); err != nil {
		t.Fatal(err)
	}
	if err := f.switchTo(f.svc, "git"); err != nil {
		t.Fatal(err)
	}
	if err := f.switchTo(f.svc, "registry"); err != nil {
		t.Fatal(err)
	}
	if x := groupOf(t, f.fixture, g["id"]); x.ImageRepo != "ghcr.io/org/elsewhere" {
		t.Fatalf("image repository = %q", x.ImageRepo)
	}
	if a := f.lastActivity(); !strings.Contains(a, "The deploy group booking takes its images from ghcr.io/org/elsewhere, not ghcr.io/org/booking-api") {
		t.Fatalf("activity = %q", a)
	}
}

// #887 (owner, 2026-11-28): an image pasted with its tag (or digest) has
// the tag moved to Version, and says so, instead of failing at deploy.
func TestSetSource_PastedTagMovesToVersion(t *testing.T) {
	f := sourceSetup(t)
	dev := as(tenancy.RoleDeveloper)
	set := func(image, tag string) error {
		_, err := f.exec(dev, "service.set_source", map[string]any{"serviceId": f.svc, "registry": map[string]any{"image": image, "tag": tag}})
		return err
	}
	for _, c := range []struct{ image, tag, wantImage, wantTag string }{
		{"ghcr.io/org/sise-app:latest", "latest", "ghcr.io/org/sise-app", "latest"},
		{"ghcr.io/org/sise-app:v2.1", "", "ghcr.io/org/sise-app", "v2.1"},
		{"localhost:5000/app:v3", "", "localhost:5000/app", "v3"},
		{"ghcr.io/org/sise-app@sha256:" + strings.Repeat("a", 64), "", "ghcr.io/org/sise-app", "latest@sha256:" + strings.Repeat("a", 64)},
	} {
		if err := set(c.image, c.tag); err != nil {
			t.Fatalf("%s: %v", c.image, err)
		}
		if s := f.get(f.svc); s.Image != c.wantImage || s.Tag != c.wantTag {
			t.Fatalf("%s: image %q tag %q", c.image, s.Image, s.Tag)
		}
	}
	if a := f.lastActivity(); !strings.Contains(a, "the tag in the image was moved to its version") {
		t.Fatalf("activity = %q", a)
	}
	// Two different tags: which one is meant is asked, nothing saved.
	if err := set("ghcr.io/org/sise-app:v2", "latest"); err == nil || !strings.Contains(err.Error(), "The image says v2 and Version says latest") {
		t.Fatalf("err = %v", err)
	}
}

// #2306: a list sent replaces the stored one: an entry has what it says, not
// what the one in its place had. What only a deploy says of a volume stays.
func TestUpdateSettings_AListSentIsReadAlone(t *testing.T) {
	f := sourceSetup(t)
	dev := as(tenancy.RoleDeveloper)
	kept := strings.Repeat("a", 64)
	if _, err := f.pool.Exec(context.Background(), `update services set settings = settings || jsonb_build_object(
		'volumes', jsonb_build_array(jsonb_build_object('name', 'a', 'path', '/a', 'readOnly', true), jsonb_build_object('name', 'b', 'path', '/b'),
			jsonb_build_object('name', $2::text, 'path', '/data', 'image', true, 'adopted', true)),
		'ports', '[{"host":53,"container":53,"proto":"udp"},{"host":8081,"container":80}]'::jsonb) where id = $1`, f.svc, kept); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(dev, "service.update_settings", map[string]any{"serviceId": f.svc, "settings": map[string]any{
		"volumes": []map[string]any{{"name": "b", "path": "/b"}, {"name": kept, "path": "/data"}},
		"ports":   []map[string]any{{"host": 8081, "container": 80}}}}); err != nil {
		t.Fatal(err)
	}
	s := f.get(f.svc).Settings
	if len(s.Volumes) != 2 || s.Volumes[0].Name != "b" || s.Volumes[0].ReadOnly || !s.Volumes[1].Image || !s.Volumes[1].Adopted {
		t.Fatalf("volumes = %+v", s.Volumes)
	}
	if len(s.Ports) != 1 || s.Ports[0].Proto == "udp" {
		t.Fatalf("ports = %+v", s.Ports)
	}
}

// #887: the dashboard's Image field saves through the settings, so a pasted
// tag is moved there too.
func TestUpdateSettings_PastedTagMovesToVersion(t *testing.T) {
	f := sourceSetup(t)
	dev := as(tenancy.RoleDeveloper)
	if _, err := f.exec(dev, "service.update_settings", map[string]any{"serviceId": f.svc, "image": "ghcr.io/org/sise-app:v4", "tag": ""}); err != nil {
		t.Fatal(err)
	}
	if s := f.get(f.svc); s.Image != "ghcr.io/org/sise-app" || s.Tag != "v4" {
		t.Fatalf("image %q tag %q", s.Image, s.Tag)
	}
	if _, err := f.exec(dev, "service.update_settings", map[string]any{"serviceId": f.svc, "image": "ghcr.io/org/sise-app:v4", "tag": "v5"}); err == nil {
		t.Fatal("two different tags were saved")
	}
}
