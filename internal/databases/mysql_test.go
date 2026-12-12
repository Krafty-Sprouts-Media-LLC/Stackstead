// Tests for MariaDB and MySQL as databases Stackstead runs (#96, decision
// 0020): the part as made (image, port, volume, health, root's password as
// a file, the [client] file, root kept to 127.0.0.1), the lines offered,
// the server's options by memory, and a link's variables, which name the
// app's own user from the start, with the "an app that sets one name of a
// family gets none of it" rule.
package databases_test

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestMySQLLike_CreateMakesThePart(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	for _, c := range []struct {
		engine, version, prefix string
		memory                  int64
	}{
		{"mariadb", "12.3", "MARIADB", 512 << 20},
		{"mysql", "8.4", "MYSQL", 1 << 30},
	} {
		id := f.db(t, c.engine+"-db", c.engine, c.version, nil)
		s, err := services.Get(ctx, f.pool, admin, f.ws, id)
		if err != nil {
			t.Fatal(err)
		}
		st := s.Settings
		if s.Image != c.engine || s.Tag != c.version || st.Port != 3306 || len(st.Volumes) != 1 || st.Volumes[0].Path != "/var/lib/mysql" {
			t.Fatalf("%s: %s:%s %+v", c.engine, s.Image, s.Tag, st)
		}
		if st.MemoryBytes != c.memory {
			t.Errorf("%s starts with %d bytes, want %d", c.engine, st.MemoryBytes, c.memory)
		}
		if h := strings.Join(st.Health.Command, " "); !strings.Contains(h, "--protocol=TCP") || !strings.Contains(h, proto.MySQLClientFile) {
			t.Errorf("%s health = %q", c.engine, h)
		}
		cmd, ok := databases.MySQLCommandFor(st)
		if !ok || !slices.Contains(cmd, "--skip-log-bin") || !slices.Contains(cmd, "--innodb-buffer-pool-size="+strconv.FormatInt(c.memory/2, 10)) {
			t.Errorf("%s command = %v", c.engine, cmd)
		}
		res, err := variables.Resolve(ctx, f.pool, f.box, f.ws, id, nil, variables.Next)
		if err != nil {
			t.Fatal(err)
		}
		if res.Env[c.prefix+"_ROOT_HOST"] != "127.0.0.1" || res.Env[c.prefix+"_ROOT_PASSWORD_FILE"] != proto.MySQLRootPasswordFile {
			t.Errorf("%s env = %v", c.engine, res.Env)
		}
		if _, ok := res.Env[c.prefix+"_ROOT_PASSWORD"]; ok {
			t.Errorf("%s: root's password is in the environment", c.engine)
		}
		files := map[string]string{}
		for _, fl := range res.Files {
			files[fl.Path] = string(fl.Content)
		}
		root := files[proto.MySQLRootPasswordFile]
		if len(root) < 16 || proto.MySQLClientPassword(files[proto.MySQLClientFile]) != root {
			t.Errorf("%s: the root password file and the client file disagree: %v", c.engine, files)
		}
	}
	// The lines offered: 12.3 and 11.8 for a new MariaDB, 8.4 for MySQL.
	for _, bad := range []map[string]any{
		{"engine": "mariadb", "version": "11.4"},
		{"engine": "mariadb", "version": "10.6"},
		{"engine": "mysql", "version": "9.1"},
		{"engine": "mysql", "version": "8.0"},
	} {
		in := map[string]any{"environmentId": f.env, "name": "x" + strings.ReplaceAll(bad["version"].(string), ".", "")}
		for k, v := range bad {
			in[k] = v
		}
		if _, err := f.exec(admin, "database.create", in); err == nil {
			t.Errorf("%v was accepted", bad)
		}
	}
	f.db(t, "mariadb-118", "mariadb", "11.8", nil)
}

// A link's address names the app's own user and database from the start:
// there is no shared user to fall back on. The user is recorded to be
// made, once; the link's database is named for it.
func TestMySQLLike_LinkNamesTheAppsOwnUser(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	shop := f.db(t, "shopdb", "mariadb", "12.3", nil)
	f.must(t, admin, "database.link", map[string]any{"databaseId": shop, "serviceIds": []uuid.UUID{f.web}})
	web, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	auto, err := databases.Automatic(f.box)(ctx, f.pool, web)
	if err != nil {
		t.Fatal(err)
	}
	u := auto["DATABASE_URL"]
	if !u.Secret || !strings.HasPrefix(u.Value, "mysql://") || !strings.Contains(u.Value, "@shopdb:3306/") {
		t.Fatalf("DATABASE_URL = %+v", u)
	}
	user := auto["MYSQL_USER"].Value
	if user == "" || user == "root" || !strings.HasPrefix(u.Value, "mysql://"+user+":") || !strings.HasSuffix(u.Value, "/"+user) {
		t.Fatalf("the address does not name the app's own user: %v", auto)
	}
	if auto["MYSQL_HOST"].Value != "shopdb" || auto["MYSQL_PORT"].Value != "3306" || auto["MYSQL_DATABASE"].Value != user || !auto["MYSQL_PASSWORD"].Secret {
		t.Fatalf("MYSQL_* = %v", auto)
	}
	if _, ok := auto["WORDPRESS_DB_HOST"]; ok {
		t.Fatal("an image that is not wordpress got WordPress's names")
	}
	if _, ok := auto["DB_HOST"]; ok {
		t.Fatal("an app with no DB_CONNECTION got Laravel's names")
	}
	// Asked again, the same user: one row, pending until made.
	again, _ := databases.Automatic(f.box)(ctx, f.pool, web)
	if again["DATABASE_URL"].Value != u.Value {
		t.Fatalf("the address changed: %q then %q", u.Value, again["DATABASE_URL"].Value)
	}
	var rows int
	var dbs []string
	_ = f.pool.QueryRow(ctx, `select count(*) from database_users where database_id = $1 and service_id = $2 and made_at is null`, shop, f.web).Scan(&rows)
	_ = f.pool.QueryRow(ctx, `select databases from database_links where database_id = $1 and service_id = $2`, shop, f.web).Scan(&dbs)
	if rows != 1 || len(dbs) != 1 || dbs[0] != user {
		t.Fatalf("pending users = %d, link databases = %v (user %s)", rows, dbs, user)
	}
}

// WordPress's and Laravel's names come only from the first MariaDB or
// MySQL part, and only for a wordpress image or an app that says
// DB_CONNECTION=mysql; an app that sets one name of a family gets none of
// that family; a second part's names carry its suffix.
func TestMySQLLike_Families(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	wp := f.must(t, admin, "service.create", map[string]any{"environmentId": f.env, "name": "blog", "image": "wordpress:6-apache"})["id"].(uuid.UUID)
	a := f.db(t, "blogdb", "mysql", "8.4", nil)
	b := f.db(t, "statsdb", "mariadb", "11.8", nil)
	f.must(t, admin, "database.link", map[string]any{"databaseId": a, "serviceIds": []uuid.UUID{wp, f.web}})
	f.must(t, admin, "database.link", map[string]any{"databaseId": b, "serviceIds": []uuid.UUID{wp, f.web}})
	set := func(svc uuid.UUID, name, value string) {
		t.Helper()
		if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &svc, name, value, variables.Meta{Version: 1}); err != nil {
			t.Fatal(err)
		}
	}
	auto := func(svc uuid.UUID) map[string]variables.Automatic {
		t.Helper()
		s, _ := services.Get(ctx, f.pool, admin, f.ws, svc)
		out, err := databases.Automatic(f.box)(ctx, f.pool, s)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	got := auto(wp)
	user := got["MYSQL_USER"].Value
	if got["WORDPRESS_DB_HOST"].Value != "blogdb:3306" || got["WORDPRESS_DB_USER"].Value != user || got["WORDPRESS_DB_NAME"].Value != user ||
		!got["WORDPRESS_DB_PASSWORD"].Secret || got["WORDPRESS_DB_PASSWORD"].Value != got["MYSQL_PASSWORD"].Value {
		t.Fatalf("WordPress's names = %v", got)
	}
	if got["MYSQL_HOST_STATSDB"].Value != "statsdb" || !strings.Contains(got["DATABASE_URL_STATSDB"].Value, "@statsdb:3306/") {
		t.Fatalf("the second part's names = %v", got)
	}
	// The app sets one MySQL name itself: none of that family is filled.
	set(wp, "MYSQL_HOST", "elsewhere")
	if got := auto(wp); got["MYSQL_USER"].Value != "" || got["MYSQL_PASSWORD"].Value != "" || got["WORDPRESS_DB_USER"].Value == "" {
		t.Fatalf("after the app set MYSQL_HOST: %v", got)
	}
	// Laravel: only when the app says DB_CONNECTION is mysql or mariadb.
	set(f.web, "DB_CONNECTION", "mariadb")
	got = auto(f.web)
	if got["DB_HOST"].Value != "blogdb" || got["DB_PORT"].Value != "3306" || got["DB_USERNAME"].Value != got["MYSQL_USER"].Value || !got["DB_PASSWORD"].Secret {
		t.Fatalf("Laravel's names = %v", got)
	}
	set(f.web, "DB_DATABASE", "mine")
	if got := auto(f.web); got["DB_HOST"].Value != "" {
		t.Fatalf("after the app set DB_DATABASE: %v", got)
	}
}

// #1618: an image not named wordpress (StacksteadPress) gets WordPress's
// names once its link says its own WORDPRESS_DB_* were dropped for the
// database Stackstead runs, and not before.
func TestMySQLLike_WordPressNamesForAnyImage(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	site := f.must(t, admin, "service.create", map[string]any{"environmentId": f.env, "name": "site", "image": "ghcr.io/krafty-sprouts-media-llc/stacksteadpress:1.1.2"})["id"].(uuid.UUID)
	db := f.db(t, "mariadb", "mariadb", "11.8", nil)
	f.must(t, admin, "database.link", map[string]any{"databaseId": db, "serviceIds": []uuid.UUID{site}})
	auto := func() map[string]variables.Automatic {
		t.Helper()
		s, _ := services.Get(ctx, f.pool, admin, f.ws, site)
		out, err := databases.Automatic(f.box)(ctx, f.pool, s)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := auto(); got["WORDPRESS_DB_HOST"].Value != "" {
		t.Fatalf("WordPress's names for an unmarked custom image: %v", got)
	}
	if !databases.NamesWordPress([]string{"WORDPRESS_DB_HOST", "WORDPRESS_DB_PASSWORD"}) || databases.NamesWordPress([]string{"MYSQL_HOST"}) {
		t.Fatal("NamesWordPress")
	}
	if err := databases.MarkWordPressNames(ctx, f.pool, db, site); err != nil {
		t.Fatal(err)
	}
	got := auto()
	if got["WORDPRESS_DB_HOST"].Value != "mariadb:3306" || got["WORDPRESS_DB_USER"].Value != got["MYSQL_USER"].Value || got["WORDPRESS_DB_USER"].Value == "" ||
		!got["WORDPRESS_DB_PASSWORD"].Secret || got["WORDPRESS_DB_PASSWORD"].Value != got["MYSQL_PASSWORD"].Value {
		t.Fatalf("WordPress's names once marked = %v", got)
	}
}

// #1621: an app whose own Laravel DB_* were dropped for the database gets
// them back from its marked link, with DB_CONNECTION, even without
// DB_CONNECTION set; an app that sets another DB_CONNECTION gets none.
func TestMySQLLike_LaravelNamesWhenMarked(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	app := f.must(t, admin, "service.create", map[string]any{"environmentId": f.env, "name": "cms", "image": "ghcr.io/x/teme-cms"})["id"].(uuid.UUID)
	db := f.db(t, "mariadb", "mariadb", "11.8", nil)
	f.must(t, admin, "database.link", map[string]any{"databaseId": db, "serviceIds": []uuid.UUID{app}})
	auto := func() map[string]variables.Automatic {
		t.Helper()
		s, _ := services.Get(ctx, f.pool, admin, f.ws, app)
		out, err := databases.Automatic(f.box)(ctx, f.pool, s)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	if got := auto(); got["DB_HOST"].Value != "" {
		t.Fatalf("Laravel's names before the link is marked: %v", got)
	}
	if !databases.NamesLaravel([]string{"DB_HOST"}) || databases.NamesLaravel([]string{"MYSQL_HOST"}) {
		t.Fatal("NamesLaravel")
	}
	if err := databases.MarkLaravelNames(ctx, f.pool, db, app); err != nil {
		t.Fatal(err)
	}
	got := auto()
	if got["DB_HOST"].Value != "mariadb" || got["DB_PORT"].Value != "3306" || got["DB_USERNAME"].Value != got["MYSQL_USER"].Value || got["DB_USERNAME"].Value == "" ||
		!got["DB_PASSWORD"].Secret || got["DB_CONNECTION"].Value != "mysql" {
		t.Fatalf("Laravel's names once marked = %v", got)
	}
	// The app says another driver: its own word wins, none of the family.
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &app, "DB_CONNECTION", "pgsql", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if got := auto(); got["DB_HOST"].Value != "" || got["DB_CONNECTION"].Value != "" {
		t.Fatalf("with DB_CONNECTION=pgsql: %v", got)
	}
}

// A deploy makes the app's MariaDB or MySQL user before the app runs. A
// name already used in the database (by a user Stackstead did not make)
// is changed, the link's database with it, and the deploy is told to run
// again, as the address it holds names the first.
func TestMySQLLike_MakeForApp(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	shop := w.db
	_, _ = w.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', '{"engine":"mariadb","version":"12.3"}') where id = $1`, shop)
	w.must(t, admin, "database.link", map[string]any{"databaseId": shop, "serviceIds": []uuid.UUID{w.web}})
	url := w.url(t)
	var first string
	_ = w.pool.QueryRow(ctx, `select name from database_users where database_id = $1 and service_id = $2`, shop, w.web).Scan(&first)
	if !strings.HasPrefix(url, "mysql://"+first+":") {
		t.Fatalf("address %q does not name %q", url, first)
	}
	w.h.taken[first] = true
	_, err := w.u.MakeForApp(ctx, w.ws, w.web)
	var named *databases.NamedAgainError
	if !errors.As(err, &named) || !strings.Contains(named.Words, "Deploy again") {
		t.Fatalf("a taken name = %v", err)
	}
	var made, dbs []string
	rows, _ := w.pool.Query(ctx, `select name from database_users where database_id = $1 and made_at is not null`, shop)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		made = append(made, n)
	}
	rows.Close()
	_ = w.pool.QueryRow(ctx, `select databases from database_links where database_id = $1 and service_id = $2`, shop, w.web).Scan(&dbs)
	if len(made) != 1 || made[0] == first || len(dbs) != 1 || dbs[0] != made[0] {
		t.Fatalf("made %v, link databases %v (first %s)", made, dbs, first)
	}
	if !strings.HasPrefix(w.url(t), "mysql://"+made[0]+":") {
		t.Fatalf("the next deploy's address = %q", w.url(t))
	}
	// Every job carried the databases it grants on; no proof was asked for.
	for _, j := range w.h.jobs {
		if j.Op == proto.DBUserProve {
			t.Errorf("a deploy proved the user: %s", w.h.ops())
		}
		if len(j.Databases) == 0 {
			t.Errorf("%s %s named no database", j.Op, j.User)
		}
	}
	// Made: nothing more to do.
	w.h.reset()
	if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err != nil || w.h.ops() != "" {
		t.Fatalf("again = %v, %s", err, w.h.ops())
	}
	// A restore makes it again in the copy, with its databases.
	users, err := databases.MySQLRestoreUsers(ctx, w.pool, w.box, shop)
	if err != nil || len(users) != 1 || users[0].Name != made[0] || len(users[0].Password) < 16 || users[0].Databases[0] != made[0] {
		t.Fatalf("restore users = %+v, %v", users, err)
	}
}

// Review of #96: a deploy and the minute's loop making the same app's user
// at the same moment end with one user, made once, under its first name,
// and the link's database unchanged: the second waits for the first, then
// finds nothing to do, and never renames the user or its database.
func TestMySQLLike_DeployAndLoopMakeOnce(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	shop := w.db
	_, _ = w.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', '{"engine":"mariadb","version":"12.3"}') where id = $1`, shop)
	w.must(t, admin, "database.link", map[string]any{"databaseId": shop, "serviceIds": []uuid.UUID{w.web}})
	_ = w.url(t)
	var first string
	_ = w.pool.QueryRow(ctx, `select name from database_users where database_id = $1 and service_id = $2`, shop, w.web).Scan(&first)
	w.h.mu.Lock()
	w.h.made, w.h.slow = map[string]bool{}, 300*time.Millisecond
	w.h.mu.Unlock()
	errs := make(chan error, 2)
	go func() { errs <- makeForApp(w.u, ctx, w.ws, w.web) }()
	go func() { errs <- w.u.Tick(ctx) }()
	for range 2 {
		if err := <-errs; err != nil {
			t.Fatalf("make: %v", err)
		}
	}
	var names, dbs []string
	rows, _ := w.pool.Query(ctx, `select name from database_users where database_id = $1 and service_id = $2 and made_at is not null`, shop, w.web)
	for rows.Next() {
		var n string
		_ = rows.Scan(&n)
		names = append(names, n)
	}
	rows.Close()
	_ = w.pool.QueryRow(ctx, `select databases from database_links where database_id = $1 and service_id = $2`, shop, w.web).Scan(&dbs)
	if len(names) != 1 || names[0] != first || len(dbs) != 1 || dbs[0] != first {
		t.Fatalf("users %v, link databases %v; want %s for both (%s)", names, dbs, first, w.h.ops())
	}
	makes := 0
	for _, j := range w.h.jobs {
		if j.Op == proto.DBUserMake {
			makes++
		}
	}
	if makes != 1 {
		t.Fatalf("%d makes: %s", makes, w.h.ops())
	}
}

// Review of #96: a new link's make asks for new databases; a link whose
// databases were kept on purpose (a revive) says so, and a user renamed
// there keeps them, never moving to a new empty database.
func TestMySQLLike_KeptDatabasesStay(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	shop := w.db
	_, _ = w.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', '{"engine":"mariadb","version":"12.3"}') where id = $1`, shop)
	w.must(t, admin, "database.link", map[string]any{"databaseId": shop, "serviceIds": []uuid.UUID{w.web}})
	_ = w.url(t)
	var first string
	_ = w.pool.QueryRow(ctx, `select name from database_users where database_id = $1 and service_id = $2`, shop, w.web).Scan(&first)
	if _, err := w.pool.Exec(ctx, `update database_links set databases = '{old_data}', databases_kept = true where database_id = $1 and service_id = $2`, shop, w.web); err != nil {
		t.Fatal(err)
	}
	w.h.taken[first] = true
	var named *databases.NamedAgainError
	if _, err := w.u.MakeForApp(ctx, w.ws, w.web); !errors.As(err, &named) {
		t.Fatalf("a taken name = %v", err)
	}
	var dbs []string
	_ = w.pool.QueryRow(ctx, `select databases from database_links where database_id = $1 and service_id = $2`, shop, w.web).Scan(&dbs)
	if len(dbs) != 1 || dbs[0] != "old_data" {
		t.Fatalf("kept databases became %v", dbs)
	}
	for _, j := range w.h.jobs {
		if j.Op == proto.DBUserMake && (!j.KeptDatabases || len(j.Databases) != 1 || j.Databases[0] != "old_data") {
			t.Errorf("make %s: kept %v on %v", j.User, j.KeptDatabases, j.Databases)
		}
	}
	// A new link's make asks for new databases.
	w.h.reset()
	_, _ = w.pool.Exec(ctx, `delete from database_users where database_id = $1`, shop)
	_, _ = w.pool.Exec(ctx, `update database_links set databases = '{}', databases_kept = false where database_id = $1`, shop)
	_ = w.url(t)
	delete(w.h.taken, first)
	if _, err := w.u.MakeForApp(ctx, w.ws, w.web); err != nil {
		t.Fatal(err)
	}
	for _, j := range w.h.jobs {
		if j.Op == proto.DBUserMake && j.KeptDatabases {
			t.Errorf("a new link's make %s says its databases are kept", j.User)
		}
	}
}

// Review of #96: makers wait on the helper holding no database connection,
// so more of them at once than the pool has connections (one push deploying
// many apps onto one part) never leave the rest of the control server
// without one.
func TestMySQLLike_MoreMakersThanConnections(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	shop := w.db
	_, _ = w.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', '{"engine":"mariadb","version":"12.3"}') where id = $1`, shop)
	n := 2*int(w.pool.Config().MaxConns) + 2
	apps := []uuid.UUID{w.web}
	for i := 1; i < n; i++ {
		id := w.must(t, admin, "service.create", map[string]any{"environmentId": w.env, "name": "app" + strings.Repeat("x", i), "image": "app"})["id"].(uuid.UUID)
		apps = append(apps, id)
	}
	w.must(t, admin, "database.link", map[string]any{"databaseId": shop, "serviceIds": apps})
	// Each app's address names its user, recorded to be made.
	for _, a := range apps {
		s, _ := services.Get(ctx, w.pool, admin, w.ws, a)
		if _, err := databases.Automatic(w.box)(ctx, w.pool, s); err != nil {
			t.Fatal(err)
		}
	}
	w.h.mu.Lock()
	w.h.slow = 2 * time.Second
	w.h.mu.Unlock()
	errs := make(chan error, n)
	for _, a := range apps {
		go func() { errs <- makeForApp(w.u, ctx, w.ws, a) }()
	}
	time.Sleep(500 * time.Millisecond) // the makers are all at the helper now
	qctx, cancel := context.WithTimeout(ctx, time.Second)
	defer cancel()
	var one int
	if err := w.pool.QueryRow(qctx, `select 1`).Scan(&one); err != nil {
		t.Fatalf("a query while %d makers wait on the helper: %v", n, err)
	}
	deadline := time.After(60 * time.Second)
	for range n {
		select {
		case err := <-errs:
			if err != nil {
				t.Errorf("make: %v", err)
			}
		case <-deadline:
			t.Fatal("a maker never finished")
		}
	}
	var made int
	_ = w.pool.QueryRow(ctx, `select count(*) from database_users where database_id = $1 and made_at is not null`, shop).Scan(&made)
	if made != n {
		t.Fatalf("%d of %d users made: %s", made, n, w.h.ops())
	}
}

// #1463 item 5: a MariaDB or MySQL database is not made on a server whose
// helper is connected and cannot do its jobs; the words say to update it.
func TestMySQLLike_CreateNeedsAHelperThatCan(t *testing.T) {
	f := setup(t)
	known, can := true, false
	databases.HelperRunsMySQL = func(uuid.UUID) (bool, bool) { return known, can }
	t.Cleanup(func() { databases.HelperRunsMySQL = nil })
	in := map[string]any{"environmentId": f.env, "name": "shopdb", "engine": "mariadb", "version": "12.3"}
	if _, err := f.exec(admin, "database.create", in); err == nil || !strings.Contains(err.Error(), "too old to run a MariaDB database") || !strings.Contains(err.Error(), "Update this server's helper") {
		t.Fatalf("an old helper = %v", err)
	}
	// PostgreSQL is not held by it.
	if _, err := f.exec(admin, "database.create", map[string]any{"environmentId": f.env, "name": "pg", "engine": "postgres", "version": "18"}); err != nil {
		t.Fatalf("PostgreSQL on an old helper = %v", err)
	}
	can = true
	if _, err := f.exec(admin, "database.create", in); err != nil {
		t.Fatalf("a helper that can = %v", err)
	}
	known, can = false, false
	in["name"] = "shopdb2"
	if _, err := f.exec(admin, "database.create", in); err != nil {
		t.Fatalf("no helper connected = %v", err)
	}
}

// #1463 item 11: when the minute's loop (not a deploy) has to give an app's
// MariaDB user another name, Activity says so, and that the app needs a
// deploy to sign in.
func TestMySQLLike_LoopRenameIsSaid(t *testing.T) {
	w := newUsersWorld(t)
	ctx := context.Background()
	shop := w.db
	_, _ = w.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{database}', '{"engine":"mariadb","version":"12.3"}') where id = $1`, shop)
	w.must(t, admin, "database.link", map[string]any{"databaseId": shop, "serviceIds": []uuid.UUID{w.web}})
	_ = w.url(t) // the address names its user: the pending one is recorded
	var first string
	_ = w.pool.QueryRow(ctx, `select name from database_users where database_id = $1 and service_id = $2`, shop, w.web).Scan(&first)
	w.h.taken[first] = true
	w.tick(t)
	all := w.activityText(t)
	if !strings.Contains(all, "already had a user by the name") || !strings.Contains(all, "so its address names it") {
		t.Fatalf("Activity does not say the app needs a deploy: %s", all)
	}
}
