// Engine tests of an app's own PostgreSQL user that run the real
// databases.Users and databases.Automatic against the test database, with
// only the helper faked (#1867, #1871, #1873). The earlier tests stubbed the
// hook and the address, so they could not see how the rule for trusting a
// user behaves across deploys.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// userHelper answers the database user jobs like a helper: every job works,
// except a proof while notOnServer is set, which says what a helper says
// before the app is in its desired list.
type userHelper struct {
	mu          sync.Mutex
	notOnServer bool
	signInErr   string // a real reason a proof fails
}

func (h *userHelper) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	res := proto.JobResult{ID: j.ID, OK: true, DBUser: &proto.DBUserResult{}}
	if j.DBUser.Op == proto.DBUserProve && h.signInErr != "" {
		res.OK, res.DBUser.Error = false, h.signInErr
	} else if j.DBUser.Op == proto.DBUserProve && h.notOnServer {
		res.OK, res.DBUser.Error = false, proto.DBUserAppNotOnServer
	}
	return res, nil
}

// realUsers is an engine with the real users and addresses.
type realUsers struct {
	f     *fixture
	e     *deploys.Engine
	h     *fakeHelper
	users *databases.Users
	jobs  *userHelper
	db    uuid.UUID
	group uuid.UUID
	// autoCalls counts how often the engine read an address with a deploy's
	// trust (what the address refresh does), by part name.
	mu         sync.Mutex
	trustReads map[string]int
	// beforeMake and afterMake run around the hook, inside the deploy.
	beforeMake, afterMake func()
}

func newRealUsers(t *testing.T, f *fixture, withDB bool) *realUsers {
	t.Helper()
	ctx := context.Background()
	r := &realUsers{f: f, h: newHelper(), jobs: &userHelper{}, trustReads: map[string]int{}}
	databases.RegisterActions(f.reg, f.box)
	r.users = &databases.Users{Pool: f.pool, Box: f.box, Reg: f.reg, Jobs: r.jobs}
	auto := databases.Automatic(f.box)
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: r.h,
		Automatic: func(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
			if databases.TrustsForDeploy(ctx) {
				r.mu.Lock()
				r.trustReads[s.Name]++
				r.mu.Unlock()
			}
			return auto(ctx, q, s)
		},
		DBUsers: func(ctx context.Context, ws, app uuid.UUID, deploying []uuid.UUID) (bool, error) {
			if r.beforeMake != nil {
				r.beforeMake()
			}
			refresh, err := r.users.MakeForApp(ctx, ws, app, deploying...)
			if r.afterMake != nil {
				r.afterMake()
			}
			return refresh, err
		}})
	if err != nil {
		t.Fatal(err)
	}
	r.h.eng = e
	e.RegisterActions(f.reg)
	r.e = e
	if withDB {
		owner := dev
		owner.Role = tenancy.RoleOwner
		r.db = f.must(t, owner, "database.create", map[string]any{"environmentId": f.env, "name": "web-db", "engine": "postgres", "version": "18"})["id"].(uuid.UUID)
		f.must(t, owner, "database.link", map[string]any{"databaseId": r.db, "serviceIds": []uuid.UUID{f.web}})
	}
	r.group = f.group(t, []string{"php", "artisan", "migrate"}, f.web)
	return r
}

// deploy runs the group, staged changes included, and says how it went.
func (r *realUsers) deploy(t *testing.T) deploys.Deployment {
	t.Helper()
	d := r.f.deploy(t, r.e, deploys.Request{GroupID: &r.group, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusSucceeded {
		t.Fatalf("status = %s (%s: %s)", d.Status, d.FailedStep, d.Reason)
	}
	return d
}

// releaseUser is the user the release step of the deploy after the first
// jobs signed in as.
func (r *realUsers) releaseUser(t *testing.T, n int) string {
	t.Helper()
	urls := urlsOf(r.h, proto.JobRelease, "web")
	if len(urls) <= n {
		t.Fatalf("release steps = %d, want more than %d", len(urls), n)
	}
	u := strings.TrimPrefix(urls[n], "postgresql://")
	user, _, _ := strings.Cut(u, ":")
	return user
}

// A redeploy right after the first deploy, before the minute's loop proved
// the user, must still sign in as the app's own user (#1867). Neither a user
// never tried nor one whose only proof error is that the app was not on the
// server yet says the user is broken.
func TestDeploy_ARedeployBeforeTheProofKeepsTheAppsOwnUser(t *testing.T) {
	for _, c := range []struct {
		name string
		tick bool // the minute's loop tried to prove it, while the app was not on the server
	}{
		{name: "before the minute's loop ran"},
		{name: "after the loop found the app not on the server", tick: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t)
			r := newRealUsers(t, f, true)
			r.deploy(t)
			first := r.releaseUser(t, 0)
			if first == "app" {
				t.Fatal("the first deploy used the owner")
			}
			if c.tick {
				r.jobs.notOnServer = true
				if err := r.users.Tick(context.Background()); err != nil {
					t.Fatal(err)
				}
				var perr string
				_ = f.pool.QueryRow(context.Background(), `select proof_error from database_users where service_id = $1`, f.web).Scan(&perr)
				if perr == "" {
					t.Fatal("the loop recorded no proof error: the test does not cover the case")
				}
			}
			r.deploy(t)
			if got := r.releaseUser(t, 1); got != first {
				t.Fatalf("the redeploy's release step signed in as %q, want the app's own %q", got, first)
			}
			urls := urlsOf(r.h, proto.JobStart, "web")
			if u := urls[len(urls)-1]; !strings.HasPrefix(u, "postgresql://"+first+":") {
				t.Fatalf("the redeploy started the app with %q", u)
			}
		})
	}
}

// A user the minute's loop makes during a deploy, for a part that has run,
// whose proof fails for a real reason, is not the app's own: the deploy keeps
// the owner's address (#1868).
func TestDeploy_AUserMadeDuringTheDeployWhoseProofFailedKeepsTheOwner(t *testing.T) {
	f := setup(t)
	r := newRealUsers(t, f, true)
	r.deploy(t)
	if _, err := f.pool.Exec(context.Background(), `delete from database_users where service_id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	r.jobs.signInErr = "password authentication failed"
	r.beforeMake = func() {
		// The minute's loop makes the user now and its proof fails.
		if err := r.users.Tick(context.Background()); err != nil {
			t.Error(err)
		}
		r.beforeMake = nil
	}
	r.deploy(t)
	var perr string
	_ = f.pool.QueryRow(context.Background(), `select proof_error from database_users where service_id = $1`, f.web).Scan(&perr)
	if !strings.Contains(perr, "password authentication failed") {
		t.Fatalf("the loop did not make a failing user (proof error %q): the test does not cover the case", perr)
	}
	if got := r.releaseUser(t, 1); got != "app" {
		t.Fatalf("the release step signed in as %q, want the owner app", got)
	}
}

// The minute's loop proved the user between the deploy's plan and the moment
// its user is made: the plan holds the owner, so the address is read again
// (#1867).
func TestDeploy_AUserProvedAfterThePlanIsStillTaken(t *testing.T) {
	f := setup(t)
	r := newRealUsers(t, f, true)
	r.deploy(t)
	first := r.releaseUser(t, 0)
	r.beforeMake = func() {
		if _, err := f.pool.Exec(context.Background(), `update database_users set proof_at = now(), proved_at = now(), proof_error = '' where service_id = $1`, f.web); err != nil {
			t.Error(err)
		}
		r.beforeMake = nil
	}
	r.deploy(t)
	if got := r.releaseUser(t, 1); got != first {
		t.Fatalf("the release step signed in as %q, want the app's own %q", got, first)
	}
}

// A paused app is left out of what its server runs, so a proof of its user
// can only say "not on this server". That must not wipe a real failure the
// user had, or the next deploy trusts a broken user (#1867 review).
func TestDeploy_APausedAppDoesNotHideARealProofFailure(t *testing.T) {
	f := setup(t)
	r := newRealUsers(t, f, true)
	r.deploy(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update database_users set proof_error = 'password authentication failed', proof_at = now() - interval '1 hour', proved_at = null where service_id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	if _, err := f.pool.Exec(ctx, `update services set live_settings = jsonb_set(live_settings, '{paused}', 'true') where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	r.jobs.notOnServer = true
	if err := r.users.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var perr string
	_ = f.pool.QueryRow(ctx, `select proof_error from database_users where service_id = $1`, f.web).Scan(&perr)
	if !strings.Contains(perr, "password authentication failed") {
		t.Fatalf("the real failure was overwritten with %q", perr)
	}
	if _, err := f.pool.Exec(ctx, `update services set live_settings = jsonb_set(live_settings, '{paused}', 'false') where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	r.deploy(t)
	if got := r.releaseUser(t, 1); got != "app" {
		t.Fatalf("the deploy signed in as %q, want the owner app", got)
	}
}

// Only the PostgreSQL addresses change after a user is made: a linked
// Redis whose password is staged during the deploy keeps what the deploy
// planned (#1873).
func TestDeploy_OnlyThePostgresAddressIsRefreshed(t *testing.T) {
	f := setup(t)
	r := newRealUsers(t, f, true)
	owner := dev
	owner.Role = tenancy.RoleOwner
	cache := f.must(t, owner, "database.create", map[string]any{"environmentId": f.env, "name": "web-cache", "engine": "redis", "version": "8"})["id"].(uuid.UUID)
	f.must(t, owner, "database.link", map[string]any{"databaseId": cache, "serviceIds": []uuid.UUID{f.web}})
	r.beforeMake = func() {
		if err := variables.ReplaceNext(context.Background(), f.pool, f.box, f.ws, cache, "REDIS_CONFIG", "requirepass stagedmiddeploy\n"); err != nil {
			t.Error(err)
		}
		r.beforeMake = nil
	}
	r.deploy(t)
	for _, j := range r.h.jobs {
		if (j.Kind == proto.JobStart || j.Kind == proto.JobRelease) && j.Service.Name == "web" {
			if strings.Contains(j.Service.Env["REDIS_URL"], "stagedmiddeploy") {
				t.Fatalf("%s carried a Redis password staged during the deploy", j.Kind)
			}
		}
	}
	if got := r.releaseUser(t, 0); got == "app" {
		t.Fatal("the release step did not sign in as the app's own user")
	}
}

// Parts with no linked database are not planned a second time (#1871): the
// deploy reads no address with its trust for them.
func TestDeploy_APartWithNoDatabaseIsNotPlannedAgain(t *testing.T) {
	f := setup(t)
	r := newRealUsers(t, f, false)
	r.deploy(t)
	r.mu.Lock()
	defer r.mu.Unlock()
	if n := r.trustReads["web"]; n != 0 {
		t.Fatalf("web's address was read again %d time(s) for a part with no database", n)
	}
}

// Variables staged while a deploy runs do not enter it through the address
// refresh (#1873).
func TestDeploy_AVariableStagedDuringTheDeployDoesNotEnterIt(t *testing.T) {
	f := setup(t)
	r := newRealUsers(t, f, true)
	r.afterMake = func() {
		f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "LATE", "value": "staged-mid-deploy"})
		r.afterMake = nil
	}
	r.deploy(t)
	for _, j := range r.h.jobs {
		if j.Kind == proto.JobStart || j.Kind == proto.JobRelease {
			if v, ok := j.Service.Env["LATE"]; ok {
				t.Fatalf("%s of %s carried LATE=%s, staged after the deploy began", j.Kind, j.Service.Name, v)
			}
		}
	}
	if !slices.ContainsFunc(r.h.jobs, func(j proto.Job) bool { return j.Kind == proto.JobStart && j.Service.Name == "web" }) {
		t.Fatal("web never started")
	}
}

// An app that is not on its server (not paused) whose user had a real proof
// failure: Ensure sets the role and password again, so the failure is stale
// and the proof says only that the app is absent. The next deploy then takes
// the user, and the release step can run and put the app on the server
// (#1867 review).
func TestDeploy_AnAbsentAppsStaleFailureClears(t *testing.T) {
	f := setup(t)
	r := newRealUsers(t, f, true)
	r.deploy(t)
	first := r.releaseUser(t, 0)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `update database_users set proof_error = 'password authentication failed', proof_at = now() - interval '1 hour', proved_at = null where service_id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	r.jobs.notOnServer = true
	if err := r.users.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	var perr string
	_ = f.pool.QueryRow(ctx, `select proof_error from database_users where service_id = $1`, f.web).Scan(&perr)
	if !strings.HasPrefix(perr, "The app is not on this server yet") {
		t.Fatalf("proof error = %q, want the not-on-server words", perr)
	}
	r.deploy(t)
	if got := r.releaseUser(t, 1); got != first {
		t.Fatalf("the release step signed in as %q, want the app's own %q", got, first)
	}
}

// A release step or health check that fails while the address carries the
// app's own user that has never signed in says so (#1869), by name and never
// with its password. A proved user, or the owner's address, adds nothing.
func TestDeploy_AFailedStepSaysTheOwnUserIsNotProvedYet(t *testing.T) {
	for _, c := range []struct {
		name   string
		kind   string
		sql    string // changes the user before the deploy
		want   bool
		deploy int
	}{
		{name: "release step, user not proved yet", kind: "release", want: true},
		{name: "health check, user not proved yet", kind: "health", want: true},
		{name: "release step, user proved", kind: "release", sql: `proved_at = now(), proof_error = ''`},
		{name: "release step, owner's address after a real failure", kind: "release", sql: `proof_error = 'password authentication failed'`},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := setup(t)
			r := newRealUsers(t, f, true)
			ctx := context.Background()
			r.deploy(t) // makes the user, not proved
			if c.sql != "" {
				if _, err := f.pool.Exec(ctx, `update database_users set `+c.sql+` where service_id = $1`, f.web); err != nil {
					t.Fatal(err)
				}
			}
			r.h.failFor["web/"+c.kind] = "exited with code 1"
			d := r.f.deploy(t, r.e, deploys.Request{GroupID: &r.group, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
			if d.Status != deploys.StatusFailed {
				t.Fatalf("status = %s, want failed", d.Status)
			}
			var user string
			_ = f.pool.QueryRow(ctx, `select name from database_users where service_id = $1`, f.web).Scan(&user)
			note := "It uses its new own database user " + user + ", which has not been checked yet."
			if got := strings.Contains(d.Reason, note); got != c.want {
				t.Fatalf("reason = %q, note present = %v, want %v", d.Reason, got, c.want)
			}
			if !strings.Contains(d.Reason, "exited with code 1") {
				t.Fatalf("reason = %q lost the step's own error", d.Reason)
			}
		})
	}
}
