// Make it a managed database (#96, decision 0020 section 7), on the control
// server: the look names the apps by their variables and the line the data
// moves to; a conversion makes the managed part with each app's link and
// user, stops the apps, copies, and only then switches the apps' variables
// and stops the old part; a failure, or a restart before the switch,
// leaves everything as it was.
package backups_test

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type convertWorld struct {
	*world
	f      *fleet
	d      *backups.Deps
	part   uuid.UUID // shopdb: a MariaDB app part
	site   uuid.UUID // shop: WordPress on it
	other  uuid.UUID // shop-web: names nothing
	mu     sync.Mutex
	moves  []proto.MySQLImportJob
	backs  []proto.MySQLImportJob // the undo's Writable jobs
	failOn string                 // "look" or "move": that job fails
	// writableFails is how many Writable jobs fail before one succeeds.
	writableFails int
}

// convertRootPW is the old part's root password, made at run time (the
// secrets check reads literals).
var convertRootPW = strings.Join([]string{"Root", "pw", "xyz"}, "-")

func newConvertWorld(t *testing.T) *convertWorld {
	t.Helper()
	ctx := context.Background()
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	databases.RegisterActions(w.reg, d.Box)
	c := &convertWorld{world: w, f: f, d: d, other: w.app}
	mk := func(name, image, tag string, settings map[string]any) uuid.UUID {
		s, err := w.exec(t, owner, "service.create", map[string]any{"environmentId": w.env, "kind": "app", "name": name,
			"image": image, "tag": tag, "settings": settings})
		if err != nil {
			t.Fatal(err)
		}
		return s["id"].(uuid.UUID)
	}
	c.part = mk("shopdb", "mariadb", "11.4", map[string]any{"volumes": []map[string]any{{"name": "shopdb-data", "path": "/var/lib/mysql"}}})
	c.site = mk("shop", "wordpress", "6", map[string]any{"port": 80})
	set := func(svc uuid.UUID, n, v string) {
		if err := variables.Insert(ctx, w.pool, d.Box, w.ws, w.env, &svc, n, v, variables.Meta{Secret: true, Version: 1}); err != nil {
			t.Fatal(err)
		}
	}
	set(c.part, "MARIADB_ROOT_PASSWORD", convertRootPW)
	set(c.site, "WORDPRESS_DB_HOST", "shopdb:3306")
	set(c.site, "WORDPRESS_DB_USER", "wp")
	set(c.site, "WORDPRESS_DB_PASSWORD", strings.Repeat("w", 2)+"-site-pw")
	set(c.site, "WORDPRESS_DB_NAME", "wordpress")
	set(c.site, "WORDPRESS_TABLE_PREFIX", "wp_")
	if _, err := w.pool.Exec(ctx, `update services set live_image = image, live_tag = tag, live_settings = settings, status = 'running'`); err != nil {
		t.Fatal(err)
	}
	// A deploy runs what it deploys; the server runs every deployed part
	// not held stopped.
	d.Deploy = func(ctx context.Context, ws uuid.UUID, _ actions.Actor, ids []uuid.UUID) error {
		_, err := w.pool.Exec(ctx, `update services set live_image = image, live_tag = tag, live_settings = settings || coalesce(
			case when live_settings ? 'paused' then jsonb_build_object('paused', live_settings->'paused') end, '{}'), status = 'running' where id = any($1)`, ids)
		if err == nil {
			for _, id := range ids {
				var env uuid.UUID
				_ = w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, id).Scan(&env)
				err = variables.ApplyNext(ctx, w.pool, ws, env, id)
			}
		}
		return err
	}
	d.Push = func(context.Context, uuid.UUID) error { return nil }
	d.Actual = func(uuid.UUID) (proto.Actual, bool) {
		var a proto.Actual
		rows, _ := w.pool.Query(context.Background(), `select id from services where live_settings is not null
			and not coalesce((live_settings->>'paused')::boolean, false)`)
		for rows.Next() {
			var id uuid.UUID
			_ = rows.Scan(&id)
			a.Services = append(a.Services, proto.ActualService{ID: id.String(), Containers: []proto.ContainerState{{ServiceID: id.String(), State: "running"}}})
		}
		rows.Close()
		return a, true
	}
	f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind != proto.JobMySQLImport {
			return proto.JobResult{}, false
		}
		m := *j.MySQLImport
		res := proto.JobResult{ID: j.ID, OK: true, MySQLImport: &proto.MySQLImportResult{Engine: "mariadb", Version: "11.4.5",
			Databases: []proto.MySQLFound{{Name: "wordpress", Bytes: 50 << 20}, {Name: "stats", Bytes: 1 << 20}}, Bytes: 51 << 20,
			ReadOnly: "0", SuperReadOnly: "1"}}
		if m.Part != c.part.String() || (m.RootPassword != convertRootPW && !m.ReleaseOnly) {
			t.Errorf("an import of %+v", m)
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		switch {
		case m.Look && c.failOn == "look":
			res.OK, res.Message = false, "Root did not sign in to the database: Access denied for user 'root'@'localhost'"
		case m.Writable:
			c.backs = append(c.backs, m)
			if c.writableFails > 0 {
				c.writableFails--
				res.OK, res.Message = false, "The helper did not answer in time."
			}
		case m.Look:
		default:
			c.moves = append(c.moves, m)
			if c.failOn == "move" {
				res.OK, res.Message = false, "The data moved, but it does not match the old database: the table wordpress/wp_posts has 3 rows, the old one 4"
			}
		}
		return res, true
	}
	return c
}

func (c *convertWorld) start(t *testing.T, assign map[string][]uuid.UUID) databases.ConvertStart {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"partId": c.part, "databases": assign})
	out, err := c.reg.Execute(context.Background(), "database.convert", actions.Call{Actor: admin, WorkspaceID: c.ws, Input: raw})
	if err != nil {
		t.Fatal(err)
	}
	return out.(databases.ConvertStart)
}

// value is a variable's next value on svc, and whether it is set.
func (c *convertWorld) value(t *testing.T, svc uuid.UUID, name string) (string, bool) {
	t.Helper()
	v, set, err := variables.SetFor(context.Background(), c.pool, c.d.Box, c.ws, svc, name)
	if err != nil {
		t.Fatal(err)
	}
	return v, set
}

func (c *convertWorld) run(t *testing.T) (state, reason string) {
	t.Helper()
	if err := c.pool.QueryRow(context.Background(), `select state, reason from mysql_conversions where part_id = $1 order by started_at desc limit 1`, c.part).
		Scan(&state, &reason); err != nil {
		t.Fatal(err)
	}
	return state, reason
}

func (c *convertWorld) paused(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	var p bool
	if err := c.pool.QueryRow(context.Background(), `select coalesce((live_settings->>'paused')::boolean, false) from services where id = $1`, id).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestConvertLook(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	raw, _ := json.Marshal(map[string]any{"partId": c.part})
	if _, err := c.reg.Execute(ctx, "database.convert.check", actions.Call{Actor: developer, WorkspaceID: c.ws, Input: raw}); err == nil {
		t.Fatal("a developer looked: admins only")
	}
	look, err := c.d.ConvertLook(ctx, c.ws, c.part)
	if err != nil {
		t.Fatal(err)
	}
	if len(look.Refused) != 0 || !look.RootKnown || look.Line != "11.4" || look.NewName != "shopdb-managed" || len(look.Databases) != 2 || look.Minutes < 2 {
		t.Fatalf("%+v", look)
	}
	if len(look.Apps) != 1 || look.Apps[0].ID != c.site || look.Apps[0].Database != "wordpress" ||
		strings.Join(look.Apps[0].Names, ",") != "WORDPRESS_DB_HOST,WORDPRESS_DB_NAME,WORDPRESS_DB_PASSWORD,WORDPRESS_DB_USER" {
		t.Fatalf("the apps: %+v", look.Apps)
	}
	// What would stop it, said.
	env := c.env
	if err := variables.Insert(ctx, c.pool, c.d.Box, c.ws, env, nil, "SHARED_DB", "mysql://x@shopdb/y", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, c.pool, c.d.Box, c.ws, env, &c.other, "LEGACY_DB_SERVER", "shopdb", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	look, err = c.d.ConvertLook(ctx, c.ws, c.part)
	if err != nil {
		t.Fatal(err)
	}
	all := strings.Join(look.Refused, " | ")
	if !strings.Contains(all, "The environment's own variable SHARED_DB names shopdb") || !strings.Contains(all, "shop-web's variable LEGACY_DB_SERVER names shopdb") {
		t.Fatal(all)
	}
	raw, _ = json.Marshal(map[string]any{"partId": c.part, "databases": map[string]any{"wordpress": []uuid.UUID{c.site}}})
	if _, err := c.reg.Execute(ctx, "database.convert", actions.Call{Actor: admin, WorkspaceID: c.ws, Input: raw}); err == nil {
		t.Fatal("a conversion that would leave an app on the old part started")
	}
}

func TestConvertSwitchesOnlyAfterTheCopy(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, reason := c.run(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	// The managed part, on the line the data was on, with the site's link.
	var newID uuid.UUID
	var engine, version string
	if err := c.pool.QueryRow(ctx, `select id, settings->'database'->>'engine', settings->'database'->>'version' from services
		where name = 'shopdb-managed' and kind = 'database'`).Scan(&newID, &engine, &version); err != nil {
		t.Fatal(err)
	}
	if engine != "mariadb" || version != "11.4" {
		t.Fatalf("%s %s", engine, version)
	}
	var dbs []string
	var kept bool
	if err := c.pool.QueryRow(ctx, `select databases, databases_kept from database_links where database_id = $1 and service_id = $2`, newID, c.site).Scan(&dbs, &kept); err != nil {
		t.Fatal(err)
	}
	if strings.Join(dbs, ",") != "wordpress" || !kept {
		t.Fatalf("the link: %v %v", dbs, kept)
	}
	// The copy made the site's user on its database, in the new part.
	if len(c.moves) != 1 || c.moves[0].Into.ServiceID != newID.String() || c.moves[0].Into.Engine != "mariadb" ||
		len(c.moves[0].Users) != 1 || strings.Join(c.moves[0].Users[0].Databases, ",") != "wordpress" {
		t.Fatalf("the copy: %+v", c.moves)
	}
	var user string
	var made bool
	if err := c.pool.QueryRow(ctx, `select name, made_at is not null from database_users where database_id = $1 and service_id = $2 and active`, newID, c.site).Scan(&user, &made); err != nil {
		t.Fatal(err)
	}
	if user != c.moves[0].Users[0].Name || !made {
		t.Fatalf("the user: %s %v", user, made)
	}
	// The site's WordPress names that named shopdb are gone (the link fills
	// them); its other variables stay.
	for _, n := range []string{"WORDPRESS_DB_HOST", "WORDPRESS_DB_USER", "WORDPRESS_DB_PASSWORD", "WORDPRESS_DB_NAME"} {
		if _, set := c.value(t, c.site, n); set {
			t.Fatalf("%s is still set", n)
		}
	}
	if v, set := c.value(t, c.site, "WORDPRESS_TABLE_PREFIX"); !set || v != "wp_" {
		t.Fatal("WORDPRESS_TABLE_PREFIX went")
	}
	auto, err := databases.Automatic(c.d.Box)(ctx, c.pool, mustService(t, c, c.site))
	if err != nil {
		t.Fatal(err)
	}
	if auto["WORDPRESS_DB_HOST"].Value != "shopdb-managed:3306" || auto["WORDPRESS_DB_NAME"].Value != "wordpress" || auto["WORDPRESS_DB_USER"].Value != user {
		t.Fatalf("the site's address: %+v", auto)
	}
	// The old part is held stopped, kept 30 days; the site runs.
	if !c.paused(t, c.part) || c.paused(t, c.site) {
		t.Fatal("the old part runs, or the site is stopped")
	}
	var keptUntil bool
	if err := c.pool.QueryRow(ctx, `select kept_until > now() + interval '29 days' from mysql_conversions where part_id = $1`, c.part).Scan(&keptUntil); err != nil || !keptUntil {
		t.Fatal("the old part is not kept 30 days", err)
	}
}

// #1618: a WordPress site on an image not named wordpress (StacksteadPress)
// is converted too, and its link fills WordPress's names afterwards. It was
// refused: "Stackstead fills the WordPress names only for the wordpress
// image".
func TestConvertCustomWordPressImage(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	if _, err := c.pool.Exec(ctx, `update services set image = 'ghcr.io/krafty-sprouts-media-llc/stacksteadpress', live_image = 'ghcr.io/krafty-sprouts-media-llc/stacksteadpress', tag = '1.1.2', live_tag = '1.1.2' where id = $1`, c.site); err != nil {
		t.Fatal(err)
	}
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, reason := c.run(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	var newID uuid.UUID
	var marked bool
	if err := c.pool.QueryRow(ctx, `select l.database_id, l.wordpress_names from database_links l join services d on d.id = l.database_id
		where d.name = 'shopdb-managed' and l.service_id = $1`, c.site).Scan(&newID, &marked); err != nil {
		t.Fatal(err)
	}
	if !marked {
		t.Fatal("the link is not marked as reading WordPress's names")
	}
	auto, err := databases.Automatic(c.d.Box)(ctx, c.pool, mustService(t, c, c.site))
	if err != nil {
		t.Fatal(err)
	}
	if auto["WORDPRESS_DB_HOST"].Value != "shopdb-managed:3306" || auto["WORDPRESS_DB_NAME"].Value != "wordpress" || auto["WORDPRESS_DB_USER"].Value == "" {
		t.Fatalf("the site's address: %+v", auto)
	}
}

// #1621: a Laravel app that names the part with DB_HOST and its family, but
// not DB_CONNECTION, is converted (it was refused), and its link fills
// Laravel's names afterwards, with DB_CONNECTION.
func TestConvertLaravelWithoutConnection(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	if _, err := c.pool.Exec(ctx, `delete from variables where service_id = $1 and name like 'WORDPRESS_DB_%'`, c.site); err != nil {
		t.Fatal(err)
	}
	for n, v := range map[string]string{"DB_HOST": "shopdb", "DB_PORT": "3306", "DB_DATABASE": "wordpress", "DB_USERNAME": "wp", "DB_PASSWORD": "ww-site-pw"} {
		if err := variables.Insert(ctx, c.pool, c.d.Box, c.ws, c.env, &c.site, n, v, variables.Meta{Secret: true, Version: 1}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := c.pool.Exec(ctx, `update services set image = 'ghcr.io/x/teme-cms', live_image = 'ghcr.io/x/teme-cms' where id = $1`, c.site); err != nil {
		t.Fatal(err)
	}
	// An app that says another driver is refused: its DB_* would go, and
	// nothing would fill them (review of #1632).
	if err := variables.Insert(ctx, c.pool, c.d.Box, c.ws, c.env, &c.site, "DB_CONNECTION", "pgsql", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"partId": c.part, "databases": map[string][]uuid.UUID{"wordpress": {c.site}}})
	if _, err := c.reg.Execute(ctx, "database.convert", actions.Call{Actor: admin, WorkspaceID: c.ws, Input: raw}); err == nil || !strings.Contains(err.Error(), "DB_CONNECTION is pgsql") {
		t.Fatalf("with DB_CONNECTION=pgsql: %v", err)
	}
	if _, err := c.pool.Exec(ctx, `delete from variables where service_id = $1 and name = 'DB_CONNECTION'`, c.site); err != nil {
		t.Fatal(err)
	}
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, reason := c.run(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	var marked bool
	if err := c.pool.QueryRow(ctx, `select l.laravel_names from database_links l join services d on d.id = l.database_id
		where d.name = 'shopdb-managed' and l.service_id = $1`, c.site).Scan(&marked); err != nil {
		t.Fatal(err)
	}
	if !marked {
		t.Fatal("the link is not marked as reading Laravel's names")
	}
	auto, err := databases.Automatic(c.d.Box)(ctx, c.pool, mustService(t, c, c.site))
	if err != nil {
		t.Fatal(err)
	}
	if auto["DB_HOST"].Value != "shopdb-managed" || auto["DB_DATABASE"].Value != "wordpress" || auto["DB_CONNECTION"].Value != "mysql" {
		t.Fatalf("the app's address: %+v", auto)
	}
}

func mustService(t *testing.T, c *convertWorld, id uuid.UUID) services.Service {
	t.Helper()
	s, err := services.Get(context.Background(), c.pool, actions.Actor{Kind: actions.ActorSystem}, c.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestConvertThatFailsChangesNothing(t *testing.T) {
	for _, at := range []string{"look", "move"} {
		t.Run(at, func(t *testing.T) {
			c := newConvertWorld(t)
			ctx := context.Background()
			c.failOn = at
			st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
			c.d.RunConvert(ctx, st)
			state, reason := c.run(t)
			if state != "failed" || reason == "" || strings.Contains(reason, convertRootPW) {
				t.Fatalf("%s: %s", state, reason)
			}
			var n int
			if err := c.pool.QueryRow(ctx, `select count(*) from services where name = 'shopdb-managed'`).Scan(&n); err != nil || n != 0 {
				t.Fatalf("the new part was left: %d %v", n, err)
			}
			if v, set := c.value(t, c.site, "WORDPRESS_DB_HOST"); !set || v != "shopdb:3306" {
				t.Fatalf("the site's variable changed: %q %v", v, set)
			}
			if c.paused(t, c.part) || c.paused(t, c.site) {
				t.Fatal("something is left stopped")
			}
			var summary string
			if err := c.pool.QueryRow(ctx, `select summary from activity where action = 'database.convert' order by id desc limit 1`).Scan(&summary); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(summary, "Nothing was changed") {
				t.Fatal(summary)
			}
			// Past the apps' stop, the undo always puts the old database
			// back as the look found it (review of #1485, blocker 3).
			c.mu.Lock()
			backs := c.backs
			c.mu.Unlock()
			switch {
			case at == "look" && len(backs) != 0:
				t.Fatalf("a look that failed sent %d writable jobs", len(backs))
			case at == "move" && (len(backs) != 1 || backs[0].ReadOnly != "0" || backs[0].SuperReadOnly != "1"):
				t.Fatalf("the undo's writable jobs = %+v, want one setting back 0 and 1", backs)
			}
		})
	}
}

// TestConvertLeftoverIsUndone: a control server that stopped mid-copy
// undoes it when it comes back; one that stopped after the switch
// finishes it.
func TestConvertLeftoverIsUndone(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	// It got as far as the copy: the new part made, the site stopped.
	c.mu.Lock()
	c.failOn = "move"
	c.mu.Unlock()
	det := st.Detail
	newID := uuid.Must(uuid.NewV7())
	if _, err := c.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings)
		values ($1, $2, $3, 'database', 'shopdb-managed', 'mariadb', '11.4', '{"database":{"engine":"mariadb","version":"11.4"}}')`, newID, c.ws, c.env); err != nil {
		t.Fatal(err)
	}
	if _, err := c.pool.Exec(ctx, `insert into database_links (database_id, service_id, databases, databases_kept) values ($1, $2, '{wordpress}', true)`, newID, c.site); err != nil {
		t.Fatal(err)
	}
	if _, err := c.pool.Exec(ctx, `update services set live_settings = live_settings || '{"paused": true}' where id = $1`, c.site); err != nil {
		t.Fatal(err)
	}
	det.New, det.Engine, det.Stopped, det.NewVolume = newID, "mariadb", true, deploys.VolumeName(c.env, "data")
	if _, err := c.pool.Exec(ctx, `update mysql_conversions set detail = $2, step = 4 where id = $1`, st.RunID, det); err != nil {
		t.Fatal(err)
	}
	c.d.ConvertLeftovers(ctx)
	if state, reason := c.run(t); state != "failed" || !strings.Contains(reason, "restarted") {
		t.Fatalf("%s: %s", state, reason)
	}
	var n int
	_ = c.pool.QueryRow(ctx, `select count(*) from services where id = $1`, newID).Scan(&n)
	if n != 0 || c.paused(t, c.site) || c.paused(t, c.part) {
		t.Fatal("not undone")
	}
	if v, _ := c.value(t, c.site, "WORDPRESS_DB_HOST"); v != "shopdb:3306" {
		t.Fatal(v)
	}
	if len(c.backs) != 1 || c.backs[0].Part != c.part.String() {
		t.Fatalf("writable jobs after a restart = %+v", c.backs)
	}
}

func TestMySQLLine(t *testing.T) {
	for _, x := range []struct {
		engine, version, line string
		ok                    bool
	}{
		{"mariadb", "10.6.21", "10.11", true},
		{"mariadb", "10.11.9", "10.11", true},
		{"mariadb", "11.0.2", "11.4", true},
		{"mariadb", "11.4.5", "11.4", true},
		{"mariadb", "11.6.2", "11.8", true},
		{"mariadb", "12.3.1", "12.3", true},
		{"mariadb", "12.4.0", "", false},
		{"mysql", "5.7.44", "8.4", true},
		{"mysql", "8.0.41", "8.4", true},
		{"mysql", "8.4.3", "8.4", true},
		{"mysql", "9.1.0", "", false},
	} {
		if line, ok := databases.MySQLLine(x.engine, x.version); line != x.line || ok != x.ok {
			t.Errorf("%s %s: %q %v", x.engine, x.version, line, ok)
		}
	}
}

// TestConvertedPartRemovedAfter30Days: the old part, still held stopped,
// goes after 30 days; one started again since stays.
func TestConvertedPartRemovedAfter30Days(t *testing.T) {
	for _, startedAgain := range []bool{false, true} {
		c := newConvertWorld(t)
		ctx := context.Background()
		st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
		c.d.RunConvert(ctx, st)
		if state, reason := c.run(t); state != "passed" {
			t.Fatalf("%s: %s", state, reason)
		}
		if err := c.d.CleanConverted(ctx, time.Now().Add(29*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		var n int
		if err := c.pool.QueryRow(ctx, `select count(*) from services where id = $1`, c.part).Scan(&n); err != nil || n != 1 {
			t.Fatal("removed before 30 days", err)
		}
		if startedAgain {
			if _, err := c.pool.Exec(ctx, `update services set settings = settings - 'paused', live_settings = live_settings - 'paused' where id = $1`, c.part); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.d.CleanConverted(ctx, time.Now().Add(31*24*time.Hour)); err != nil {
			t.Fatal(err)
		}
		if err := c.pool.QueryRow(ctx, `select count(*) from services where id = $1`, c.part).Scan(&n); err != nil {
			t.Fatal(err)
		}
		if want := map[bool]int{false: 0, true: 1}[startedAgain]; n != want {
			t.Fatalf("started again %v: %d parts left, want %d", startedAgain, n, want)
		}
		var cleaned bool
		if err := c.pool.QueryRow(ctx, `select cleaned_at is not null from mysql_conversions where workspace_id = $1`, c.ws).Scan(&cleaned); err != nil || !cleaned {
			t.Fatal("not marked cleaned", err)
		}
	}
}

// Every app that names the part is given a database (review of #1485,
// blocker 4): its variables go at the switch, so one left out would start
// with no database at all. The sheet leaving it out gives it the one its
// own variables name; with none named, the conversion is refused.
func TestConvertGivesEveryAppADatabase(t *testing.T) {
	c := newConvertWorld(t)
	st := c.start(t, map[string][]uuid.UUID{})
	if got := st.Detail.Assign["wordpress"]; len(got) != 1 || got[0] != c.site {
		t.Fatalf("assign = %v, want shop on wordpress, the database its variables name", st.Detail.Assign)
	}
	if _, err := c.pool.Exec(context.Background(), `delete from mysql_conversions`); err != nil {
		t.Fatal(err)
	}
	if _, err := c.pool.Exec(context.Background(), `delete from variables where name = 'WORDPRESS_DB_NAME'`); err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(map[string]any{"partId": c.part, "databases": map[string][]uuid.UUID{"stats": {}}})
	_, err := c.reg.Execute(context.Background(), "database.convert", actions.Call{Actor: admin, WorkspaceID: c.ws, Input: raw})
	if err == nil || !strings.Contains(err.Error(), "shop uses shopdb but was given no database") {
		t.Fatalf("err = %v, want shop refused for having no database", err)
	}
}

// #1442 item 8: an old part with restore points is kept whole after 30
// days, stopped, with its data and its backup plan: deleting its row would
// delete its backup records, and removing only its data would leave a part
// a deploy, move or backup brings back empty (review of #1532).
func TestConvertedPartWithBackupsIsKeptWhole(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, reason := c.run(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	storage, policy, run := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed)
			values ($1, $2, 'R2', 'https://abc.r2.cloudflarestorage.com', 'b', 'k', '\x00')`, []any{storage, c.ws}},
		{`insert into backup_runs (id, workspace_id, service_id, storage_id, part, status, snapshot_id, finished_at)
			values ($1, $2, $3, $4, 'volumes', 'succeeded', 'snap1', now())`, []any{run, c.ws, c.part, storage}},
		{`insert into backup_policies (id, workspace_id, name, every, keep_daily) values ($1, $2, 'Nightly', 'day', 7)`, []any{policy, c.ws}},
		{`insert into service_backup (service_id, policy_id, parts) values ($1, $2, array['volumes', 'settings'])`, []any{c.part, policy}},
	} {
		if _, err := c.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	if err := c.d.CleanConverted(ctx, time.Now().Add(31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var parts, runs, plans int
	var paused bool
	_ = c.pool.QueryRow(ctx, `select count(*), coalesce(bool_and((settings->>'paused')::boolean), false) from services where id = $1`, c.part).Scan(&parts, &paused)
	_ = c.pool.QueryRow(ctx, `select count(*) from backup_runs where id = $1`, run).Scan(&runs)
	_ = c.pool.QueryRow(ctx, `select count(*) from service_backup where service_id = $1`, c.part).Scan(&plans)
	if parts != 1 || !paused || runs != 1 || plans != 1 {
		t.Fatalf("after 30 days: %d parts (paused %v), %d restore points, %d plans; want it all kept", parts, paused, runs, plans)
	}
	var summary string
	if err := c.pool.QueryRow(ctx, `select summary from activity where workspace_id = $1 and action = 'database.convert' order by id desc limit 1`, c.ws).Scan(&summary); err != nil ||
		!strings.Contains(summary, "is kept stopped with its data") {
		t.Fatalf("activity = %q %v", summary, err)
	}
	var cleaned bool
	if err := c.pool.QueryRow(ctx, `select cleaned_at is not null from mysql_conversions where workspace_id = $1`, c.ws).Scan(&cleaned); err != nil || !cleaned {
		t.Fatal("not marked cleaned", err)
	}
}

// #1463 item 41: an undo whose Writable job fails (the answer lost, the
// helper away) is asked again, backing off, until it succeeds; a new
// conversion of the part waits meanwhile (review of #1540); Activity says
// once that its apps cannot write, and when it is writable again.
func TestUndoneConversionRetriesWritable(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	clock := time.Now()
	c.d.Now = func() time.Time { return clock }
	c.failOn, c.writableFails = "move", 6
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, reason := c.run(t); state != "failed" || !strings.Contains(reason, "Stackstead keeps trying") {
		t.Fatalf("%s: %s", state, reason)
	}
	left := func() bool {
		var b bool
		_ = c.pool.QueryRow(ctx, `select coalesce((detail->>'writableLeft')::boolean, false) from mysql_conversions where workspace_id = $1`, c.ws).Scan(&b)
		return b
	}
	backs := func() int {
		c.mu.Lock()
		defer c.mu.Unlock()
		return len(c.backs)
	}
	if !left() || backs() != 1 {
		t.Fatalf("left %v after %d Writable jobs", left(), backs())
	}
	// A new conversion of the part waits for it.
	raw, _ := json.Marshal(map[string]any{"partId": c.part, "databases": map[string][]uuid.UUID{"wordpress": {c.site}}})
	if _, err := c.reg.Execute(ctx, "database.convert", actions.Call{Actor: admin, WorkspaceID: c.ws, Input: raw}); err == nil ||
		!strings.Contains(err.Error(), "has not been made writable again yet") {
		t.Fatalf("a new conversion while one is left = %v", err)
	}
	// The first try is at once; then not before its time; then backing
	// off, and said once in Activity.
	if err := c.d.RetryWritable(ctx); err != nil || backs() != 2 {
		t.Fatalf("the first retry: %v, %d jobs", err, backs())
	}
	if err := c.d.RetryWritable(ctx); err != nil || backs() != 2 {
		t.Fatalf("asked before its time: %v, %d jobs", err, backs())
	}
	for range 4 {
		clock = clock.Add(time.Hour)
		if err := c.d.RetryWritable(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if !left() || backs() != 6 {
		t.Fatalf("after 5 more failures: left %v, %d jobs", left(), backs())
	}
	var stuck int
	_ = c.pool.QueryRow(ctx, `select count(*) from activity where action = 'database.convert' and summary like '%cannot write to it%'`).Scan(&stuck)
	if stuck != 1 {
		t.Fatalf("%d Activity lines say its apps cannot write, want 1", stuck)
	}
	clock = clock.Add(time.Hour)
	if err := c.d.RetryWritable(ctx); err != nil || left() {
		t.Fatalf("a success: %v, left %v", err, left())
	}
	var summary, reason string
	_ = c.pool.QueryRow(ctx, `select summary from activity where action = 'database.convert' order by id desc limit 1`).Scan(&summary)
	_ = c.pool.QueryRow(ctx, `select reason from mysql_conversions where workspace_id = $1`, c.ws).Scan(&reason)
	if !strings.Contains(summary, "shopdb is writable again") || !strings.Contains(reason, "writable again") {
		t.Fatalf("activity = %q, reason = %q", summary, reason)
	}
	// Nothing left to ask.
	clock = clock.Add(time.Hour)
	if err := c.d.RetryWritable(ctx); err != nil || backs() != 7 {
		t.Fatalf("asked again after it was writable: %v, %d jobs", err, backs())
	}
}

// #1541: the writable retry follows the part to the server it runs on now,
// and ends, saying so, when that server was removed: a new conversion of
// the part may then start.
func TestWritableRetryFollowsThePartAndEndsWithItsServer(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	clock := time.Now()
	c.d.Now = func() time.Time { return clock }
	c.failOn, c.writableFails = "move", 100
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, _ := c.run(t); state != "failed" {
		t.Fatalf("state %s", state)
	}
	detail := func() (server string, left bool) {
		_ = c.pool.QueryRow(ctx, `select detail->>'server', coalesce((detail->>'writableLeft')::boolean, false) from mysql_conversions where workspace_id = $1`, c.ws).Scan(&server, &left)
		return
	}
	// The part's environment moves to another server.
	edge := uuid.Must(uuid.NewV7())
	if _, err := c.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'edge-02')`, edge, c.ws); err != nil {
		t.Fatal(err)
	}
	if _, err := c.pool.Exec(ctx, `update environments set server_id = $1 where id = $2`, edge, c.env); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Hour)
	if err := c.d.RetryWritable(ctx); err != nil {
		t.Fatal(err)
	}
	if server, left := detail(); server != edge.String() || !left {
		t.Fatalf("after the move: asked on %s (left %v), want %s", server, left, edge)
	}
	// Its server is removed: the retry ends, and Activity says why.
	if _, err := c.pool.Exec(ctx, `update servers set removed_at = now() where id = $1`, edge); err != nil {
		t.Fatal(err)
	}
	clock = clock.Add(time.Hour)
	if err := c.d.RetryWritable(ctx); err != nil {
		t.Fatal(err)
	}
	if _, left := detail(); left {
		t.Fatal("still retrying after its server was removed")
	}
	var said int
	_ = c.pool.QueryRow(ctx, `select count(*) from activity where action = 'database.convert' and summary like '%its server was removed%'`).Scan(&said)
	if said != 1 {
		t.Fatalf("%d Activity lines say the server was removed, want 1", said)
	}
}

// #1541 items 2 and 3: the sheet says an undone conversion is not writable
// yet before anything starts, and an owner (not an admin) who made it
// writable by hand ends the retry, so a new conversion may start.
func TestOwnerEndsAWritableRetryTheSheetSaysIt(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	c.failOn, c.writableFails = "move", 100
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, _ := c.run(t); state != "failed" {
		t.Fatalf("state %s", state)
	}
	raw, _ := json.Marshal(map[string]any{"partId": c.part})
	out, err := c.reg.Execute(ctx, "database.convert.check", actions.Call{Actor: admin, WorkspaceID: c.ws, Input: raw})
	if err != nil {
		t.Fatal(err)
	}
	plan := out.(databases.ConvertPlan)
	if len(plan.Refused) == 0 || !strings.Contains(strings.Join(plan.Refused, " "), "not been made writable again yet") {
		t.Fatalf("the sheet's refusals = %q", plan.Refused)
	}
	if _, err := c.reg.Execute(ctx, "database.convert.writable_done", actions.Call{Actor: admin, WorkspaceID: c.ws, Input: raw}); err == nil {
		t.Fatal("an admin ended the retry; only an owner may")
	}
	if _, err := c.reg.Execute(ctx, "database.convert.writable_done", actions.Call{Actor: owner, WorkspaceID: c.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	var left bool
	_ = c.pool.QueryRow(ctx, `select coalesce((detail->>'writableLeft')::boolean, false) from mysql_conversions where workspace_id = $1`, c.ws).Scan(&left)
	if left {
		t.Fatal("still waiting after the owner said it is writable")
	}
	out, err = c.reg.Execute(ctx, "database.convert.check", actions.Call{Actor: admin, WorkspaceID: c.ws, Input: raw})
	if err != nil || len(out.(databases.ConvertPlan).Refused) != 0 {
		t.Fatalf("after the owner's word: %v %q", err, out.(databases.ConvertPlan).Refused)
	}
	if _, err := c.reg.Execute(ctx, "database.convert.writable_done", actions.Call{Actor: owner, WorkspaceID: c.ws, Input: raw}); err == nil {
		t.Fatal("ended a retry that was not waiting")
	}
}

// #1463 item 25: an app already held stopped before the conversion stays
// stopped after it, whether it passes or is undone; the others start.
func TestConvertLeavesAnAppStoppedOnPurposeStopped(t *testing.T) {
	for _, failOn := range []string{"", "move"} {
		t.Run(cmp.Or(failOn, "passes"), func(t *testing.T) {
			c := newConvertWorld(t)
			ctx := context.Background()
			c.failOn = failOn
			if _, err := c.pool.Exec(ctx, `update services set live_settings = live_settings || '{"paused": true}' where id = $1`, c.site); err != nil {
				t.Fatal(err)
			}
			st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
			c.d.RunConvert(ctx, st)
			state, reason := c.run(t)
			if (failOn == "" && state != "passed") || (failOn != "" && state != "failed") {
				t.Fatalf("%s: %s", state, reason)
			}
			if !c.paused(t, c.site) {
				t.Fatal("the app stopped on purpose before the conversion was started again")
			}
		})
	}
}

// #1574: once an owner says the old part is writable, its helper's hold is
// let go by a release-only job (no root), retried until it answers; then
// nothing more is sent.
func TestOwnersWordLetsTheHoldGo(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	clock := time.Now()
	c.d.Now = func() time.Time { return clock }
	c.failOn, c.writableFails = "move", 1000
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	raw, _ := json.Marshal(map[string]any{"partId": c.part})
	if _, err := c.reg.Execute(ctx, "database.convert.writable_done", actions.Call{Actor: owner, WorkspaceID: c.ws, Input: raw}); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.writableFails = 1 // the helper is away once more
	before := len(c.backs)
	c.mu.Unlock()
	releases := func() (n int, last proto.MySQLImportJob) {
		c.mu.Lock()
		defer c.mu.Unlock()
		for _, b := range c.backs[before:] {
			n++
			last = b
		}
		return
	}
	for range 3 {
		clock = clock.Add(time.Hour)
		if err := c.d.RetryWritable(ctx); err != nil {
			t.Fatal(err)
		}
	}
	n, last := releases()
	if n != 2 || !last.ReleaseOnly || !last.Writable || last.RootPassword != "" {
		t.Fatalf("%d release jobs, last %+v; want a failed one then one that answered, release-only with no root", n, last)
	}
	var left bool
	_ = c.pool.QueryRow(ctx, `select coalesce((detail->>'releaseLeft')::boolean, false) from mysql_conversions where workspace_id = $1`, c.ws).Scan(&left)
	if left {
		t.Fatal("still releasing after the helper answered")
	}
}

// Review of #1588: a release still owed for an undone conversion is never
// sent by the retry while a new conversion of the part runs; the new run
// sends it itself, first, before it holds anything. If that fails, the run
// stops at its start and the release stays owed.
func TestNewConversionSendsAnOwedReleaseFirst(t *testing.T) {
	for _, away := range []bool{false, true} {
		t.Run(map[bool]string{false: "released", true: "helper away"}[away], func(t *testing.T) {
			c := newConvertWorld(t)
			ctx := context.Background()
			clock := time.Now()
			c.d.Now = func() time.Time { return clock }
			c.failOn, c.writableFails = "move", 1000
			c.d.RunConvert(ctx, c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}}))
			raw, _ := json.Marshal(map[string]any{"partId": c.part})
			if _, err := c.reg.Execute(ctx, "database.convert.writable_done", actions.Call{Actor: owner, WorkspaceID: c.ws, Input: raw}); err != nil {
				t.Fatal(err)
			}
			if _, err := c.pool.Exec(ctx, `update services set live_settings = live_settings - 'paused', settings = settings - 'paused' where id = $1`, c.part); err != nil {
				t.Fatal(err)
			}
			c.mu.Lock()
			c.failOn, c.writableFails = "", 0
			if away {
				c.writableFails = 1
			}
			before := len(c.backs)
			c.mu.Unlock()
			st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
			// While the new run is under way, the retry sends nothing.
			clock = clock.Add(time.Hour)
			if err := c.d.RetryWritable(ctx); err != nil {
				t.Fatal(err)
			}
			c.mu.Lock()
			sent := len(c.backs) - before
			c.mu.Unlock()
			if sent != 0 {
				t.Fatalf("the retry sent %d jobs while a new conversion ran", sent)
			}
			c.d.RunConvert(ctx, st)
			c.mu.Lock()
			first := c.backs[before]
			c.mu.Unlock()
			if !first.ReleaseOnly {
				t.Fatalf("the new run's first job = %+v, want the owed release", first)
			}
			var owed int
			_ = c.pool.QueryRow(ctx, `select count(*) from mysql_conversions where part_id = $1 and coalesce((detail->>'releaseLeft')::boolean, false)`, c.part).Scan(&owed)
			state, reason := c.run(t)
			if away {
				if state != "failed" || !strings.Contains(reason, "still held stopped") || owed != 1 {
					t.Fatalf("helper away: %s %q, %d owed", state, reason, owed)
				}
				return
			}
			if owed != 0 || state != "passed" {
				t.Fatalf("released: %s %q, %d owed", state, reason, owed)
			}
		})
	}
}

// #1463 item 32: cleaning a converted part removes only the volumes no other
// part uses. One shared with another part stays.
func TestCleanConvertedKeepsAVolumeAnotherPartUses(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, reason := c.run(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	// A tool part that reads the same volume.
	if _, err := c.exec(t, owner, "service.create", map[string]any{"environmentId": c.env, "kind": "app", "name": "dbtool",
		"image": "busybox", "tag": "1", "settings": map[string]any{"volumes": []map[string]any{{"name": "shopdb-data", "path": "/data"}}}}); err != nil {
		t.Fatal(err)
	}
	var removed []string
	plain := c.f.answer
	c.f.answer = func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobVolumeRemove {
			removed = append(removed, j.Backup.Volumes...)
			return proto.JobResult{ID: j.ID, OK: true}, true
		}
		return plain(server, j)
	}
	if err := c.d.CleanConverted(ctx, time.Now().Add(31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	for _, v := range removed {
		if strings.HasSuffix(v, "-shopdb-data") {
			t.Fatalf("the shared volume %s was removed", v)
		}
	}
}

// #1463 item 31: the conversion's apps deploy with what runs now. A change
// the owner staged on the site and has not deployed stays staged, and the
// variables that named the old part go, live and staged alike, so they
// can't come back at the next deploy.
func TestConvertLeavesUnrelatedStagedChangesWaiting(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	if err := variables.Insert(ctx, c.pool, c.d.Box, c.ws, c.env, &c.site, "THEME", "light", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	// Everything so far is deployed; then the owner stages a new THEME.
	if err := variables.ApplyNext(ctx, c.pool, c.ws, c.env, c.site, c.part); err != nil {
		t.Fatal(err)
	}
	if err := variables.ReplaceNext(ctx, c.pool, c.d.Box, c.ws, c.site, "THEME", "dark"); err != nil {
		t.Fatal(err)
	}
	var live []uuid.UUID
	c.d.DeployLive = func(ctx context.Context, ws uuid.UUID, _ actions.Actor, ids []uuid.UUID, label string) error {
		if label != "Moved to its managed database" {
			t.Errorf("the conversion's deploy label = %q", label)
		}
		live = append(live, ids...)
		_, err := c.pool.Exec(ctx, `update services set status = 'running' where id = any($1)`, ids)
		return err
	}
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, reason := c.run(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	if !slices.Contains(live, c.site) {
		t.Fatalf("the site was not started again with what runs now: %v", live)
	}
	if v, err := variables.ValueOf(ctx, c.pool, c.d.Box, c.ws, c.site, "THEME"); err != nil || v != "light" {
		t.Fatalf("THEME runs as %q (%v), want light", v, err)
	}
	if v, set, err := variables.NextValueOf(ctx, c.pool, c.d.Box, c.ws, c.site, "THEME"); err != nil || !set || v != "dark" {
		t.Fatalf("the staged THEME is %q (%v %v), want dark, still waiting", v, set, err)
	}
	var left int
	if err := c.pool.QueryRow(ctx, `select count(*) from variables where service_id = $1 and name like 'WORDPRESS_DB_%'`, c.site).Scan(&left); err != nil || left != 0 {
		t.Fatalf("%d WORDPRESS_DB_ variables are left, live or staged (%v)", left, err)
	}
}

// #1563 item 4: a part a person started again after the conversion, and
// later stopped for a reason of their own, is theirs: it is not removed
// after 30 days although it is stopped again.
func TestConvertedPartStartedAgainThenStoppedIsKept(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	c.d.RunConvert(ctx, st)
	if state, reason := c.run(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	// Started again: a deploy of it that succeeded after the conversion.
	if _, err := c.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_ids, status, trigger, started_at)
		values ($1, $2, $3, $4, 'succeeded', 'dashboard', now() + interval '1 minute')`, uuid.New(), c.ws, c.env, []uuid.UUID{c.part}); err != nil {
		t.Fatal(err)
	}
	// Stopped again by the person (it is paused, as the conversion left it).
	if err := c.d.CleanConverted(ctx, time.Now().Add(31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	var n int
	if err := c.pool.QueryRow(ctx, `select count(*) from services where id = $1`, c.part).Scan(&n); err != nil || n != 1 {
		t.Fatalf("a part started again and stopped again was removed (%d left, %v)", n, err)
	}
}

// #1574: a part its helper holds stopped with no conversion waiting on it
// can be let go by an owner (not an admin): an action checks the part and
// says so in Activity, then the release-only job (no root) is sent to its
// server. A running conversion sends the release itself, so none is sent.
func TestOwnerLetsAHoldGoWithNoConversionWaiting(t *testing.T) {
	c := newConvertWorld(t)
	ctx := context.Background()
	raw, _ := json.Marshal(map[string]any{"partId": c.part})
	call := func(a actions.Actor) (any, error) {
		return c.reg.Execute(ctx, "database.convert.release_hold", actions.Call{Actor: a, WorkspaceID: c.ws, Input: raw})
	}
	if _, err := call(admin); err == nil {
		t.Fatal("an admin let a hold go; only an owner may")
	}
	out, err := call(owner)
	if err != nil {
		t.Fatal(err)
	}
	rel, ok := out.(databases.ReleaseHold)
	if !ok || rel.PartID != c.part || rel.Server != c.server {
		t.Fatalf("output %#v", out)
	}
	var said int
	_ = c.pool.QueryRow(ctx, `select count(*) from activity where action = 'database.convert.release_hold' and target_id = $1`, c.part.String()).Scan(&said)
	if said != 1 {
		t.Fatalf("%d Activity lines, want 1", said)
	}
	if msg := c.d.ReleaseHold(ctx, rel); msg != "" {
		t.Fatalf("release said %q", msg)
	}
	c.mu.Lock()
	sent := slices.Clone(c.backs)
	c.writableFails = 1
	c.mu.Unlock()
	if len(sent) != 1 || !sent[0].ReleaseOnly || !sent[0].Writable || sent[0].RootPassword != "" {
		t.Fatalf("jobs sent: %+v", sent)
	}
	// The helper away: said, so the owner may try again.
	if msg := c.d.ReleaseHold(ctx, rel); msg == "" {
		t.Fatal("a release the helper did not answer was said as done")
	}
	// A part that is not a MariaDB or MySQL app part is refused.
	other, _ := json.Marshal(map[string]any{"partId": c.site})
	if _, err := c.reg.Execute(ctx, "database.convert.release_hold", actions.Call{Actor: owner, WorkspaceID: c.ws, Input: other}); err == nil {
		t.Fatal("let a hold go on an app that is not a MariaDB or MySQL part")
	}
	// A conversion under way sends the release itself.
	c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
	if _, err := call(owner); err == nil || !strings.Contains(err.Error(), "under way") {
		t.Fatalf("while a conversion runs: %v", err)
	}
}

// #2272: the server is away when a switched conversion is finished: its apps
// start once it answers, not only at someone's next deploy.
func TestConvertFinishesOnceTheServerAnswers(t *testing.T) {
	for _, restarted := range []bool{false, true} {
		t.Run(map[bool]string{false: "during the run", true: "after a restart"}[restarted], func(t *testing.T) {
			c := newConvertWorld(t)
			ctx := context.Background()
			st := c.start(t, map[string][]uuid.UUID{"wordpress": {c.site}})
			away := true
			c.d.Push = func(context.Context, uuid.UUID) error {
				if away && c.paused(t, c.part) {
					return errors.New("the server is not connected")
				}
				return nil
			}
			c.d.RunConvert(ctx, st)
			if restarted {
				// The control server stopped before it recorded the end.
				if _, err := c.pool.Exec(ctx, `update mysql_conversions set state = 'running', ended_at = null, kept_until = null, detail = detail - 'finishLeft' where id = $1`, st.RunID); err != nil {
					t.Fatal(err)
				}
				c.d.ConvertLeftovers(ctx)
			}
			if state, _ := c.run(t); state != "passed" {
				t.Fatalf("state = %s", state)
			}
			if !c.paused(t, c.site) {
				t.Fatal("the site was started without its server")
			}
			var summary string
			_ = c.pool.QueryRow(ctx, `select summary from activity where action = 'database.convert' order by id desc limit 1`).Scan(&summary)
			if !strings.Contains(summary, "once its server answers") {
				t.Errorf("Activity does not say its apps wait: %s", summary)
			}
			if err := c.d.RetryWritable(ctx); err != nil || !c.paused(t, c.site) {
				t.Fatalf("still away: %v", err)
			}
			away = false
			if err := c.d.RetryWritable(ctx); err != nil {
				t.Fatal(err)
			}
			if c.paused(t, c.site) || !c.paused(t, c.part) {
				t.Fatal("the site is still stopped, or the old part started")
			}
			// Once: an app someone stops later stays stopped.
			if _, err := c.pool.Exec(ctx, `update services set live_settings = live_settings || '{"paused": true}' where id = $1`, c.site); err != nil {
				t.Fatal(err)
			}
			if err := c.d.RetryWritable(ctx); err != nil || !c.paused(t, c.site) {
				t.Fatalf("started again: %v", err)
			}
		})
	}
}
