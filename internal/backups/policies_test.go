// Tests for policies: new services follow the default, parts fit the kind of
// service, a deleted policy hands its services to the default, and a policy
// only uses storages that passed a test.
package backups_test

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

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
		// #987: the new schedules, and the keeps that fit them.
		{"name": "E", "every": "hour", "hours": 5, "keepHourly": 7, "storageIds": []uuid.UUID{st}},
		{"name": "F", "every": "day", "at": "02:00", "at2": "02:00", "keepDaily": 7, "storageIds": []uuid.UUID{st}},
		{"name": "G", "every": "day", "at": "02:00", "at2": "2pm", "keepDaily": 7, "storageIds": []uuid.UUID{st}},
		{"name": "H", "every": "day", "at": "02:00", "days": []int{1, 7}, "keepDaily": 7, "storageIds": []uuid.UUID{st}},
		{"name": "I", "every": "week", "at": "02:00", "days": []int{0, 3}, "keepWeekly": 4, "storageIds": []uuid.UUID{st}},
		{"name": "J", "every": "week", "at": "02:00", "keepWeekly": 4, "storageIds": []uuid.UUID{st}},
		{"name": "K", "every": "week", "at": "02:00", "days": []int{0}, "keepDaily": 7, "keepWeekly": 4, "storageIds": []uuid.UUID{st}},
		{"name": "L", "every": "month", "at": "02:00", "monthDay": 30, "keepMonthly": 6, "storageIds": []uuid.UUID{st}},
		{"name": "M", "every": "month", "at": "02:00", "monthDay": 0, "keepMonthly": 6, "storageIds": []uuid.UUID{st}},
		{"name": "N", "every": "month", "at": "02:00", "monthDay": 1, "keepWeekly": 4, "keepMonthly": 6, "storageIds": []uuid.UUID{st}},
		{"name": "O", "every": "fortnight", "at": "02:00", "keepDaily": 7, "storageIds": []uuid.UUID{st}},
	} {
		if _, err := w.exec(t, admin, "backup.policy.save", in); err == nil {
			t.Fatalf("saved a bad policy %v", in)
		}
	}
}

// Each new schedule saves and reads back as it was chosen; what does not
// belong to it is cleared (#987).
func TestPolicySavesEachSchedule(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	for _, c := range []struct {
		in   map[string]any
		want string
	}{
		{map[string]any{"every": "hour", "hours": 6, "at": "02:00", "days": []int{1}, "keepHourly": 8, "keepDaily": 7}, "hour 6 [] 0  "},
		{map[string]any{"every": "hour", "keepHourly": 24}, "hour 1 [] 0  "},
		{map[string]any{"every": "day", "at": "15:00", "at2": "03:00", "keepHourly": 14, "keepDaily": 7}, "day 1 [] 0 03:00 15:00"},
		{map[string]any{"every": "day", "at": "02:00", "days": []int{5, 1, 3, 1}, "keepDaily": 7}, "day 1 [1 3 5] 0 02:00 "},
		{map[string]any{"every": "day", "at": "02:00", "days": []int{0, 1, 2, 3, 4, 5, 6}, "keepDaily": 7}, "day 1 [] 0 02:00 "},
		{map[string]any{"every": "week", "at": "04:00", "days": []int{0}, "monthDay": 3, "keepWeekly": 8, "keepMonthly": 6}, "week 1 [0] 0 04:00 "},
		{map[string]any{"every": "month", "at": "01:00", "monthDay": -1, "keepMonthly": 12}, "month 1 [] -1 01:00 "},
	} {
		in := c.in
		in["name"] = "Plan " + c.want
		in["storageIds"] = []uuid.UUID{st}
		out, err := w.exec(t, admin, "backup.policy.save", in)
		if err != nil {
			t.Fatalf("%v: %v", in, err)
		}
		p, err := backups.GetPolicy(ctx, w.pool, w.ws, out["id"].(uuid.UUID))
		if err != nil {
			t.Fatal(err)
		}
		if got := fmt.Sprintf("%s %d %v %d %s %s", p.Every, p.Hours, p.Days, p.MonthDay, p.At, p.At2); got != c.want {
			t.Fatalf("%v saved as %q, want %q", in, got, c.want)
		}
	}
}

// A save that leaves out the new schedule fields (an older dashboard tab, a
// script) keeps what the plan has, while it runs on the same kind of
// schedule (#987 review).
func TestPolicySaveWithoutNewFieldsKeepsThem(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	out, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Twice", "every": "day", "at": "03:00", "at2": "15:00",
		"days": []int{1, 3}, "keepDaily": 7, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	id := out["id"].(uuid.UUID)
	if _, err := w.exec(t, admin, "backup.policy.save", map[string]any{"id": id, "name": "Twice", "every": "day", "at": "04:00",
		"keepDaily": 14, "storageIds": []uuid.UUID{st}}); err != nil {
		t.Fatal(err)
	}
	p, _ := backups.GetPolicy(ctx, w.pool, w.ws, id)
	if got := fmt.Sprintf("%s %s %s %v %d", p.Every, p.At, p.At2, p.Days, p.KeepDaily); got != "day 04:00 15:00 [1 3] 14" {
		t.Fatalf("after a save without the new fields: %q", got)
	}
	// null is sent: a plan copied from the list, whose every-day plans read
	// "days": null in older versions, runs on every day.
	if _, err := w.exec(t, admin, "backup.policy.save", map[string]any{"id": id, "name": "Twice", "every": "day", "at": "04:00",
		"at2": nil, "days": nil, "keepDaily": 14, "storageIds": []uuid.UUID{st}}); err != nil {
		t.Fatal(err)
	}
	p, _ = backups.GetPolicy(ctx, w.pool, w.ws, id)
	if got := fmt.Sprintf("%s %q %v", p.At, p.At2, p.Days); got != `04:00 "" []` {
		t.Fatalf("after a save with nulls: %s", got)
	}
	// "hours" left out of a save of a plan that runs every 6 hours.
	out, err = w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Six", "every": "hour", "hours": 6, "keepHourly": 8, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	id = out["id"].(uuid.UUID)
	if _, err := w.exec(t, admin, "backup.policy.save", map[string]any{"id": id, "name": "Six", "every": "hour", "keepHourly": 12, "storageIds": []uuid.UUID{st}}); err != nil {
		t.Fatal(err)
	}
	if p, _ := backups.GetPolicy(ctx, w.pool, w.ws, id); p.Hours != 6 || p.KeepHourly != 12 {
		t.Fatalf("every 6 hours after a save without hours: %+v", p)
	}
	if _, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Bad", "every": "hour", "hours": -2, "keepHourly": 8, "storageIds": []uuid.UUID{st}}); err == nil {
		t.Fatal("saved every -2 hours")
	}
}

// A save that lowers a keep says how many restore points go and is refused
// until it is confirmed (#1271).
func TestPolicyLoweringKeepsNeedsConfirming(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	out, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Long", "every": "day", "at": "03:00",
		"keepDaily": 7, "keepMonthly": 24, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	id := out["id"].(uuid.UUID)
	lower := map[string]any{"id": id, "name": "Long", "every": "week", "at": "03:00", "days": []int{0},
		"keepWeekly": 4, "keepMonthly": 6, "storageIds": []uuid.UUID{st}}
	_, err = w.exec(t, admin, "backup.policy.save", lower)
	if err == nil || !strings.Contains(err.Error(), "restore points") || !strings.Contains(err.Error(), "Confirm") {
		t.Fatalf("lowering without confirming = %v", err)
	}
	if p, _ := backups.GetPolicy(ctx, w.pool, w.ws, id); p.Every != "day" || p.KeepMonthly != 24 || p.KeepDaily != 7 {
		t.Fatalf("refused save changed the plan: %+v", p)
	}
	// Raising, or changing nothing kept, needs no confirming.
	if _, err := w.exec(t, admin, "backup.policy.save", map[string]any{"id": id, "name": "Long", "every": "day", "at": "04:00",
		"keepDaily": 14, "keepMonthly": 24, "storageIds": []uuid.UUID{st}}); err != nil {
		t.Fatalf("raising = %v", err)
	}
	lower["confirmLower"] = true
	if _, err := w.exec(t, admin, "backup.policy.save", lower); err != nil {
		t.Fatalf("confirmed lowering = %v", err)
	}
	if p, _ := backups.GetPolicy(ctx, w.pool, w.ws, id); p.Every != "week" || p.KeepMonthly != 6 {
		t.Fatalf("confirmed lowering not saved: %+v", p)
	}
}

// seedDaily records n succeeded settings points of the app in st, one a day.
func (w *world) seedDaily(t *testing.T, st uuid.UUID, n int) {
	t.Helper()
	now := time.Now().UTC().Truncate(time.Hour)
	for i := range n {
		at := now.Add(-time.Duration(i) * 24 * time.Hour)
		if _, err := w.pool.Exec(context.Background(), `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status,
			snapshot_id, trigger, queued_at, started_at, finished_at) values ($1, $2, $3, $4, $5, 'settings', 'succeeded', $6, 'schedule', $7, $7, $7)`,
			uuid.Must(uuid.NewV7()), w.ws, w.app, st, w.server, fmt.Sprintf("%064x", i+1), at); err != nil {
			t.Fatal(err)
		}
	}
}

// #1271: moving an app to a policy that keeps fewer points removes some of
// its points at the next backup, so it asks first, saying how many.
func TestAttachToFewerKeepsNeedsConfirming(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	long, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Long", "every": "day", "at": "03:00", "keepDaily": 30, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	short, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Short", "every": "day", "at": "03:00", "keepDaily": 3, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": long["id"], "parts": []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	w.seedDaily(t, st, 10)
	move := map[string]any{"serviceId": w.app, "policyId": short["id"], "parts": []string{"settings"}}
	_, err = w.exec(t, admin, "backup.attach", move)
	if err == nil || !strings.Contains(err.Error(), "about 7 points") || !strings.Contains(err.Error(), "Confirm") {
		t.Fatalf("moving to fewer keeps without confirming = %v", err)
	}
	if at, _ := backups.AttachmentOf(ctx, w.pool, w.app); at == nil || at.PolicyID != long["id"].(uuid.UUID) {
		t.Fatalf("refused move changed the policy: %+v", at)
	}
	move["confirmLower"] = true
	if _, err := w.exec(t, admin, "backup.attach", move); err != nil {
		t.Fatalf("confirmed move = %v", err)
	}
	if at, _ := backups.AttachmentOf(ctx, w.pool, w.app); at == nil || at.PolicyID != short["id"].(uuid.UUID) {
		t.Fatalf("confirmed move not saved: %+v", at)
	}
	// Back to more keeps needs no confirming.
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": long["id"], "parts": []string{"settings"}}); err != nil {
		t.Fatalf("moving to more keeps = %v", err)
	}
	// Stopped, nothing forgets its points; following Short again asks.
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": nil}); err != nil {
		t.Fatal(err)
	}
	_, err = w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": short["id"], "parts": []string{"settings"}})
	if err == nil || !strings.Contains(err.Error(), "about 7 points") {
		t.Fatalf("a stopped app following fewer keeps without confirming = %v", err)
	}
}

// #1271: a storage newly added to a policy starts forgetting there, so an
// app's older points in it count, and the save asks first.
func TestPolicyAddingAStorageCountsItsPoints(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	other := w.readyStorage(t, f)
	out, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Short", "every": "day", "at": "03:00", "keepDaily": 3, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": out["id"], "parts": []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	w.seedDaily(t, other, 10)
	both := map[string]any{"id": out["id"], "name": "Short", "every": "day", "at": "03:00", "keepDaily": 3, "storageIds": []uuid.UUID{st, other}}
	_, err = w.exec(t, admin, "backup.policy.save", both)
	if err == nil || !strings.Contains(err.Error(), "about 7 points") {
		t.Fatalf("adding a storage with older points without confirming = %v", err)
	}
	both["confirmLower"] = true
	if _, err := w.exec(t, admin, "backup.policy.save", both); err != nil {
		t.Fatalf("confirmed = %v", err)
	}
}

// #1271: removing a policy moves its apps to the default policy; when that
// keeps fewer points, it asks first.
func TestDeletingPolicyToFewerKeepsNeedsConfirming(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	def, err := backups.DefaultPolicy(ctx, w.pool, w.ws)
	if err != nil || def == nil {
		t.Fatalf("default = %v, %v", def, err)
	}
	out, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Long", "every": "day", "at": "03:00",
		"keepDaily": 400, "keepWeekly": 100, "keepMonthly": 100, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	long := out["id"].(uuid.UUID)
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": long, "parts": []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	w.seedDaily(t, st, 400)
	_, err = w.exec(t, admin, "backup.policy.delete", map[string]any{"id": long})
	if err == nil || !strings.Contains(err.Error(), "restore points") || !strings.Contains(err.Error(), "Confirm") {
		t.Fatalf("deleting without confirming = %v", err)
	}
	if _, err := backups.GetPolicy(ctx, w.pool, w.ws, long); err != nil {
		t.Fatalf("refused delete removed the policy: %v", err)
	}
	if _, err := w.exec(t, admin, "backup.policy.delete", map[string]any{"id": long, "confirmLower": true}); err != nil {
		t.Fatalf("confirmed delete = %v", err)
	}
}

// #1290 (from #1271): a yes counts for the points it was shown. When more
// would go by the time it arrives (backups ran meanwhile), it asks again;
// the Activity entry says how many go.
func TestConfirmAsksAgainWhenMorePointsWouldGo(t *testing.T) {
	w := newWorld(t)
	f := newFleet()
	f.join(t, w, w.server)
	w.withBackups(t, f)
	st := w.readyStorage(t, f)
	ctx := context.Background()
	long, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Long", "every": "day", "at": "03:00", "keepDaily": 30, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	short, err := w.exec(t, admin, "backup.policy.save", map[string]any{"name": "Short", "every": "day", "at": "03:00", "keepDaily": 3, "storageIds": []uuid.UUID{st}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": long["id"], "parts": []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	w.seedDaily(t, st, 10)
	move := map[string]any{"serviceId": w.app, "policyId": short["id"], "parts": []string{"settings"}, "confirmLower": true, "confirmedRemoves": 5}
	_, err = w.exec(t, admin, "backup.attach", move)
	if err == nil || !strings.Contains(err.Error(), "Backups ran since you said yes") || !strings.Contains(err.Error(), "about 7 points") || !strings.Contains(err.Error(), "Confirm") {
		t.Fatalf("a yes for 5 points when 7 go = %v", err)
	}
	if at, _ := backups.AttachmentOf(ctx, w.pool, w.app); at == nil || at.PolicyID != long["id"].(uuid.UUID) {
		t.Fatalf("a yes for fewer points moved the app: %+v", at)
	}
	move["confirmedRemoves"] = 7
	if _, err := w.exec(t, admin, "backup.attach", move); err != nil {
		t.Fatalf("a yes for 7 points = %v", err)
	}
	var n int
	_ = w.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and summary like '% with the policy Short (about 7 restore points to be removed)'`, w.ws).Scan(&n)
	if n != 1 {
		t.Fatalf("Activity entries naming the 7 points = %d, want 1", n)
	}

	// Saving: a yes for fewer than now go asks again.
	lower := map[string]any{"id": short["id"], "name": "Short", "every": "day", "at": "03:00", "keepDaily": 1, "storageIds": []uuid.UUID{st},
		"confirmLower": true, "confirmedRemoves": 0}
	if _, err := w.exec(t, admin, "backup.policy.save", lower); err == nil || !strings.Contains(err.Error(), "about 2 points") {
		t.Fatalf("a save confirmed for 0 points when 2 go = %v", err)
	}
	lower["confirmedRemoves"] = 2
	if _, err := w.exec(t, admin, "backup.policy.save", lower); err != nil {
		t.Fatalf("a save confirmed for 2 points = %v", err)
	}

	// Removing: a yes for fewer than now go asks again, and Activity says the count.
	if _, err := w.exec(t, admin, "backup.attach", map[string]any{"serviceId": w.app, "policyId": long["id"], "parts": []string{"settings"}}); err != nil {
		t.Fatal(err)
	}
	// Points from 10 to 29 days ago: Long (30 daily) keeps them all, and the
	// default (7 daily, 4 weekly, 6 monthly) can keep only a few, whatever
	// today's date. With only the first 10 days, how many the default drops
	// depended on the weekday (#1494).
	for i := 10; i < 30; i++ {
		at := time.Now().UTC().Truncate(time.Hour).Add(-time.Duration(i) * 24 * time.Hour)
		if _, err := w.pool.Exec(ctx, `insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status,
			snapshot_id, trigger, queued_at, started_at, finished_at) values ($1, $2, $3, $4, $5, 'settings', 'succeeded', $6, 'schedule', $7, $7, $7)`,
			uuid.Must(uuid.NewV7()), w.ws, w.app, st, w.server, fmt.Sprintf("%064x", 1000+i), at); err != nil {
			t.Fatal(err)
		}
	}
	def, err := backups.DefaultPolicy(ctx, w.pool, w.ws)
	if err != nil || def == nil {
		t.Fatalf("default = %v, %v", def, err)
	}
	lp, err := backups.GetPolicy(ctx, w.pool, w.ws, long["id"].(uuid.UUID))
	if err != nil {
		t.Fatal(err)
	}
	gone, _, err := backups.PointsLost(ctx, w.pool, w.ws, lp.ID, nil, backups.RegimeOf(lp), backups.RegimeOf(*def))
	if err != nil {
		t.Fatal(err)
	}
	if gone == 0 {
		t.Fatal("the default policy removes none of the 30 points; the test needs it to")
	}
	del := map[string]any{"id": long["id"], "confirmLower": true, "confirmedRemoves": gone - 1}
	if _, err := w.exec(t, admin, "backup.policy.delete", del); err == nil || !strings.Contains(err.Error(), "Confirm") {
		t.Fatalf("a delete confirmed for fewer points = %v", err)
	}
	del["confirmedRemoves"] = gone
	if _, err := w.exec(t, admin, "backup.policy.delete", del); err != nil {
		t.Fatalf("a delete confirmed for %d points = %v", gone, err)
	}
	// How many points go depends on today's date, so the count may be one.
	said := fmt.Sprintf("%%(about %d restore points to be removed)%%", gone)
	if gone == 1 {
		said = "%(about 1 restore point to be removed)%"
	}
	_ = w.pool.QueryRow(ctx, `select count(*) from activity where workspace_id = $1 and summary like 'Removed the backup policy Long%' and summary like $2`,
		w.ws, said).Scan(&n)
	if n != 1 {
		t.Fatalf("Activity entries for the delete naming %d points = %d, want 1", gone, n)
	}
}
