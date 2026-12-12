// Tests for each linked app its own user: made when linked (a free name, a
// sealed password, the address moving only once made and proved), an app
// that set its own address left alone (Review Focus 3), the hourly proof
// with its alert raised and cleared, and the user removed once the app no
// longer runs with it. No password reaches Activity.
package databases_test

import (
	"context"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// helper answers user jobs as a server would: taken names, and whether
// signing in works.
type helper struct {
	mu        sync.Mutex
	jobs      []proto.DBUserJob
	taken     map[string]bool
	signInErr string
	starting  bool // make, ensure and prove find PostgreSQL still starting up
	// needsDeploy makes a prove fail as the agent's does until the app is
	// in the server's desired list, which only its first deploy's switch
	// puts it in (#1825).
	needsDeploy bool
	dropErr     string
	offline     bool
	// made, when set, remembers the users made, so a second make of one
	// finds its name taken, as a server would; slow holds each job a while
	// before it is answered, so two callers overlap.
	made map[string]bool
	slow time.Duration
	// dbs, when set, are the server's databases: a make on databases not
	// kept finds one already there taken (SCHEMATA), as the helper does.
	dbs map[string]bool
	// ensureErr makes an ensure fail with it.
	ensureErr string
}

func (h *helper) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	h.mu.Lock()
	slow := h.slow
	h.mu.Unlock()
	time.Sleep(slow)
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.offline {
		return proto.JobResult{}, context.DeadlineExceeded
	}
	u := *j.DBUser
	h.jobs = append(h.jobs, u)
	res := proto.JobResult{ID: j.ID, OK: true, DBUser: &proto.DBUserResult{}}
	switch {
	case h.starting && u.Op != proto.DBUserDrop:
		res.OK, res.DBUser.Starting, res.Message = false, true, "starting"
	case u.Op == proto.DBUserMake && (h.taken[u.User] || h.made[u.User]):
		res.OK, res.DBUser.Taken, res.Message = false, true, "taken"
	case u.Op == proto.DBUserMake && h.dbs != nil && !u.KeptDatabases && slices.ContainsFunc(u.Databases, func(d string) bool { return h.dbs[d] }):
		res.OK, res.DBUser.Taken, res.Message = false, true, "a database of that name already exists"
	case u.Op == proto.DBUserMake && h.made != nil:
		h.made[u.User] = true
	case u.Op == proto.DBUserEnsure && h.ensureErr != "":
		res.OK, res.DBUser.Error = false, h.ensureErr
	case u.Op == proto.DBUserProve && h.needsDeploy:
		res.OK, res.DBUser.Error = false, proto.DBUserAppNotOnServer
	case u.Op == proto.DBUserProve && h.signInErr != "":
		res.OK, res.DBUser.Error = false, h.signInErr
	case u.Op == proto.DBUserDrop && h.dropErr != "":
		res.OK, res.DBUser.Error = false, h.dropErr
	}
	if res.OK && h.dbs != nil && (u.Op == proto.DBUserMake || u.Op == proto.DBUserEnsure) {
		for _, d := range u.Databases {
			h.dbs[d] = true
		}
	}
	return res, nil
}

func (h *helper) ops() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	var s []string
	for _, j := range h.jobs {
		s = append(s, j.Op+" "+j.User)
	}
	return strings.Join(s, ", ")
}

func (h *helper) reset() {
	h.mu.Lock()
	h.jobs = nil
	h.mu.Unlock()
}

// alertBook keeps the alerts open.
type alertBook struct {
	mu   sync.Mutex
	open map[string]alerts.Alert
}

func (a *alertBook) Raise(_ context.Context, x alerts.Alert) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.open[x.Kind+x.SubjectID.String()] = x
	return nil
}

func (a *alertBook) Clear(_ context.Context, _ *uuid.UUID, kind string, subject uuid.UUID) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.open, kind+subject.String())
	return nil
}

type usersWorld struct {
	*fixture
	h   *helper
	a   *alertBook
	u   *databases.Users
	now time.Time
	db  uuid.UUID
}

func newUsersWorld(t *testing.T) *usersWorld {
	t.Helper()
	f := setup(t)
	w := &usersWorld{fixture: f, h: &helper{taken: map[string]bool{}}, a: &alertBook{open: map[string]alerts.Alert{}}, now: time.Now()}
	w.u = &databases.Users{Pool: f.pool, Box: f.box, Reg: f.reg, Jobs: w.h, Alerts: w.a, Now: func() time.Time { return w.now }}
	w.db = f.db(t, "orders-db", "postgres", "18", nil)
	_, _ = f.pool.Exec(context.Background(), `update services set status = 'running' where id = any($1)`, []uuid.UUID{w.db, f.web})
	return w
}

func (w *usersWorld) tick(t *testing.T) {
	t.Helper()
	if err := w.u.Tick(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func (w *usersWorld) url(t *testing.T) string {
	t.Helper()
	ctx := context.Background()
	web, _ := services.Get(ctx, w.pool, admin, w.ws, w.web)
	auto, err := databases.Automatic(w.box)(ctx, w.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	return auto["DATABASE_URL"].Value
}

func (w *usersWorld) users(t *testing.T) []databases.AppUser {
	t.Helper()
	us, err := databases.UsersOf(context.Background(), w.pool, w.ws, w.db)
	if err != nil {
		t.Fatal(err)
	}
	return us
}

func TestLinkMakesTheAppsOwnUser(t *testing.T) {
	w := newUsersWorld(t)
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	if u := w.url(t); !strings.HasPrefix(u, "postgresql://app:") {
		t.Fatalf("before the user is made: %s", u)
	}
	w.tick(t)
	if got := w.h.ops(); got != "make shop_web, prove shop_web" {
		t.Fatalf("jobs = %s", got)
	}
	us := w.users(t)
	if len(us) != 1 || us[0].Name != "shop_web" || us[0].MadeAt == nil || us[0].ProvedAt == nil || !us[0].Active {
		t.Fatalf("users = %+v", us)
	}
	pw := w.h.jobs[0].Password
	if len(pw) != 32 || w.h.jobs[1].Password != pw || w.h.jobs[1].Host != "orders-db" || w.h.jobs[1].AppID != w.web.String() {
		t.Fatalf("jobs = %+v", w.h.jobs)
	}
	if u := w.url(t); u != "postgresql://shop_web:"+pw+"@orders-db:5432/app" {
		t.Fatalf("DATABASE_URL = %s", u)
	}
	var sealed []byte
	_ = w.pool.QueryRow(context.Background(), `select password_sealed from database_users`).Scan(&sealed)
	if strings.Contains(string(sealed), pw) {
		t.Fatal("the password is kept in the clear")
	}
	var all string
	_ = w.pool.QueryRow(context.Background(), `select string_agg(summary || detail::text, ' ') from activity`).Scan(&all)
	if !strings.Contains(all, "Made shop_web in orders-db, web’s own user. web signs in as it from its next deploy") || strings.Contains(all, pw) {
		t.Fatalf("activity = %s", all)
	}

	// Nothing more to do on the next minute; the proof comes back hourly.
	w.h.reset()
	w.tick(t)
	if got := w.h.ops(); got != "" {
		t.Fatalf("again = %s", got)
	}
	w.now = w.now.Add(61 * time.Minute)
	w.tick(t)
	if got := w.h.ops(); got != "prove shop_web" {
		t.Fatalf("an hour later = %s", got)
	}
}

func TestNameTakenInTheDatabase(t *testing.T) {
	w := newUsersWorld(t)
	w.h.taken["shop_web"] = true
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	if got := w.h.ops(); got != "make shop_web, make shop_web_2, prove shop_web_2" {
		t.Fatalf("jobs = %s", got)
	}
	if us := w.users(t); len(us) != 1 || us[0].Name != "shop_web_2" {
		t.Fatalf("users = %+v", us)
	}
}

func TestOwnAddressLeftAlone(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	if err := variables.Insert(ctx, w.pool, w.box, w.ws, w.env, &w.web, "DATABASE_URL", "postgresql://shop:x@old-host/shop", variables.Meta{Secret: true}); err != nil {
		t.Fatal(err)
	}
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	if got := w.h.ops(); got != "" || len(w.users(t)) != 0 {
		t.Fatalf("an app with its own address got a user: %s", got)
	}
	own, err := databases.SetsOwnAddress(ctx, w.pool, w.ws, w.web, "DATABASE_URL")
	if err != nil || !own {
		t.Fatalf("own address = %v %v", own, err)
	}
}

func TestProofFailsThenPasses(t *testing.T) {
	w := newUsersWorld(t)
	w.h.signInErr = "password authentication failed for user \"shop_web\""
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	if got := w.h.ops(); got != "make shop_web, prove shop_web, ensure shop_web, prove shop_web" {
		t.Fatalf("jobs = %s", got)
	}
	us := w.users(t)
	if us[0].ProvedAt != nil || !strings.Contains(us[0].ProofError, "password authentication failed") {
		t.Fatalf("user = %+v", us[0])
	}
	// Never proved: the app keeps the shared user.
	if u := w.url(t); !strings.HasPrefix(u, "postgresql://app:") {
		t.Fatalf("DATABASE_URL moved before a proof: %s", u)
	}
	// A first failure is shown on the user, not alerted: a start or a restart
	// is gone by the next try (#909).
	if len(w.a.open) != 0 {
		t.Fatalf("alert on the first failure: %+v", w.a.open)
	}
	// Tried again after 5 minutes, not before.
	w.h.reset()
	w.now = w.now.Add(2 * time.Minute)
	w.tick(t)
	if got := w.h.ops(); got != "" {
		t.Fatalf("too soon: %s", got)
	}
	// Still failing at the second try: now it is an outage.
	w.now = w.now.Add(4 * time.Minute)
	w.tick(t)
	a, ok := w.a.open[alerts.KindDatabaseSignIn+w.web.String()]
	if !ok || a.Severity != alerts.Outage || !strings.Contains(a.What, "could not sign in to orders-db as shop_web") || !strings.Contains(a.Todo, "Try again") {
		t.Fatalf("alert = %+v", w.a.open)
	}
	w.h.reset()
	w.h.signInErr = ""
	w.now = w.now.Add(6 * time.Minute)
	w.tick(t)
	if got := w.h.ops(); got != "prove shop_web" || len(w.a.open) != 0 || w.users(t)[0].ProvedAt == nil {
		t.Fatalf("passing again: %s %+v", got, w.a.open)
	}
	if u := w.url(t); !strings.HasPrefix(u, "postgresql://shop_web:") {
		t.Fatalf("DATABASE_URL after the proof: %s", u)
	}
}

func TestUnlinkRemovesOnceUnused(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}, "unlink": true})
	w.h.reset()
	w.tick(t)
	// Its running copies still use it until their next deploy.
	if got := w.h.ops(); got != "" {
		t.Fatalf("removed while the app runs with it: %s", got)
	}
	if us := w.users(t); len(us) != 1 || us[0].UnlinkedAt == nil {
		t.Fatalf("users = %+v", us)
	}
	_, _ = w.pool.Exec(ctx, `update services set status = 'stopped' where id = $1`, w.web)
	w.tick(t)
	if got := w.h.ops(); got != "drop shop_web" || len(w.users(t)) != 0 {
		t.Fatalf("jobs = %s, users = %+v", got, w.users(t))
	}
	var s string
	_ = w.pool.QueryRow(ctx, `select summary from activity where action = 'database.user.removed'`).Scan(&s)
	if s != "Removed shop_web from orders-db: web no longer uses it." {
		t.Fatalf("activity = %q", s)
	}
}

func TestRedisAndStoppedDatabasesGetNoUsers(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	cache := w.fixture.db(t, "cache", "redis", "8", nil)
	_, _ = w.pool.Exec(ctx, `update services set status = 'running' where id = $1`, cache)
	_, _ = w.pool.Exec(ctx, `update services set status = 'stopped' where id = $1`, w.db)
	w.must(t, admin, "database.link", map[string]any{"databaseId": cache, "serviceIds": []uuid.UUID{w.web}})
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	if got := w.h.ops(); got != "" {
		t.Fatalf("jobs = %s", got)
	}
	// The server offline: nothing recorded as failed, tried again later.
	_, _ = w.pool.Exec(ctx, `update services set status = 'running' where id = $1`, w.db)
	w.h.offline = true
	_ = w.u.Tick(ctx)
	if us := w.users(t); len(us) != 1 || us[0].MadeAt != nil {
		t.Fatalf("users = %+v", us)
	}
	w.h.offline = false
	w.now = w.now.Add(6 * time.Minute)
	w.tick(t)
	if us := w.users(t); us[0].MadeAt == nil || us[0].ProvedAt == nil {
		t.Fatalf("after the server came back: %+v", us)
	}
}

// A database that is still starting up (its first start or a restart) is
// not a user that failed: nothing is recorded or alerted, and the next
// minute tries again (#909).
func TestStartingDatabaseIsNotAFailure(t *testing.T) {
	w := newUsersWorld(t)
	w.h.starting = true
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	w.now = w.now.Add(10 * time.Minute)
	w.tick(t)
	if len(w.a.open) != 0 {
		t.Fatalf("alert while starting: %+v", w.a.open)
	}
	for _, u := range w.users(t) {
		if u.ProofError != "" || u.ProvedAt != nil {
			t.Fatalf("user = %+v", u)
		}
	}
	w.h.starting = false
	w.now = w.now.Add(time.Minute)
	w.tick(t)
	us := w.users(t)
	if len(us) != 1 || us[0].MadeAt == nil || us[0].ProvedAt == nil || len(w.a.open) != 0 {
		t.Fatalf("after it started: %+v %+v", us, w.a.open)
	}
}

// Try again puts the user back and signs in now: a failure is alerted at
// once and comes back with its reason; a pass clears it.
func TestTryAgain(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	w.h.signInErr = "The database did not accept the user's password."
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	w.h.reset()
	err := w.u.Retry(ctx, w.ws, w.db, w.web)
	if err == nil || !strings.Contains(err.Error(), "did not accept") {
		t.Fatalf("a failed try = %v", err)
	}
	if got := w.h.ops(); got != "ensure shop_web, prove shop_web, ensure shop_web, prove shop_web" {
		t.Fatalf("jobs = %s", got)
	}
	if _, ok := w.a.open[alerts.KindDatabaseSignIn+w.web.String()]; !ok {
		t.Fatal("no alert after a failed Try again")
	}
	w.h.signInErr = ""
	if err := w.u.Retry(ctx, w.ws, w.db, w.web); err != nil {
		t.Fatalf("a passing try = %v", err)
	}
	if len(w.a.open) != 0 || w.users(t)[0].ProvedAt == nil || w.users(t)[0].ProofError != "" {
		t.Fatalf("after a pass: %+v %+v", w.a.open, w.users(t))
	}
	w.h.starting = true
	if err := w.u.Retry(ctx, w.ws, w.db, w.web); err == nil || !strings.Contains(err.Error(), "still starting up") {
		t.Fatalf("while starting = %v", err)
	}
}

// Try again can run at the same moment as the once-a-minute loop (here, many
// at once): the one that loses the race for the user's row is not an error,
// and never shows the database's own "duplicate key" text (#931).
func TestTryAgain_ARaceForTheUsersRowIsNotAnError(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	const n = 12
	errs := make([]error, n)
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			errs[i] = w.u.Retry(ctx, w.ws, w.db, w.web)
		}()
	}
	close(start)
	wg.Wait()
	for _, err := range errs {
		if err != nil && (strings.Contains(err.Error(), "duplicate key") || strings.Contains(err.Error(), "SQLSTATE")) {
			t.Fatalf("a lost race showed the database's error: %v", err)
		}
	}
	if us := w.users(t); len(us) != 1 {
		t.Fatalf("users = %+v, want exactly one", us)
	}
}

// Two callers pick the same user name at the same moment (#957): the first
// to commit wins the name; the other must pick again and end with a working
// user of its own, never a quiet "nothing to do" with no user at all. The
// winner is held open in a transaction so the clash is certain, not a race.
func TestUserNameClashPicksAgain(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	api := w.must(t, admin, "service.create", map[string]any{"environmentId": w.env, "name": "api", "image": "app"})["id"].(uuid.UUID)
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})

	// api's caller has inserted shop_web (the name web is about to pick) but
	// has not committed yet.
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed)
		values ($1, $2, $3, $4, 'shop_web', '\x00')`, uuid.Must(uuid.NewV7()), w.ws, w.db, api); err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- w.u.Retry(ctx, w.ws, w.db, w.web) }()
	// Wait until web's insert is waiting on api's row.
	deadline := time.Now().Add(20 * time.Second)
	for {
		var waiting int
		_ = w.pool.QueryRow(ctx, `select count(*) from pg_stat_activity where wait_event_type = 'Lock' and datname = current_database()`).Scan(&waiting)
		if waiting > 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the second caller never waited for the first")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("the loser of the clash = %v", err)
	}
	var name string
	var made bool
	if err := w.pool.QueryRow(ctx, `select name, made_at is not null from database_users where service_id = $1 and active`, w.web).Scan(&name, &made); err != nil {
		t.Fatalf("web has no user after the clash: %v", err)
	}
	if name != "shop_web_2" || !made {
		t.Fatalf("web's user = %s (made %v), want shop_web_2 made", name, made)
	}
}

// A deploy makes an app's PostgreSQL user before its release step (#1825)
// and trusts it for that deploy though no proof can pass before the app's
// first switch (the agent proves from the app's network, which exists only
// once the app is in the server's desired list). Anything else keeps the old
// way: the owner's address, with the error said.
func TestMakeForAppMakesAUserThatIsTrustedForTheDeploy(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	_, _ = w.pool.Exec(ctx, `update services set status = 'new' where id = $1`, w.db) // a new database
	if _, err := w.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, w.db, w.web); err != nil {
		t.Fatal(err)
	}
	w.h.needsDeploy = true
	if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err != nil {
		t.Fatal(err)
	}
	if got := w.h.ops(); got != "make shop_web" {
		t.Fatalf("jobs = %s, want only the make (a proof cannot pass before the first switch)", got)
	}
	trusted := func(c context.Context) string {
		web, _ := services.Get(c, w.pool, admin, w.ws, w.web)
		auto, err := databases.Automatic(w.box)(c, w.pool, web)
		if err != nil {
			t.Fatal(err)
		}
		return auto["DATABASE_URL"].Value
	}
	if u := trusted(databases.TrustForDeploy(ctx)); !strings.HasPrefix(u, "postgresql://shop_web:") {
		t.Fatalf("the deploy's address = %s", u)
	}
	if u := trusted(ctx); !strings.HasPrefix(u, "postgresql://app:") {
		t.Fatalf("outside the deploy, until proved = %s", u)
	}
	// A part that has run before does not take a user whose proof failed for
	// a real reason, made before the deploy or in it (#1868).
	_, _ = w.pool.Exec(ctx, `update services set live_settings = '{}', live_tag = 'v1' where id = $1`, w.web)
	_, _ = w.pool.Exec(ctx, `update database_users set proof_error = 'password authentication failed' where service_id = $1`, w.web)
	if u := trusted(databases.TrustForDeploy(ctx)); !strings.HasPrefix(u, "postgresql://app:") {
		t.Fatalf("a user made before the deploy, never proved = %s", u)
	}
	// Once the app is on the server the minute's loop proves it.
	w.h.needsDeploy = false
	_, _ = w.pool.Exec(ctx, `update services set status = 'running' where id = $1`, w.db)
	w.now = w.now.Add(time.Minute)
	_ = w.u.Tick(ctx)
	if u := w.url(t); !strings.HasPrefix(u, "postgresql://shop_web:") {
		t.Fatalf("after the proof = %s", u)
	}
}

// A user that exists but never proved is taken by the deploy when the only
// thing against it is that the app was not on the server to prove it from
// (#1825, #1867): no job is sent. A part never deployed (a new part linked to
// a running database, whose user the minute's loop made while the app was not
// on the server) gets the user for its first deploy, whoever made it.
func TestMakeForAppUnprovedUser(t *testing.T) {
	for _, c := range []struct {
		name     string
		deployed bool
		want     string
	}{
		{name: "a part that has run before gets it too", deployed: true, want: "postgresql://shop_web:"},
		{name: "a part never deployed gets its own user", want: "postgresql://shop_web:"},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newUsersWorld(t)
			ctx := context.Background()
			w.h.needsDeploy = true
			w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
			w.tick(t) // made, its proof fails: the app is not on the server
			if us := w.users(t); len(us) != 1 || us[0].MadeAt == nil || us[0].ProvedAt != nil || us[0].ProofError == "" {
				t.Fatalf("users = %+v", us)
			}
			if c.deployed {
				_, _ = w.pool.Exec(ctx, `update services set live_settings = '{}', live_tag = 'v1' where id = $1`, w.web)
			} else {
				_, _ = w.pool.Exec(ctx, `update services set live_settings = null, live_tag = '' where id = $1`, w.web)
			}
			w.h.reset()
			if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err != nil || w.h.ops() != "" {
				t.Fatalf("err %v, jobs %q", err, w.h.ops())
			}
			web, _ := services.Get(ctx, w.pool, admin, w.ws, w.web)
			dctx := databases.TrustForDeploy(ctx)
			auto, _ := databases.Automatic(w.box)(dctx, w.pool, web)
			if u := auto["DATABASE_URL"].Value; !strings.HasPrefix(u, c.want) {
				t.Fatalf("address = %s, want %s", u, c.want)
			}
			// Outside a deploy nothing is trusted before its proof.
			auto, _ = databases.Automatic(w.box)(ctx, w.pool, web)
			if u := auto["DATABASE_URL"].Value; !strings.HasPrefix(u, "postgresql://app:") {
				t.Fatalf("outside a deploy: %s", u)
			}
		})
	}
}

// A make that fails (the database still starting up after the helper's
// wait) is an error for the deploy to warn about, and the address stays the
// owner's.
func TestMakeForAppFailureFallsBackToTheOwner(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, w.db, w.web); err != nil {
		t.Fatal(err)
	}
	w.h.starting = true
	if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err == nil || !strings.Contains(err.Error(), "starting up") {
		t.Fatalf("err = %v", err)
	}
	web, _ := services.Get(ctx, w.pool, admin, w.ws, w.web)
	auto, _ := databases.Automatic(w.box)(databases.TrustForDeploy(ctx), w.pool, web)
	if u := auto["DATABASE_URL"].Value; !strings.HasPrefix(u, "postgresql://app:") {
		t.Fatalf("address = %s", u)
	}
}

func TestMakeForAppLeavesAnOwnPostgresAddressAlone(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	if _, err := w.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, w.db, w.web); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, w.pool, w.box, w.ws, w.env, &w.web, "DATABASE_URL", "postgresql://me:pw@elsewhere/db", variables.Meta{Secret: true}); err != nil {
		t.Fatal(err)
	}
	if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err != nil || w.h.ops() != "" {
		t.Fatalf("own address: %v, jobs %q", err, w.h.ops())
	}
}

// Which made but unproved users a deploy trusts (#1867, #1868). Only a user
// the proof could not test, or has not tried, counts; one whose proof failed
// for a real reason does not, however late it was made, for a part that has
// run before: the owner would have worked where it fails.
func TestOwnUserTrustForADeploy(t *testing.T) {
	notOnServer := strings.TrimSuffix(proto.DBUserAppNotOnServer, ".")
	for _, c := range []struct {
		name     string
		deployed bool
		sql      string
		own      bool
	}{
		{name: "never tried", deployed: true, sql: `proof_error = ''`, own: true},
		{name: "the app was not on the server", deployed: true, sql: `proof_error = '` + notOnServer + `'`, own: true},
		{name: "the proof could not try signing in", deployed: true, sql: `proof_error = 'Could not try signing in: docker exec failed'`, own: true},
		{name: "the database was not on the server", deployed: true, sql: `proof_error = '` + strings.TrimSuffix(proto.DBUserDatabaseNotOnServer, ".") + `'`, own: true},
		{name: "the app had no private network", deployed: true, sql: `proof_error = '` + strings.TrimSuffix(proto.DBUserAppNoNetwork, ".") + `'`, own: true},
		{name: "a real failure", deployed: true, sql: `proof_error = 'password authentication failed'`},
		{name: "a real failure of a user made during the deploy", deployed: true,
			sql: `proof_error = 'password authentication failed', made_at = now() + interval '1 hour'`},
		{name: "proved once, failing now", deployed: true, sql: `proof_error = 'timed out', proved_at = now()`, own: true},
		{name: "a part never deployed takes it whatever the error", sql: `proof_error = 'password authentication failed'`, own: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newUsersWorld(t)
			ctx := context.Background()
			w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
			w.h.needsDeploy = true
			w.tick(t)
			if c.deployed {
				_, _ = w.pool.Exec(ctx, `update services set live_settings = '{}', live_tag = 'v1' where id = $1`, w.web)
			} else {
				_, _ = w.pool.Exec(ctx, `update services set live_settings = null, live_tag = '' where id = $1`, w.web)
			}
			if _, err := w.pool.Exec(ctx, `update database_users set `+c.sql+` where service_id = $1`, w.web); err != nil {
				t.Fatal(err)
			}
			web, _ := services.Get(ctx, w.pool, admin, w.ws, w.web)
			auto, err := databases.Automatic(w.box)(databases.TrustForDeploy(ctx), w.pool, web)
			if err != nil {
				t.Fatal(err)
			}
			got := strings.HasPrefix(auto["DATABASE_URL"].Value, "postgresql://shop_web:")
			if got != c.own {
				t.Fatalf("own user trusted = %v, want %v (%s)", got, c.own, auto["DATABASE_URL"].Value[:25])
			}
		})
	}
}

// An app linked to a PostgreSQL that is paused is not warned of at every
// deploy that its own user is not made yet (#1872): a paused database is left
// out of what its server runs, so there is nothing to make it in. A database
// never deployed is not skipped (a new one deploys with the app, #1825), and
// neither is one the deploy itself starts again.
func TestMakeForAppSkipsAPausedPostgres(t *testing.T) {
	for _, c := range []struct {
		name      string
		sql       string
		deploying bool
		skip      bool
	}{
		{name: "paused", sql: `status = 'running', live_settings = '{"paused": true}'::jsonb`, skip: true},
		{name: "new, deploying with the app", sql: `status = 'new', live_settings = null`, deploying: true},
		{name: "new, not in this deploy", sql: `status = 'new', live_settings = null`},
		{name: "paused, started again by this deploy", sql: `status = 'running', live_settings = '{"paused": true}'::jsonb`, deploying: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newUsersWorld(t)
			ctx := context.Background()
			if _, err := w.pool.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, w.db, w.web); err != nil {
				t.Fatal(err)
			}
			if _, err := w.pool.Exec(ctx, `update services set `+c.sql+` where id = $1`, w.db); err != nil {
				t.Fatal(err)
			}
			w.h.starting = true // a database that is not up answers that it is starting
			var also []uuid.UUID
			if c.deploying {
				also = []uuid.UUID{w.db}
			}
			_, err := w.u.MakeForApp(ctx, w.ws, w.web, also...)
			if c.skip && (err != nil || w.h.ops() != "") {
				t.Fatalf("err %v, jobs %q: a paused database was tried", err, w.h.ops())
			}
			if !c.skip && (err == nil || !strings.Contains(err.Error(), "starting up")) {
				t.Fatalf("err = %v, want the database's own start-up wait", err)
			}
		})
	}
}

// A proof that finds the app not on its server says so when Ensure just set
// the user's role and password: the old failure is stale then, and keeping it
// would never clear for an app that cannot reach its server until a deploy
// trusts the user. When Ensure itself fails, its real reason is kept, not the
// not-on-server words (#1867 review).
func TestProofNotOnServerAfterAnEnsureThatWorked(t *testing.T) {
	w := newUsersWorld(t)
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.h.needsDeploy = true
	w.h.ensureErr = "could not set the password"
	w.tick(t)
	us := w.users(t)
	if len(us) != 1 || !strings.Contains(us[0].ProofError, "could not set the password") {
		t.Fatalf("users = %+v: the real reason Ensure failed was dropped", us)
	}
	// Ensure works now: the failure it left is stale, the app being absent is
	// all the proof can say.
	w.h.ensureErr = ""
	w.now = w.now.Add(10 * time.Minute)
	w.tick(t)
	if us := w.users(t); !strings.HasPrefix(us[0].ProofError, strings.TrimSuffix(proto.DBUserAppNotOnServer, ".")) {
		t.Fatalf("proof error = %q, want the not-on-server words", us[0].ProofError)
	}
}

// An Ensure that could not run at all (the database stopped, its environment
// moving, a helper with no way into containers) says nothing about the user
// (#1883). A proof that really ran and failed is still stored, so a deploy does
// not trust a broken user; a proof that tested nothing is not stored as a
// failure, and neither is Ensure's own text.
func TestProofWhenEnsureCouldNotRun(t *testing.T) {
	for _, why := range []string{
		proto.DBUserNotRunning + ", so its users cannot be changed now.",
		"web is moving; its database users are left as they are until the move ends.",
		proto.DBUserNoContainers,
	} {
		t.Run(why, func(t *testing.T) {
			// The proof really failed: that is stored.
			w := newUsersWorld(t)
			w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
			w.h.signInErr, w.h.ensureErr = "password authentication failed", why
			w.tick(t)
			if us := w.users(t); len(us) != 1 || !strings.Contains(us[0].ProofError, "password authentication failed") {
				t.Fatalf("users = %+v: a real failure was dropped", us)
			}
			// The proof tested nothing: Ensure's words are not a failure.
			w = newUsersWorld(t)
			w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
			w.h.needsDeploy, w.h.ensureErr = true, why
			w.tick(t)
			w.now = w.now.Add(10 * time.Minute)
			w.tick(t)
			us := w.users(t)
			if len(us) != 1 || strings.Contains(us[0].ProofError, "cannot be changed") || strings.Contains(us[0].ProofError, "moving") || strings.Contains(us[0].ProofError, "reach into") {
				t.Fatalf("users = %+v: Ensure's words were stored as a failure", us)
			}
			if a, ok := w.a.open[alerts.KindDatabaseSignIn+w.web.String()]; ok {
				t.Fatalf("alert raised: %+v", a)
			}
		})
	}
}

// A stored real failure is not replaced by a later proof that tested nothing
// when Ensure fails for a real reason (the untested text would make a deploy
// trust a broken user), whichever way it tested nothing (#1882, #1883).
func TestUntestedProofDoesNotReplaceARealFailure(t *testing.T) {
	for _, untested := range []string{
		proto.DBUserCouldNotTry + " docker run failed",
		proto.DBUserDatabaseNotOnServer,
		proto.DBUserAppNoNetwork,
	} {
		t.Run(untested, func(t *testing.T) {
			w := newUsersWorld(t)
			w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
			w.h.signInErr = "password authentication failed"
			w.tick(t)
			w.h.signInErr, w.h.ensureErr = untested, "could not set the password"
			w.now = w.now.Add(10 * time.Minute)
			w.tick(t)
			us := w.users(t)
			if len(us) != 1 || proto.DBUserProofUntested(us[0].ProofError) || us[0].ProofError == "" {
				t.Fatalf("proof error = %+v, want a real failure", us)
			}
		})
	}
}

// A check that finds the app not on its server tested nothing, so it never
// raises the sign-in outage alert, even after a stored failure: the alert's
// only detail would be that the app is not on the server yet (#1884).
func TestNotOnServerAnswerRaisesNoAlert(t *testing.T) {
	w := newUsersWorld(t)
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.h.signInErr = "password authentication failed"
	w.tick(t) // a first failure is only recorded
	if us := w.users(t); len(us) != 1 || us[0].ProofError == "" {
		t.Fatalf("users = %+v", us)
	}
	w.h.signInErr, w.h.needsDeploy = "", true
	w.now = w.now.Add(10 * time.Minute)
	w.tick(t)
	if a, ok := w.a.open[alerts.KindDatabaseSignIn+w.web.String()]; ok {
		t.Fatalf("an alert was raised on a not-on-server answer: %+v", a)
	}
}

// A paused app is left out of what its server runs, so no proof is sent for
// it: it could only say the app is not there.
func TestPausedAppGetsNoProof(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.tick(t)
	if us := w.users(t); len(us) != 1 || us[0].ProvedAt == nil {
		t.Fatalf("users = %+v", us)
	}
	_, _ = w.pool.Exec(ctx, `update services set live_settings = '{"paused": true}'::jsonb where id = $1`, w.web)
	w.h.reset()
	w.now = w.now.Add(2 * time.Hour) // a proof is due
	w.tick(t)
	if got := w.h.ops(); got != "" {
		t.Fatalf("jobs for a paused app = %q", got)
	}
	_, _ = w.pool.Exec(ctx, `update services set live_settings = '{}'::jsonb where id = $1`, w.web)
	w.tick(t)
	if got := w.h.ops(); got != "prove shop_web" {
		t.Fatalf("jobs once it runs again = %q", got)
	}
}

// makeForApp is MakeForApp without its answer about the address.
func makeForApp(u *databases.Users, ctx context.Context, ws, app uuid.UUID) error {
	_, err := u.MakeForApp(ctx, ws, app)
	return err
}

// A deploy reads an app's address again only when it now names a user the
// plan did not (#1871): one made or trusted without a proof.
func TestMakeForAppSaysWhenTheAddressChanged(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	refresh := func() bool {
		t.Helper()
		r, err := w.u.MakeForApp(ctx, w.ws, w.web)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if refresh() {
		t.Fatal("an app with no database wants its address read again")
	}
	w.must(t, admin, "database.link", map[string]any{"databaseId": w.db, "serviceIds": []uuid.UUID{w.web}})
	w.h.needsDeploy = true
	if !refresh() {
		t.Fatal("a user made here, trusted for the deploy, did not say so")
	}
	// Made before and not proved yet: a plan made without the deploy's trust
	// still holds the owner, so it is read again.
	if !refresh() {
		t.Fatal("a user made before and trusted for the deploy did not say so")
	}
	// A real failure is not trusted: the address stays the owner's.
	_, _ = w.pool.Exec(ctx, `update services set live_settings = '{}', live_tag = 'v1' where id = $1`, w.web)
	_, _ = w.pool.Exec(ctx, `update database_users set proof_error = 'password authentication failed' where service_id = $1`, w.web)
	if refresh() {
		t.Fatal("a user whose proof failed wants the address read again")
	}
	// Proved, maybe after the plan was made (the loop proves it any minute): the
	// address is read again, and swapped only where it differs.
	_, _ = w.pool.Exec(ctx, `update database_users set proof_error = '', proved_at = now() where service_id = $1`, w.web)
	if !refresh() {
		t.Fatal("a proved user was left as planned, though the plan may hold the owner")
	}
}
