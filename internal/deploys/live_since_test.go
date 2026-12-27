// #2483: "Last deploy" is when the version running now went live.
package deploys_test

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

func TestLiveSince(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	at := func(hour int) time.Time { return time.Date(2026, 12, 20, hour, 0, 0, 0, time.UTC) }
	part := func(kind, name, image string) uuid.UUID {
		t.Helper()
		id := uuid.New()
		if _, err := f.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image) values ($1, $2, $3, $4, $5, $6)`,
			id, f.ws, f.env, kind, name, image); err != nil {
			t.Fatal(err)
		}
		return id
	}
	db, cache := part("database", "pg", "postgres"), part("app", "store", "redis")
	add := func(status string, asked time.Time, switched, finished *time.Time, parts ...uuid.UUID) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `insert into deployments (id, workspace_id, environment_id, service_ids, trigger, status, created_at, switched_at, finished_at)
			values ($1, $2, $3, $4, 'dashboard', $5, $6, $7, $8)`, uuid.New(), f.ws, f.env, parts, status, asked, switched, finished); err != nil {
			t.Fatal(err)
		}
	}
	want := func(why string, hour int) {
		t.Helper()
		got, err := deploys.LiveSince(ctx, f.pool, f.ws)
		if err != nil {
			t.Fatal(err)
		}
		if hour == 0 {
			if v, ok := got[f.env]; ok {
				t.Errorf("%s: live since %v, want never", why, v)
			}
			return
		}
		if !got[f.env].Equal(at(hour)) {
			t.Errorf("%s: live since %v, want %v", why, got[f.env], at(hour))
		}
	}
	p := func(hour int) *time.Time { v := at(hour); return &v }

	want("no deployment", 0)
	add("failed", at(1), nil, p(2), f.web)
	want("only a failed one", 0)
	add("succeeded", at(3), nil, p(4), f.web)
	want("one from before the switch was recorded", 4)
	add("succeeded", at(5), p(7), p(8), f.web, db)
	want("a long one counts from the switch, not from when it was asked for", 7)
	add("failed", at(9), nil, p(10), f.web)
	add("cancelled", at(9), nil, p(10), f.web)
	add("running", at(11), nil, nil, f.web)
	want("failed, cancelled and running ones after it", 7)
	add("succeeded", at(12), p(12), p(12), db)
	add("succeeded", at(13), p(13), p(13), cache)
	want("a database and a cache alone", 7)
	add("running", at(14), p(15), nil, f.web)
	want("switched, and still stopping the old version", 15)

	other, err := deploys.LiveSince(ctx, f.pool, uuid.New())
	if err != nil || len(other) != 0 {
		t.Errorf("another workspace sees %v (%v)", other, err)
	}
}
