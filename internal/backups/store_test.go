// Tests for the backups store: queueing a run once, policies with their
// storages, a storage's secret never leaving as JSON, and test copies kept
// out of an environment's services.
package backups_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// world is a workspace with one server, one environment and one app.
type world struct {
	pool            *pgxpool.Pool
	reg             *actions.Registry
	ws, server, env uuid.UUID
	app             uuid.UUID
}

var owner = actions.Actor{Kind: actions.ActorPerson, Label: "o@example.com", Role: tenancy.RoleOwner}

func (w *world) exec(t *testing.T, a actions.Actor, name string, in any) (map[string]any, error) {
	t.Helper()
	raw, _ := json.Marshal(in)
	out, err := w.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: w.ws, Input: raw})
	m, _ := out.(map[string]any)
	// A service these tests make runs: the schedule leaves a part never deployed
	// (#1683). A test that needs one undeployed says so.
	if err == nil && name == "service.create" {
		if id, ok := m["id"].(uuid.UUID); ok {
			if _, e := w.pool.Exec(context.Background(), `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, id); e != nil {
				t.Fatal(e)
			}
		}
	}
	return m, err
}

func newWorld(t *testing.T) *world {
	t.Helper()
	ctx := context.Background()
	pool := dbtest.New(t)
	ws, _ := tenancy.NewStore(pool).CreateWorkspace(ctx, pool, "W")
	w := &world{pool: pool, reg: actions.NewRegistry(pool), ws: ws.ID, server: uuid.Must(uuid.NewV7())}
	if _, err := pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'main-01')`, w.server, w.ws); err != nil {
		t.Fatal(err)
	}
	projects.RegisterActions(w.reg)
	services.RegisterActions(w.reg)
	p, err := w.exec(t, owner, "project.create", map[string]any{"name": "Shop"})
	if err != nil {
		t.Fatal(err)
	}
	e, err := w.exec(t, owner, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": w.server})
	if err != nil {
		t.Fatal(err)
	}
	w.env = e["id"].(uuid.UUID)
	w.app = w.service(t, "shop-web")
	return w
}

// service makes an app in the world's environment.
func (w *world) service(t *testing.T, name string) uuid.UUID {
	t.Helper()
	s, err := w.exec(t, owner, "service.create", map[string]any{"environmentId": w.env, "kind": "app", "name": name,
		"image": "ghcr.io/org/shop", "tag": "v1", "settings": map[string]any{"port": 3000}})
	if err != nil {
		t.Fatal(err)
	}
	return s["id"].(uuid.UUID)
}

func (w *world) storage(t *testing.T, name string) backups.Storage {
	t.Helper()
	s := backups.Storage{WorkspaceID: w.ws, Name: name, Endpoint: "https://s3.example.com", Bucket: "b", Region: "eu",
		AccessKeyID: "AKIA", SecretSealed: []byte("sealed")}
	if err := backups.SaveStorage(context.Background(), w.pool, &s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestQueueRunOncePerServiceStoragePart(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	st := w.storage(t, "b2")
	r := backups.Run{WorkspaceID: w.ws, ServiceID: w.app, StorageID: st.ID, ServerID: w.server, Part: "settings", Trigger: "schedule"}
	created, err := backups.QueueRun(ctx, w.pool, &r)
	if err != nil || !created {
		t.Fatalf("first queue: created=%v err=%v", created, err)
	}
	again := r
	again.ID = uuid.Nil
	created, err = backups.QueueRun(ctx, w.pool, &again)
	if err != nil || created {
		t.Fatalf("second queue while queued: created=%v err=%v, want false", created, err)
	}
	if err := backups.FinishRun(ctx, w.pool, r.ID, "succeeded", "", "abc123", 10); err != nil {
		t.Fatal(err)
	}
	third := r
	third.ID = uuid.Nil
	if created, err = backups.QueueRun(ctx, w.pool, &third); err != nil || !created {
		t.Fatalf("queue after finish: created=%v err=%v, want true", created, err)
	}
	runs, err := backups.Runs(ctx, w.pool, w.ws, backups.RunFilter{ServiceID: &w.app})
	if err != nil || len(runs) != 2 {
		t.Fatalf("runs = %d, %v; want 2", len(runs), err)
	}
}

func TestPolicyStoragesRoundTrip(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	a, b := w.storage(t, "b2"), w.storage(t, "r2")
	p := backups.Policy{WorkspaceID: w.ws, Name: "Daily", Every: "day", At: "03:00", KeepDaily: 7, KeepWeekly: 4, KeepMonthly: 6,
		StorageIDs: []uuid.UUID{a.ID, b.ID}, IsDefault: true}
	if err := backups.SavePolicy(ctx, w.pool, &p); err != nil {
		t.Fatal(err)
	}
	list, err := backups.Policies(ctx, w.pool, w.ws)
	if err != nil || len(list) != 1 {
		t.Fatalf("policies = %v, %v", list, err)
	}
	got := list[0]
	if got.Name != "Daily" || got.At != "03:00" || got.KeepDaily != 7 || !got.IsDefault || len(got.StorageIDs) != 2 {
		t.Fatalf("policy = %+v", got)
	}
	if err := backups.Attach(ctx, w.pool, backups.Attachment{ServiceID: w.app, PolicyID: p.ID, Parts: []string{"volumes", "settings"}}); err != nil {
		t.Fatal(err)
	}
	at, err := backups.AttachmentOf(ctx, w.pool, w.app)
	if err != nil || at == nil || at.PolicyID != p.ID || len(at.Parts) != 2 {
		t.Fatalf("attachment = %+v, %v", at, err)
	}
	if err := backups.Detach(ctx, w.pool, w.app); err != nil {
		t.Fatal(err)
	}
	if at, _ := backups.AttachmentOf(ctx, w.pool, w.app); at != nil {
		t.Fatalf("still attached: %+v", at)
	}
}

func TestStorageNeverListsSecret(t *testing.T) {
	w := newWorld(t)
	st := w.storage(t, "b2")
	list, err := backups.Storages(context.Background(), w.pool, w.ws)
	if err != nil || len(list) != 1 || string(list[0].SecretSealed) != "sealed" {
		t.Fatalf("storages = %+v, %v", list, err)
	}
	b, _ := json.Marshal(st)
	if strings.Contains(string(b), "c2VhbGVk") || strings.Contains(strings.ToLower(string(b)), "secret") {
		t.Fatalf("storage JSON carries the secret: %s", b)
	}
}

func TestRestoreOfHiddenFromInEnvironment(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	cp := w.service(t, "shop-web-restore-abcdef")
	if _, err := w.pool.Exec(ctx, `update services set restore_of = $1 where id = $2`, w.app, cp); err != nil {
		t.Fatal(err)
	}
	list, err := services.InEnvironment(ctx, w.pool, w.ws, w.env)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].ID != w.app {
		t.Fatalf("InEnvironment = %d services, want only the live one", len(list))
	}
}
