// A Compose import's MariaDB database (#96, decision 0020 section 7): the
// look for the volume an earlier run of the stack left, and its copy.
package backups_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

type importWorld struct {
	*world
	f       *fleet
	d       *backups.Deps
	db      uuid.UUID // shopdb: the managed MariaDB the import made
	site    uuid.UUID // shop: WordPress on it
	mu      sync.Mutex
	volumes []proto.VolumeInfo
	look    proto.MySQLImportResult
	moves   []proto.MySQLImportJob
	moveErr string
	deploys [][]uuid.UUID
	kinds   []proto.JobKind // every job sent to the server
}

func newImportWorld(t *testing.T, line string, moving bool) *importWorld {
	t.Helper()
	ctx := context.Background()
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	d := w.withBackups(t, f)
	databases.RegisterActions(w.reg, d.Box)
	c := &importWorld{world: w, f: f, d: d}
	s, err := w.exec(t, owner, "service.create", map[string]any{"environmentId": w.env, "kind": "app", "name": "shop", "image": "wordpress", "tag": "6", "settings": map[string]any{"port": 80}})
	if err != nil {
		t.Fatal(err)
	}
	c.site = s["id"].(uuid.UUID)
	// Just made by the import, never deployed: world.exec counts what it makes
	// as deployed (#1683), so this one is put back.
	if _, err := w.pool.Exec(ctx, `update services set live_settings = null, live_image = null, live_tag = null where id = $1`, c.site); err != nil {
		t.Fatal(err)
	}
	tx, err := w.pool.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	env, err := projects.GetEnvironment(ctx, tx, actions.Actor{Kind: actions.ActorSystem}, w.ws, w.env)
	if err != nil {
		t.Fatal(err)
	}
	if c.db, err = databases.Create(ctx, tx, d.Box, w.ws, env, "shopdb", databases.Settings{Engine: "mariadb", Version: line}); err != nil {
		t.Fatal(err)
	}
	if _, err := tx.Exec(ctx, `insert into database_links (database_id, service_id) values ($1, $2)`, c.db, c.site); err != nil {
		t.Fatal(err)
	}
	src := databases.ImportSource{Engine: "mariadb", Line: line, Moving: moving, DataVolume: "db-data", Project: "shop", Database: "wp"}
	if err := databases.QueueImport(ctx, tx, w.ws, c.db, src, map[uuid.UUID]string{c.site: "wordpress"}, "o@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	d.Deploy = func(ctx context.Context, ws uuid.UUID, _ actions.Actor, ids []uuid.UUID) error {
		c.mu.Lock()
		c.deploys = append(c.deploys, ids)
		c.mu.Unlock()
		_, err := w.pool.Exec(ctx, `update services set live_image = image, live_tag = tag, live_settings = settings, status = 'running' where id = any($1)`, ids)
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
		c.mu.Lock()
		defer c.mu.Unlock()
		c.kinds = append(c.kinds, j.Kind)
		switch j.Kind {
		case proto.JobVolumeList:
			return proto.JobResult{ID: j.ID, OK: true, VolumeList: &proto.VolumeList{Volumes: c.volumes}}, true
		case proto.JobMySQLImport:
			m := *j.MySQLImport
			if m.Look {
				look := c.look
				return proto.JobResult{ID: j.ID, OK: true, MySQLImport: &look}, true
			}
			c.moves = append(c.moves, m)
			if c.moveErr != "" {
				return proto.JobResult{ID: j.ID, OK: false, Message: c.moveErr}, true
			}
			return proto.JobResult{ID: j.ID, OK: true, MySQLImport: &proto.MySQLImportResult{Engine: "mariadb", Version: c.look.Version,
				Databases: []proto.MySQLFound{{Name: "wordpress"}, {Name: "wp"}}}}, true
		}
		return proto.JobResult{}, false
	}
	return c
}

func (c *importWorld) withData(version string) {
	c.volumes = []proto.VolumeInfo{
		{Name: "shop_db-data", Labels: map[string]string{"com.docker.compose.project": "shop", "com.docker.compose.volume": "db-data"}},
		// The same volume name in another stack is someone else's data.
		{Name: "blog_db-data", Labels: map[string]string{"com.docker.compose.project": "blog", "com.docker.compose.volume": "db-data"}},
	}
	c.look = proto.MySQLImportResult{Engine: "mariadb", Version: version, Image: "sha256:" + strings.Repeat("ab", 32), Bytes: 40 << 20}
}

func (c *importWorld) result(t *testing.T) (state, reason string, det databases.ImportDetail) {
	t.Helper()
	if err := c.pool.QueryRow(context.Background(), `select state, reason, detail from mysql_conversions where kind = 'import' and database_id = $1
		order by started_at desc limit 1`, c.db).Scan(&state, &reason, &det); err != nil {
		t.Fatal(err)
	}
	return state, reason, det
}

func (c *importWorld) held(t *testing.T, id uuid.UUID) bool {
	t.Helper()
	var p bool
	// Held by Stackstead, marked so: not stopped by a person (#1716).
	if err := c.pool.QueryRow(context.Background(), `select coalesce((settings->>'paused')::boolean, false) and coalesce((settings->>'held')::boolean, false) from services where id = $1`, id).Scan(&p); err != nil {
		t.Fatal(err)
	}
	return p
}

func (c *importWorld) version(t *testing.T) string {
	t.Helper()
	var v string
	if err := c.pool.QueryRow(context.Background(), `select settings->'database'->>'version' from services where id = $1`, c.db).Scan(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func TestImportWithNoDataStartsEmpty(t *testing.T) {
	c := newImportWorld(t, "11.4", false)
	c.volumes = []proto.VolumeInfo{{Name: "blog_db-data", Labels: map[string]string{"com.docker.compose.project": "blog", "com.docker.compose.volume": "db-data"}}}
	if !c.held(t, c.db) || !c.held(t, c.site) {
		t.Fatal("not held while it waits")
	}
	c.d.StartImports(context.Background())
	state, reason, _ := c.result(t)
	if state != "passed" || !strings.Contains(reason, "no data on the server") {
		t.Fatalf("%s: %s", state, reason)
	}
	if c.held(t, c.db) || c.held(t, c.site) || len(c.moves) != 0 || len(c.deploys) != 0 {
		t.Fatalf("held %v %v, moves %d, deploys %v", c.held(t, c.db), c.held(t, c.site), len(c.moves), c.deploys)
	}
	var kept bool
	if err := c.pool.QueryRow(context.Background(), `select databases_kept from database_links where database_id = $1`, c.db).Scan(&kept); err != nil || kept {
		t.Fatal("an empty import's link keeps databases", err)
	}
}

func TestImportCopiesTheStacksVolume(t *testing.T) {
	// The data ran MariaDB 10.6: it loads into the planned 11.4, never
	// moved down; data on 11.8 under a file that said 11.4 goes to 11.8.
	for _, c := range []struct{ data, planned, want string }{{"10.6.21", "11.4", "11.4"}, {"11.8.3", "11.4", "11.8"}} {
		w := newImportWorld(t, c.planned, false)
		w.withData(c.data)
		w.d.StartImports(context.Background())
		state, reason, det := w.result(t)
		if state != "passed" || !strings.Contains(reason, "was not changed") {
			t.Fatalf("%s: %s", state, reason)
		}
		if w.version(t) != c.want || det.Line != c.want || det.Volume != "shop_db-data" {
			t.Fatalf("data %s: version %s, %+v", c.data, w.version(t), det)
		}
		if len(w.moves) != 1 || w.moves[0].Volume != "shop_db-data" || w.moves[0].Image != w.look.Image || w.moves[0].Into.ServiceID != w.db.String() ||
			len(w.moves[0].Users) != 1 || strings.Join(w.moves[0].Users[0].Databases, ",") != "wordpress" {
			t.Fatalf("the copy: %+v", w.moves)
		}
		var dbs []string
		var kept bool
		if err := w.pool.QueryRow(context.Background(), `select databases, databases_kept from database_links where database_id = $1 and service_id = $2`, w.db, w.site).Scan(&dbs, &kept); err != nil {
			t.Fatal(err)
		}
		if !kept || strings.Join(dbs, ",") != "wordpress" {
			t.Fatalf("the link: %v %v", dbs, kept)
		}
		// The part started for the copy; the site is let go.
		if w.held(t, w.db) || w.held(t, w.site) || len(w.deploys) != 1 || w.deploys[0][0] != w.db {
			t.Fatalf("held %v %v, deploys %v", w.held(t, w.db), w.held(t, w.site), w.deploys)
		}
	}
}

func TestImportThatCannotHoldsItStopped(t *testing.T) {
	for _, c := range []struct {
		name, why string
		set       func(*importWorld)
	}{
		{"two volumes", "everal volumes", func(w *importWorld) {
			w.volumes = append(w.volumes, proto.VolumeInfo{Name: deploys.VolumeName(w.env, "db-data")})
		}},
		{"image gone", "can't be read safely: No container", func(w *importWorld) {
			w.look.Image, w.look.ImageWords = "", "No container that held it is left."
		}},
		{"newer", "newer than Stackstead offers", func(w *importWorld) { w.look.Version = "13.1.0" }},
		{"mysql data", "holds MySQL data", func(w *importWorld) { w.look.Engine = "mysql" }},
		{"room", "not enough room", func(w *importWorld) { w.look.Room = "There is not enough room on the server." }},
		{"copy", "does not match", func(w *importWorld) { w.moveErr = "The data moved, but it does not match the old database." }},
	} {
		t.Run(c.name, func(t *testing.T) {
			w := newImportWorld(t, "11.4", false)
			w.withData("11.4.5")
			c.set(w)
			w.d.StartImports(context.Background())
			state, reason, _ := w.result(t)
			if state != "failed" || !strings.Contains(reason, c.why) || !strings.Contains(reason, "held stopped") {
				t.Fatalf("%s: %s", state, reason)
			}
			if !w.held(t, w.db) || !w.held(t, w.site) {
				t.Fatal("not held")
			}
			// Import again: the same run, once the cause is put right.
			raw, _ := json.Marshal(map[string]any{"databaseId": w.db})
			if _, err := w.reg.Execute(context.Background(), "database.import.again", actions.Call{Actor: owner, WorkspaceID: w.ws, Input: raw}); err != nil {
				t.Fatal(err)
			}
			w.withData("11.4.5")
			w.moveErr = ""
			w.d.StartImports(context.Background())
			if state, reason, _ := w.result(t); state != "passed" {
				t.Fatalf("again: %s: %s", state, reason)
			}
		})
	}
}

func TestImportLeftoverIsHeld(t *testing.T) {
	c := newImportWorld(t, "11.4", false)
	ctx := context.Background()
	// Cut short at the copy; a second, not started, waits for its turn.
	if _, err := c.pool.Exec(ctx, `update mysql_conversions set step = 3 where database_id = $1`, c.db); err != nil {
		t.Fatal(err)
	}
	c.d.ImportLeftovers(ctx)
	state, reason, _ := c.result(t)
	if state != "failed" || !strings.Contains(reason, "control server restarted") || !c.held(t, c.db) {
		t.Fatalf("%s: %s", state, reason)
	}
}

// An import cut short after it let the part and its apps go (review of
// #1485, blocker 5b) holds live data: a restart finishes it, and never
// holds the part or removes its volume.
func TestImportLeftoverAfterLetGoIsFinished(t *testing.T) {
	c := newImportWorld(t, "11.4", false)
	ctx := context.Background()
	c.withData("11.4.5")
	c.d.StartImports(ctx)
	if state, reason, _ := c.result(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	_, _, det := c.result(t)
	if !det.LetGo {
		t.Fatal("the let go was not recorded")
	}
	// As if the control server stopped between the let go and the result.
	if _, err := c.pool.Exec(ctx, `update mysql_conversions set state = 'running', reason = '', ended_at = null where database_id = $1`, c.db); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	c.kinds = nil
	c.mu.Unlock()
	c.d.ImportLeftovers(ctx)
	state, reason, _ := c.result(t)
	if state != "passed" || !strings.Contains(reason, "finished after the control server restarted") {
		t.Fatalf("%s: %s", state, reason)
	}
	if c.held(t, c.db) || c.held(t, c.site) {
		t.Fatal("held after the let go")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, k := range c.kinds {
		if k == proto.JobVolumeRemove {
			t.Fatal("the part's volume was removed after the let go")
		}
	}
}

// The apps already live are started again after an import with what runs
// now, not with what is staged (#1653): a shared change waiting for the
// owner's deploy stays waiting, as after a conversion (#1649).
func TestImportRestartsLiveAppsWithWhatRunsNow(t *testing.T) {
	c := newImportWorld(t, "11.4", false)
	ctx := context.Background()
	c.withData("11.4.5")
	// The site was live before the import; REGION is a shared variable that
	// already runs as "old", and the owner staged "new" and has not deployed
	// it (#1864).
	if _, err := c.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag, status = 'running' where id = $1`, c.site); err != nil {
		t.Fatal(err)
	}
	if err := variables.Insert(ctx, c.pool, c.d.Box, c.ws, c.env, nil, "REGION", "old", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if err := variables.ApplyNext(ctx, c.pool, c.ws, c.env); err != nil {
		t.Fatal(err)
	}
	var regionID uuid.UUID
	if err := c.pool.QueryRow(ctx, `select id from variables where environment_id = $1 and service_id is null and name = 'REGION'`, c.env).Scan(&regionID); err != nil {
		t.Fatal(err)
	}
	sealed, err := c.d.Box.Seal([]byte("new"), "variables:"+regionID.String())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.pool.Exec(ctx, `update variables set next = '{"version": 2}', next_value_sealed = $2 where id = $1`, regionID, sealed); err != nil {
		t.Fatal(err)
	}
	// A deploy with the staged changes included puts every one live for a part
	// that already ran; a part's first deploy leaves shared ones staged
	// (#1653). The live one changes nothing staged.
	c.d.Deploy = func(ctx context.Context, ws uuid.UUID, _ actions.Actor, ids []uuid.UUID) error {
		c.mu.Lock()
		c.deploys = append(c.deploys, ids)
		c.mu.Unlock()
		var ran bool
		if err := c.pool.QueryRow(ctx, `select bool_or(live_settings is not null) from services where id = any($1)`, ids).Scan(&ran); err != nil {
			return err
		}
		if _, err := c.pool.Exec(ctx, `update services set live_image = image, live_tag = tag, live_settings = settings, status = 'running' where id = any($1)`, ids); err != nil {
			return err
		}
		if ran {
			return variables.ApplyNext(ctx, c.pool, ws, c.env)
		}
		return nil
	}
	var liveDeploys [][]uuid.UUID
	var liveLabel string
	c.d.DeployLive = func(ctx context.Context, ws uuid.UUID, _ actions.Actor, ids []uuid.UUID, label string) error {
		liveLabel = label
		liveDeploys = append(liveDeploys, ids)
		return nil
	}
	c.d.StartImports(ctx)
	if state, reason, _ := c.result(t); state != "passed" {
		t.Fatalf("%s: %s", state, reason)
	}
	if len(liveDeploys) != 1 || !slices.Contains(liveDeploys[0], c.site) {
		t.Fatalf("the live site was not started again with what runs now: %v", liveDeploys)
	}
	if liveLabel == "" || strings.Contains(liveLabel, "managed database") {
		t.Errorf("the import's deploy label = %q, want words about the import", liveLabel)
	}
	live, err := variables.EnvValuesOf(ctx, c.pool, c.d.Box, c.ws, c.env, variables.Live)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, v := range live {
		if v.Name == "REGION" {
			found = true
			if v.Value != "old" {
				t.Errorf("the shared REGION, live as old and staged as new, runs as %q after the import", v.Value)
			}
		}
	}
	if !found {
		t.Error("the shared REGION is missing from the live values after the import")
	}
}
