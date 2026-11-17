// Tests for policies: new services follow the default, parts fit the kind of
// service, a deleted policy hands its services to the default, and a policy
// only uses storages that passed a test.
package backups_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
)

// readyStorage is a tested storage with the default policy made.
func (w *world) readyStorage(t *testing.T, f *fleet) uuid.UUID {
	t.Helper()
	id := w.addStorage(t)
	out, err := w.exec(t, admin, "backup.storage.test", map[string]any{"id": id})
	if err != nil || out["ok"] != true {
		t.Fatalf("storage test = %v, %v", out, err)
	}
	return id
}

func TestNewServiceGetsDefaultPolicy(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	w.readyStorage(t, f)
	svc := w.service(t, "shop-worker")
	at, err := backups.AttachmentOf(context.Background(), w.pool, svc)
	def, _ := backups.DefaultPolicy(context.Background(), w.pool, w.ws)
	if err != nil || at == nil || at.PolicyID != def.ID || strings.Join(at.Parts, ",") != "volumes,settings" {
		t.Fatalf("new service attachment = %+v, %v", at, err)
	}
}

func TestNoDefaultUntilAStorage(t *testing.T) {
	w := newWorld(t)
	w.withBackups(t, newFleet())
	svc := w.service(t, "shop-worker")
	if at, _ := backups.AttachmentOf(context.Background(), w.pool, svc); at != nil {
		t.Fatalf("attached before any storage: %+v", at)
	}
}

func TestTestCopyNotAttached(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	w.readyStorage(t, f)
	ctx := context.Background()
	cp := uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
		values ($1, $2, $3, 'app', 'shop-web-restore-abcdef', 'x', 'y', '{}', $4)`, cp, w.ws, w.env, w.app); err != nil {
		t.Fatal(err)
	}
	if at, _ := backups.AttachmentOf(ctx, w.pool, cp); at != nil {
		t.Fatal("a test copy follows a policy")
	}
}

func TestPartsLimitedToWhatServiceHas(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	w.readyStorage(t, f)
	def, _ := backups.DefaultPolicy(context.Background(), w.pool, w.ws)
	_, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": def.ID, "parts": []string{"database", "settings"}})
	if err == nil || !strings.Contains(err.Error(), "database") {
		t.Fatalf("an app took the database part: %v", err)
	}
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": def.ID, "parts": []string{}}); err == nil {
		t.Fatal("attached with no parts")
	}
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": def.ID, "parts": []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	at, _ := backups.AttachmentOf(context.Background(), w.pool, w.app)
	if strings.Join(at.Parts, ",") != "settings" {
		t.Fatalf("parts = %v", at.Parts)
	}
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": nil}); err != nil {
		t.Fatal(err)
	}
	if at, _ := backups.AttachmentOf(context.Background(), w.pool, w.app); at != nil {
		t.Fatal("still attached after choosing no policy")
	}
}

func TestDeletingPolicyMovesServicesToDefault(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	out, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Hourly", "every": "hour", "keepHourly": 24, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	hourly := out["id"].(uuid.UUID)
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": hourly, "parts": []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	def, _ := backups.DefaultPolicy(context.Background(), w.pool, w.ws)
	if _, err := w.exec(t, admin, "backup.policy.delete", map[string]any{"id": def.ID}); err == nil {
		t.Fatal("deleted the default policy")
	}
	if _, err := w.exec(t, admin, "backup.policy.delete", map[string]any{"id": hourly}); err != nil {
		t.Fatal(err)
	}
	at, _ := backups.AttachmentOf(context.Background(), w.pool, w.app)
	if at == nil || at.PolicyID != def.ID {
		t.Fatalf("after delete = %+v", at)
	}
}

func TestPolicyNeedsTestedStorage(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	w.readyStorage(t, f)
	untested := w.addStorage(t)
	_, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Two places", "every": "day", "at": "02:00", "keepDaily": 7,
		"storageIds": []uuid.UUID{untested}})
	if err == nil || !strings.Contains(err.Error(), "test") {
		t.Fatalf("policy with an untested storage = %v", err)
	}
}

func TestPolicyChecksItsSchedule(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	for _, in := range []map[string]any{
		{"name": "A", "every": "week", "keepDaily": 7, "storageIds": []uuid.UUID{st}},
		{"name": "B", "every": "day", "at": "25:00", "keepDaily": 7, "storageIds": []uuid.UUID{st}},
		{"name": "C", "every": "day", "at": "02:00", "storageIds": []uuid.UUID{st}},
		{"name": "D", "every": "day", "at": "02:00", "keepDaily": 7, "storageIds": []uuid.UUID{}},
		{"name": "Daily", "every": "day", "at": "02:00", "keepDaily": 7, "storageIds": []uuid.UUID{st}},
	} {
		if _, err := w.exec(t, admin, "backup.policy.save", in); err == nil {
			t.Fatalf("saved a bad policy %v", in)
		}
	}
}
