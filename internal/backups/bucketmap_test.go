// #1097: the bucket says by itself which folder and restore point is which
// app and part. Each backup job carries the map the helper writes beside it,
// and the dashboard says where in the bucket each service's backups are.
package backups_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func mapOf(files []proto.BucketFile) map[string]string {
	out := map[string]string{}
	for _, f := range files {
		out[f.Key] = string(f.Body)
	}
	return out
}

func TestBackupJobCarriesTheBucketMap(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	// The app keeps every change too: its WAL folder gets a README naming it.
	gen := uuid.Must(uuid.NewV7())
	if _, err := x.pool.Exec(ctx, `insert into pitr_generations (id, workspace_id, service_id, storage_id, timeline, prefix, start_reason, started_at)
		values ($1, $2, $3, $4, 't1', $5, 'on', $6)`, gen, x.ws, x.app, x.st, proto.WALPrefix(x.app.String(), gen.String()), at(1, 0)); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 0))
	var job *proto.BackupJob
	x.f.mu.Lock()
	for _, j := range x.f.sent {
		if j.Kind == proto.JobBackup {
			job = j.Backup
		}
	}
	x.f.mu.Unlock()
	if job == nil {
		t.Fatal("no backup job was sent")
	}
	ws := x.ws.String()
	for _, f := range job.Map {
		if !proto.ValidMapKey(f.Key, ws) {
			t.Fatalf("map key %s would be refused", f.Key)
		}
	}
	m := mapOf(job.Map)
	if !strings.Contains(m["stackstead/README.txt"], "restic") || !strings.Contains(m["stackstead/README.txt"], "wal/<database id>") {
		t.Fatalf("top README = %q", m["stackstead/README.txt"])
	}
	readme := m["stackstead/"+ws+"/README.txt"]
	for _, want := range []string{`workspace "W"`, "== Shop ==", "shop-web", "environment production", "--host " + x.app.String(),
		"--tag part:settings", "settings.json", "shop-backups/stackstead/wal/" + x.app.String()} {
		if !strings.Contains(readme, want) {
			t.Errorf("workspace README lacks %q:\n%s", want, readme)
		}
	}
	if strings.Contains(readme, "K003-very-secret") {
		t.Fatal("the storage's secret key is in the map")
	}
	var contents struct {
		Workspace string `json:"workspace"`
		Services  []struct {
			ServiceID  uuid.UUID `json:"serviceId"`
			App        string    `json:"app"`
			Name       string    `json:"name"`
			ResticHost string    `json:"resticHost"`
			Parts      []string  `json:"parts"`
			WAL        []struct {
				Prefix string `json:"prefix"`
			} `json:"wal"`
		} `json:"services"`
	}
	if err := json.Unmarshal([]byte(m["stackstead/"+ws+"/contents.json"]), &contents); err != nil {
		t.Fatal(err)
	}
	if contents.Workspace != "W" || len(contents.Services) != 1 || contents.Services[0].App != "Shop" || contents.Services[0].Name != "shop-web" ||
		contents.Services[0].ResticHost != x.app.String() || len(contents.Services[0].WAL) != 1 ||
		contents.Services[0].WAL[0].Prefix != proto.WALPrefix(x.app.String(), gen.String()) {
		t.Fatalf("contents = %+v", contents)
	}
	wal := m["stackstead/wal/"+x.app.String()+"/README.txt"]
	for _, want := range []string{`"shop-web"`, `"Shop"`, "Workspace: W", gen.String() + "/", "WALG_S3_PREFIX=s3://shop-backups/" + proto.WALPrefix(x.app.String(), gen.String()),
		"info:stackstead wal-g v1 " + x.app.String(), "backup-fetch", "recovery.signal"} {
		if !strings.Contains(wal, want) {
			t.Errorf("WAL README lacks %q:\n%s", want, wal)
		}
	}
	if strings.Contains(wal, "K003-very-secret") {
		t.Fatal("the storage's secret key is in the map")
	}
}

func TestCoverageSaysWhereInTheBucket(t *testing.T) {
	x := newSched(t)
	c := x.coverage(t, x.app)
	if len(c.Places) != 1 {
		t.Fatalf("places = %+v", c.Places)
	}
	p := c.Places[0]
	if p.Folder != "shop-backups/stackstead/"+x.ws.String()+"/" || p.Host != x.app.String() || p.WAL != "" || p.Storage != "B2 main" {
		t.Fatalf("place = %+v", p)
	}
}

func TestPlatformMap(t *testing.T) {
	st := backups.Storage{Name: "R2", Endpoint: "x.r2.cloudflarestorage.com", Bucket: "plat", Prefix: "ops", AccessKeyID: "AK"}
	files := backups.PlatformMap(st, "s3:https://x.r2.cloudflarestorage.com/plat/ops/stackstead/platform")
	m := mapOf(files)
	for _, f := range files {
		if !proto.ValidMapKey(f.Key, "platform") {
			t.Fatalf("%s would be refused", f.Key)
		}
	}
	if p := m["stackstead/platform/README.txt"]; !strings.Contains(p, "plat/ops/stackstead/platform/") || !strings.Contains(p, "part:database stackstead.dump") {
		t.Fatalf("platform README = %q", p)
	}
}

// #1142: the Redis steps match how Stackstead runs Redis (appendonly yes,
// which ignores a lone dump.rdb), as its own restore does.
func TestBucketReadmeRedisStepsLoadWithAppendOnly(t *testing.T) {
	r := backups.WorkspaceReadme([]backups.MapPart{{ServiceID: uuid.New(), App: "Shop", Environment: "production",
		Name: "redis", Kind: "database", Engine: "redis", Parts: []string{backups.PartDatabase}}})
	for _, want := range []string{"appendonlydir", "appendonly.aof.1.base.rdb", "appendonly.aof.manifest", "type b", "type i"} {
		if !strings.Contains(r, want) {
			t.Errorf("Redis steps lack %q:\n%s", want, r)
		}
	}
}

// #1142: going back to a second picks the base backup taken before it; the
// newest base works only for the newest second.
func TestBucketReadmeWALPicksTheBaseBeforeTheMoment(t *testing.T) {
	r := backups.WALReadme(backups.MapPart{ServiceID: uuid.New(), App: "Shop", Name: "postgres", Kind: "database",
		WAL: []backups.MapGen{{ID: uuid.New(), Prefix: "stackstead/wal/a/b", Timeline: "1"}}})
	if !strings.Contains(r, "taken before") || !strings.Contains(r, `backup-fetch "$PGDATA" <`) {
		t.Fatalf("WAL README does not say to pick the base before the moment:\n%s", r)
	}
}

// #1142: an app deleted by mistake is when a hand restore matters most: its
// parts stay named in the map while their restore points are kept.
func TestBucketMapKeepsRemovedAppsNamed(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	x.tick(t, at(2, 0))
	sts, err := backups.Storages(ctx, x.pool, x.ws)
	if err != nil || len(sts) == 0 {
		t.Fatalf("storages %v %v", sts, err)
	}
	var st backups.Storage
	for _, s := range sts {
		if s.ID == x.st {
			st = s
		}
	}
	if _, err := backups.MapFiles(ctx, x.pool, x.ws, st, at(2, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `delete from services where id = $1`, x.app); err != nil {
		t.Fatal(err)
	}
	files, err := backups.MapFiles(ctx, x.pool, x.ws, st, at(3, 0))
	if err != nil {
		t.Fatal(err)
	}
	readme := mapOf(files)["stackstead/"+x.ws.String()+"/README.txt"]
	if !strings.Contains(readme, "shop-web") || !strings.Contains(readme, "removed") || !strings.Contains(readme, "--host "+x.app.String()) {
		t.Fatalf("a removed app is not named in the map:\n%s", readme)
	}
}

// #1150 review: PostgreSQL 18 images keep their data in a versioned folder;
// a README pointing at /var/lib/postgresql/data would start an empty database
// that looks restored. Every command uses $PGDATA, set for the version.
func TestBucketReadmeWALUsesTheVersionsDataFolder(t *testing.T) {
	for v, dir := range map[string]string{"18": "/var/lib/postgresql/18/docker", "17": "/var/lib/postgresql/data"} {
		r := backups.WALReadme(backups.MapPart{ServiceID: uuid.New(), App: "Shop", Name: "postgres", Kind: "database", Version: v,
			WAL: []backups.MapGen{{ID: uuid.New(), Prefix: "stackstead/wal/a/b", Timeline: "1"}}})
		if !strings.Contains(r, "PGDATA="+dir) || !strings.Contains(r, `backup-fetch "$PGDATA"`) || !strings.Contains(r, `"$PGDATA/recovery.signal"`) {
			t.Errorf("PostgreSQL %s: the data folder is not %s throughout:\n%s", v, dir, r)
		}
	}
}

// #1150 review: a removed database's change history ends when it goes and is
// deleted a week later, so the map takes it from what still exists, never
// from what it saved while the database lived.
func TestBucketMapRemovedDatabaseKeepsOnlyLivingHistory(t *testing.T) {
	x := newSched(t)
	ctx := context.Background()
	gen := uuid.Must(uuid.NewV7())
	if _, err := x.pool.Exec(ctx, `insert into pitr_generations (id, workspace_id, service_id, storage_id, timeline, prefix, start_reason, started_at)
		values ($1, $2, $3, $4, 't1', $5, 'on', $6)`, gen, x.ws, x.app, x.st, proto.WALPrefix(x.app.String(), gen.String()), at(1, 0)); err != nil {
		t.Fatal(err)
	}
	x.tick(t, at(2, 0))
	sts, _ := backups.Storages(ctx, x.pool, x.ws)
	var st backups.Storage
	for _, s := range sts {
		if s.ID == x.st {
			st = s
		}
	}
	if _, err := backups.MapFiles(ctx, x.pool, x.ws, st, at(2, 0)); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `delete from services where id = $1`, x.app); err != nil {
		t.Fatal(err)
	}
	if _, err := x.pool.Exec(ctx, `update pitr_generations set removed_at = $2 where id = $1`, gen, at(3, 0)); err != nil {
		t.Fatal(err)
	}
	files, err := backups.MapFiles(ctx, x.pool, x.ws, st, at(3, 0))
	if err != nil {
		t.Fatal(err)
	}
	m := mapOf(files)
	if _, ok := m["stackstead/wal/"+x.app.String()+"/README.txt"]; ok {
		t.Fatal("a WAL README was written for history that is gone")
	}
	if strings.Contains(m["stackstead/"+x.ws.String()+"/README.txt"], "Every change since") {
		t.Fatalf("the workspace README still points at deleted history:\n%s", m["stackstead/"+x.ws.String()+"/README.txt"])
	}
}

// #1288: a Valkey's steps name Valkey and the version to start, never Redis;
// the storage's own README names Valkey beside Redis.
func TestBucketReadmeValkeyStepsSayValkey(t *testing.T) {
	r := backups.WorkspaceReadme([]backups.MapPart{{ServiceID: uuid.New(), App: "Shop", Environment: "production",
		Name: "cache", Kind: "database", Engine: "valkey", Version: "9", Parts: []string{backups.PartDatabase}}})
	at := strings.Index(r, "restic dump")
	if at < 0 {
		t.Fatalf("no steps:\n%s", r)
	}
	steps := r[at:]
	if strings.Contains(steps, "Redis") || !strings.Contains(steps, "With Valkey stopped") || !strings.Contains(steps, "(Valkey 9)") {
		t.Fatalf("Valkey steps:\n%s", steps)
	}
	if !strings.Contains(steps, "appendonlydir") {
		t.Fatalf("Valkey steps lack the append-only base:\n%s", steps)
	}
	kit := backups.KitText(nil, uuid.New())
	if !strings.Contains(kit, "(Redis or Valkey;") {
		t.Fatalf("kit README = %s", kit)
	}
}
