package backups_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #2291: two hours after a daily backup at 22:00 or later is the next day,
// which the day's own slot could never reach. It is that time on each day.
func TestTestTimeAfterALateDailyPolicyIsReachedEachDay(t *testing.T) {
	day := time.Date(2026, 11, 25, 12, 0, 0, 0, time.UTC)
	for at, want := range map[string]string{"21:59": "23:59", "22:00": "00:00", "23:00": "01:00", "23:59": "01:59"} {
		got := backups.TestSlot([]backups.Policy{{Every: "day", At: at}, {Every: "day", At: "01:30"}}, time.UTC, day)
		if got.Format("2006-01-02 15:04") != "2026-11-25 "+want {
			t.Errorf("a policy at %s is tested at %v, want %s the same day", at, got, want)
		}
	}
}

// #2290: a Redis database's settings restored alone load no data, so there
// is nothing to check but that it runs.
func TestRedisSettingsAloneRestore(t *testing.T) {
	r := newRestoreWorld(t)
	if _, err := r.pool.Exec(context.Background(), `update services set image = 'redis', tag = '8',
		settings = '{"database":{"engine":"redis","version":"8"}}' where id = $1`, r.db); err != nil {
		t.Fatal(err)
	}
	out := r.start(t, map[string]any{"serviceId": r.db, "parts": []string{"settings"}})
	got := r.restore(t, out["id"].(uuid.UUID))
	if len(got.Checks) != 1 || !got.Checks[0].OK {
		t.Fatalf("checks = %+v", got.Checks)
	}
	for _, j := range r.f.sent {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil && j.Backup.Into.Database != nil {
			t.Fatalf("its data was asked for with no restore point: %+v", j.Backup.Into)
		}
	}
}

// #2289: a control server that stops while the helper removes an old
// generation tries again after its start; one that is gone stays gone.
func TestInterruptedGenerationRemovalIsTriedAgain(t *testing.T) {
	x := newSched(t)
	x.answerPITR()
	ctx := context.Background()
	db := x.archivingDatabase(t, "orders-db", "0a1")
	x.cover(t, db)
	x.tick(t, at(14, 0))
	x.newTimeline(t, db)
	x.tick(t, at(14, 5))
	old := x.gens(t, db)[1].ID
	x.settle(t, day(24, 14, 6))
	gone := func() bool {
		var b bool
		if err := x.pool.QueryRow(ctx, `select removed_at is not null from pitr_generations where id = $1`, old).Scan(&b); err != nil {
			t.Fatal(err)
		}
		return b
	}
	if !gone() {
		t.Fatal("not removed after its 7 days")
	}
	if err := x.s.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if !gone() {
		t.Fatal("one that was removed is asked for again after a restart")
	}
	if _, err := x.pool.Exec(ctx, `update pitr_generations set removal_done = false where id = $1`, old); err != nil {
		t.Fatal(err)
	}
	if err := x.s.Recover(ctx); err != nil {
		t.Fatal(err)
	}
	if gone() {
		t.Fatal("a removal cut off by a restart is never tried again")
	}
}

// #2288: each engine's backup is a file of its own, loaded its own way.
func TestBucketReadmeNamesEachEnginesFile(t *testing.T) {
	for engine, want := range map[string][]string{
		"mariadb":    {"database.sql", "mariadb -u root -p < database.sql", "MariaDB database"},
		"mysql":      {"database.sql", "mysql -u root -p < database.sql", "MySQL database"},
		"clickhouse": {"clickhouse.tar", "RESTORE ALL EXCEPT DATABASES", "ClickHouse database"},
		"postgres":   {"database.dump", "pg_restore", "databases.tar"},
	} {
		r := backups.WorkspaceReadme([]backups.MapPart{{ServiceID: uuid.New(), App: "Shop", Environment: "production",
			Name: "db", Kind: "database", Engine: engine, Parts: []string{backups.PartDatabase}}})
		for _, w := range want {
			if !strings.Contains(r, w) {
				t.Errorf("%s: no %q in\n%s", engine, w, r)
			}
		}
		if engine != "postgres" && strings.Contains(r, "pg_restore") {
			t.Errorf("%s is told to use PostgreSQL's pg_restore:\n%s", engine, r)
		}
	}
}
