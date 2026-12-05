// Tests for the final review's findings on the Phase 6 branch: Redis is
// stopped here before its last copy and loaded after, finish works with
// volumes and a service left on Dokploy, copying again leaves switched
// services alone, no secret is kept or returned in plain text, a database
// that fails holds back its apps, an app does not switch before its
// database, a failed stop here leaves Dokploy running, interrupted runs are
// recovered, only the move's server is a target, Compose stacks are not
// switched yet, Dokploy is started again only for a failed service, and a
// volume two apps share is planned once.
package importer_test

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRedisStoppedHereBeforeItsLastCopy(t *testing.T) {
	w := newWorld(t)
	id, project, s := w.switchReady(t)
	cache := w.service(t, project, "cache")
	if err := w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), w.webAndDB(t, id)); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(s.stopped, cache) {
		t.Fatalf("the new Redis was not stopped before its last copy: stopped %v, log %v", s.stopped, s.log)
	}
	if i, j := slices.Index(s.log, "copy redis"), slices.Index(s.log, "start"); i < 0 || j < i {
		t.Fatalf("Redis was not started after its copy: %v", s.log)
	}
}

func (w *world) setState(t *testing.T, id, key, state string) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `update import_items set state = $3 where move_id = $1 and key = $2`, id, key, state); err != nil {
		t.Fatal(err)
	}
}

func TestFinishWithVolumesAndALeftBehindService(t *testing.T) {
	w := newWorld(t)
	id, _, _ := w.switchReady(t)
	for _, k := range []string{"application:a1", "postgres:pg1", "redis:rd1"} {
		w.setState(t, id, k, "switched")
	}
	w.setState(t, id, "application:a2", "failed")
	w.must(t, "import.start_on_dokploy", map[string]any{"id": id, "itemId": w.itemID(t, id, "application:a2")})
	if state, _ := w.itemState(t, w.itemID(t, id, "application:a2")); state != "stays" {
		t.Fatalf("a service started on Dokploy again is %s, want stays", state)
	}
	w.must(t, "import.finish", map[string]any{"id": id})
}

func TestCopyAgainLeavesSwitchedAlone(t *testing.T) {
	w := newWorld(t)
	id, _, _, _, err := w.copied(t)
	if err != nil {
		t.Fatal(err)
	}
	w.setState(t, id, "application:a1", "switched")
	jobs := &fakeJobs{}
	w.runner.Jobs = jobs
	if err := w.runner.Copy(context.Background(), w.ws, uuid.MustParse(id), nil); err != nil {
		t.Fatal(err)
	}
	for _, j := range jobs.jobs {
		for _, it := range j.Import.Items {
			if j.Kind == proto.JobImportCopy && it.Name == "web-uploads" {
				t.Fatal("copying again overwrote a switched service's volume")
			}
		}
	}
	if state, _ := w.itemState(t, w.itemID(t, id, "application:a1")); state != "switched" {
		t.Fatalf("a switched service became %s", state)
	}
}

func TestNoSecretKeptOrShownInPlainText(t *testing.T) {
	w := newWorld(t)
	id := w.connect(t)
	w.choose(t, id)
	raw, _ := json.Marshal(w.must(t, "import.plan", map[string]any{"id": id}))
	w.must(t, "import.build", map[string]any{"id": id})
	var stored string
	_ = w.pool.QueryRow(context.Background(), `select string_agg(becomes::text, ' ') from import_items where move_id = $1`, id).Scan(&stored)
	for _, secret := range []string{"s3cretPW", "r3disPW", "sk_live_1"} {
		if strings.Contains(string(raw), secret) || strings.Contains(stored, secret) {
			t.Fatalf("%q is in the plan's answer or the stored items", secret)
		}
	}
}

func TestDatabaseFailureHoldsItsApps(t *testing.T) {
	w := newWorld(t)
	id, project, s := w.switchReady(t)
	s.failCheck = func(it proto.ImportItem) bool { return it.Kind == "postgres" }
	_ = w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), w.webAndDB(t, id))
	if state, detail := w.itemState(t, w.itemID(t, id, "application:a1")); state != "failed" || !strings.Contains(detail, "db") {
		t.Fatalf("web is %s (%s) after its database failed", state, detail)
	}
	if web := w.service(t, project, "web"); slices.Contains(s.started, web) {
		t.Fatalf("web started on a database that failed its check: %v", s.log)
	}
}

func TestAppDoesNotSwitchBeforeItsDatabase(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	_ = w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), []uuid.UUID{uuid.MustParse(w.itemID(t, id, "application:a1"))})
	if state, detail := w.itemState(t, w.itemID(t, id, "application:a1")); state != "failed" || !strings.Contains(detail, "together") {
		t.Fatalf("web alone is %s (%s)", state, detail)
	}
	if len(s.log) != 0 {
		t.Fatalf("an app switching ahead of its database ran steps: %v", s.log)
	}
}

func TestFailedStopHereLeavesDokployRunning(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	s.stopErr = errors.New("the server did not answer")
	_ = w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), w.webAndDB(t, id))
	for _, l := range s.log {
		if strings.HasPrefix(l, "dokploy application.stop") {
			t.Fatalf("Dokploy was stopped though the copy here still runs: %v", s.log)
		}
	}
}

func TestRecoverMarksInterruptedItems(t *testing.T) {
	w := newWorld(t)
	id, _, _ := w.switchReady(t)
	w.setState(t, id, "application:a1", "switching")
	w.setState(t, id, "postgres:pg1", "copying")
	w.runner.Recover(context.Background())
	for _, k := range []string{"application:a1", "postgres:pg1"} {
		if state, detail := w.itemState(t, w.itemID(t, id, k)); state != "failed" || !strings.Contains(detail, "restarted") {
			t.Fatalf("%s is %s (%s)", k, state, detail)
		}
	}
}

func TestBuildRefusesAnotherServer(t *testing.T) {
	w := newWorld(t)
	other := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(context.Background(), `insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'other-01', '198.51.100.30')`, other, w.ws); err != nil {
		t.Fatal(err)
	}
	id := w.connect(t)
	w.choose(t, id)
	if _, err := w.exec(owner, "import.build", map[string]any{"id": id, "targets": map[string]any{"e1": other}}); err == nil {
		t.Fatal("an environment was sent to a server the move's key does not allow")
	}
}

func TestComposeNotSwitchedYet(t *testing.T) {
	w := newWorld(t)
	id, project, s := w.switchReady(t)
	var item uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `insert into import_items (id, move_id, key, kind, name, dokploy_id, grade, becomes, state, service_id)
		values ($1, $2, 'compose:c9', 'compose', 'stats', 'c9', 'comes', '{"Kind":"compose"}', 'copied', $3) returning id`,
		uuid.Must(uuid.NewV7()), id, w.service(t, project, "web")).Scan(&item); err != nil {
		t.Fatal(err)
	}
	_ = w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), []uuid.UUID{item})
	if state, detail := w.itemState(t, item.String()); state != "failed" || !strings.Contains(detail, "Compose") || len(s.log) != 0 {
		t.Fatalf("compose: %s (%s), log %v", state, detail, s.log)
	}
}

func TestStartOnDokployOnlyForFailed(t *testing.T) {
	w := newWorld(t)
	id, _, _ := w.switchReady(t)
	w.setState(t, id, "application:a1", "switching")
	if _, err := w.exec(owner, "import.start_on_dokploy", map[string]any{"id": id, "itemId": w.itemID(t, id, "application:a1")}); err == nil {
		t.Fatal("started on Dokploy in the middle of its switch")
	}
}

func TestSharedVolumePlannedOnce(t *testing.T) {
	m := []dokploy.Mount{{Type: "volume", VolumeName: "shared", MountPath: "/s"}}
	p := dokploy.Project{ProjectID: "p", Environments: []dokploy.Environment{{EnvironmentID: "e", Name: "production",
		Applications: []dokploy.ServiceRef{{ID: "a"}, {ID: "b"}}}}}
	d := importer.Details{Apps: map[string]dokploy.Application{
		"a": {ApplicationID: "a", Name: "a", AppName: "a-1", SourceType: "docker", DockerImage: "x:1", Mounts: m},
		"b": {ApplicationID: "b", Name: "b", AppName: "b-1", SourceType: "docker", DockerImage: "x:1", Mounts: m}}}
	r, err := importer.Map(p, d)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range r.Items {
		if it.Key == "volume:shared" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("the shared volume is planned %d times", n)
	}
}

// #607: two apps that mount the same server folder share one volume.
func TestSharedFolderIsOneVolume(t *testing.T) {
	m := []dokploy.Mount{{Type: "bind", HostPath: "/srv/uploads", MountPath: "/data"}}
	p := dokploy.Project{ProjectID: "p", Environments: []dokploy.Environment{{EnvironmentID: "e", Name: "production",
		Applications: []dokploy.ServiceRef{{ID: "a"}, {ID: "b"}}}}}
	d := importer.Details{Apps: map[string]dokploy.Application{
		"a": {ApplicationID: "a", Name: "web", AppName: "web-1", SourceType: "docker", DockerImage: "x:1", Mounts: m},
		"b": {ApplicationID: "b", Name: "worker", AppName: "worker-1", SourceType: "docker", DockerImage: "x:1", Mounts: m}}}
	r, err := importer.Map(p, d)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, it := range r.Items {
		if it.Key == "bind:/srv/uploads" {
			n++
		}
	}
	vols := map[string]bool{}
	for _, it := range r.Items {
		for _, v := range it.Becomes.Volumes {
			if v.FromHost == "/srv/uploads" {
				vols[v.Name] = true
			}
		}
	}
	if n != 1 || len(vols) != 1 {
		t.Fatalf("the shared folder is copied %d times into volumes %v", n, vols)
	}
}

// #574: a database never switches ahead of an app that still writes to it.
func TestDatabaseDoesNotSwitchAheadOfItsApps(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	db := w.itemID(t, id, "postgres:pg1")
	_ = w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), []uuid.UUID{uuid.MustParse(db)})
	if state, detail := w.itemState(t, db); state != "failed" || !strings.Contains(detail, "together with the apps") {
		t.Fatalf("the database alone is %s (%s)", state, detail)
	}
	for _, l := range s.log {
		if strings.Contains(l, ".stop") {
			t.Fatalf("something was stopped on Dokploy: %v", s.log)
		}
	}
}

// #1306 step 1: the moved app's production copy is Dokploy's default
// environment, whichever Dokploy lists first.
func TestBuildMarksDokploysDefaultAsProduction(t *testing.T) {
	dokployEarlierEnvs = `{"environmentId":"e0","name":"preview","isDefault":false,"applications":[]},`
	t.Cleanup(func() { dokployEarlierEnvs = "" })
	w := newWorld(t)
	id := w.connect(t)
	w.choose(t, id)
	w.must(t, "import.plan", map[string]any{"id": id})
	w.must(t, "import.build", map[string]any{"id": id})
	var n int
	var name string
	if err := w.pool.QueryRow(context.Background(), `select (select count(*) from environments where project_id = p.id), e.name
		from projects p join environments e on e.id = p.production_env_id where p.workspace_id = $1 and p.name = 'shop'`, w.ws).Scan(&n, &name); err != nil {
		t.Fatal(err)
	}
	if n != 2 || name != "production" {
		t.Fatalf("%d copies, production is %q; want 2, Dokploy's default", n, name)
	}
}
