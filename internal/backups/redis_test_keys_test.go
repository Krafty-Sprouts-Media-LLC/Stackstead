// #1100: a Redis restore test counts keys, says keys, and does not pass a
// copy with 0 keys of a database that had some.
package backups_test

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// redisTestWorld is a test world whose database is a Redis, whose restored
// copy has keys keys, and whose newest backup recorded saved keys (nil: an
// older backup that recorded none).
func redisTestWorld(t *testing.T, saved *int64, keys int64) *testWorld {
	t.Helper()
	tw := newTestWorld(t)
	ctx := context.Background()
	if _, err := tw.pool.Exec(ctx, `update services set image = 'redis', tag = '8',
		settings = '{"database":{"engine":"redis","version":"8"}}' where id = $1`, tw.db); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.pool.Exec(ctx, `update backup_runs set saved_tables = null, saved_keys = $2 where id = $1`, tw.runID, saved); err != nil {
		t.Fatal(err)
	}
	tw.f.answer = func(_ uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		switch j.Kind {
		case proto.JobBackupRestore:
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{
				Tables: []proto.Count{{Name: "keys", N: keys}}, Saved: &proto.BackupSaved{Keys: keys}}}, true
		case proto.JobVolumeRemove:
			return proto.JobResult{ID: j.ID, OK: true, Backup: &proto.BackupResult{}}, true
		}
		return proto.JobResult{}, false
	}
	return tw
}

func n64(n int64) *int64 { return &n }

func TestRedisTestFailsOnEmptyCopyOfABackupWithKeys(t *testing.T) {
	tw := redisTestWorld(t, n64(1200), 0)
	res := tw.runDB(t)
	if res.State != backups.TestFailed || res.Reason != "restored, but 0 keys; its backup had 1200" {
		t.Fatalf("result = %+v", res)
	}
}

// An older backup recorded no count: the database's own count around the
// time of the backup says it had keys, so an empty copy fails.
func TestRedisTestFailsOnEmptyCopyWhenTheDatabaseHadKeys(t *testing.T) {
	tw := redisTestWorld(t, nil, 0)
	ctx := context.Background()
	var finished time.Time
	if err := tw.pool.QueryRow(ctx, `select finished_at from backup_runs where id = $1`, tw.runID).Scan(&finished); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.pool.Exec(ctx, `insert into database_samples (service_id, server_id, at, name, value) values ($1, $2, $3, 'keys', 37)`,
		tw.db, tw.server, finished.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	res := tw.runDB(t)
	if res.State != backups.TestFailed || res.Reason != "restored, but 0 keys; the database had 37 around the time of its backup" {
		t.Fatalf("result = %+v", res)
	}
}

// Keys expire by themselves, and an older helper counted db0 alone: a copy
// with keys passes whatever its backup counted.
func TestRedisTestPassesACopyWithKeys(t *testing.T) {
	tw := redisTestWorld(t, n64(0), 7)
	if res := tw.runDB(t); res.State != backups.TestPassed || res.Found.Keys != 7 {
		t.Fatalf("result = %+v", res)
	}
}

func TestRedisTestSentenceSaysKeys(t *testing.T) {
	now := time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)
	l := backups.LastTest{Part: backups.PartDatabase, Engine: "redis", App: "SISEtest", Label: "Redis", State: backups.TestPassed,
		Found: proto.BackupSaved{Keys: 0}, EndedAt: now}
	if _, body := l.Sentence(nil, now); body != "SISEtest's Redis was restored into a throwaway copy, opened, and its 0 keys counted. " {
		t.Fatalf("body = %q", body)
	}
	l.Found.Keys = 1200
	if _, body := l.Sentence(nil, now); body != "SISEtest's Redis was restored into a throwaway copy, opened, and its 1200 keys counted. " {
		t.Fatalf("body = %q", body)
	}
}

// #1143: a cache that really was empty at backup time (its backup counted 0)
// passes, even when it held keys with a time to live an hour before.
func TestRedisTestPassesAnEmptyCacheBackedUpEmpty(t *testing.T) {
	tw := redisTestWorld(t, n64(0), 0)
	ctx := context.Background()
	var finished time.Time
	if err := tw.pool.QueryRow(ctx, `select finished_at from backup_runs where id = $1`, tw.runID).Scan(&finished); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.pool.Exec(ctx, `insert into database_samples (service_id, server_id, at, name, value) values ($1, $2, $3, 'keys', 37)`,
		tw.db, tw.server, finished.Add(-2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if res := tw.runDB(t); res.State != backups.TestPassed {
		t.Fatalf("an empty cache backed up empty failed its test: %+v", res)
	}
}

// A Redis copy loads its data when it starts, so the data goes into the
// copy's volume before the copy is started, never into a running one.
func TestRedisTestPutsTheDataInPlaceBeforeTheCopyStarts(t *testing.T) {
	tw := redisTestWorld(t, n64(5), 5)
	var mu sync.Mutex
	var order []string
	answer := tw.f.answer
	tw.f.answer = func(server uuid.UUID, j proto.Job) (proto.JobResult, bool) {
		if j.Kind == proto.JobBackupRestore && j.Backup.Into != nil {
			mu.Lock()
			if v := j.Backup.Into.Volumes["data"]; v != "" {
				order = append(order, "data "+v)
			} else {
				order = append(order, "count")
			}
			mu.Unlock()
		}
		return answer(server, j)
	}
	tw.d.Push = func(context.Context, uuid.UUID) error {
		mu.Lock()
		defer mu.Unlock()
		order = append(order, "start")
		return nil
	}
	if res := tw.runDB(t); res.State != backups.TestPassed {
		t.Fatalf("result = %+v", res)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(order) < 3 || !strings.HasPrefix(order[0], "data ") || !strings.Contains(order[0], "-r") || order[1] != "start" || order[2] != "count" {
		t.Fatalf("order = %v, want the data in place, then the start, then the count", order)
	}
}
