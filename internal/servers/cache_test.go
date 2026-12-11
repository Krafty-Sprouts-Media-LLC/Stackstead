// Tests for clearing a server's build cache from the dashboard, and for
// telling a helper when its build limits change.
package servers_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
)

// activityAbout waits for an Activity record whose summary starts with
// prefix, as the background half of an action writes it, and returns its
// summary, action and actor.
func (f *fixture) activityAbout(t *testing.T, prefix string) (summary, action, actor string) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		err := f.pool.QueryRow(context.Background(), `select summary, action, actor_label from activity where starts_with(summary, $1) order by id desc limit 1`, prefix).Scan(&summary, &action, &actor)
		if err == nil {
			return summary, action, actor
		}
		if time.Now().After(deadline) {
			t.Fatalf("no Activity starting %q: %v", prefix, err)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

func TestClearBuildCache_AdminOnlyScopedAndConnected(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	f.clear = func(context.Context, uuid.UUID) (int64, error) { t.Error("the cache was cleared"); return 0, nil }

	if _, err := f.exec(t, "server.clear_build_cache", tenancy.RoleDeveloper, f.wsA, map[string]any{"serverId": id}); !errors.Is(err, actions.ErrForbidden) {
		t.Fatalf("a developer cleared the build cache: %v", err)
	}
	if _, err := f.exec(t, "server.clear_build_cache", tenancy.RoleOwner, f.wsB, map[string]any{"serverId": id}); !errors.Is(err, servers.ErrNotFound) {
		t.Fatalf("another workspace's owner: %v, want not found", err)
	}
	_, err := f.exec(t, "server.clear_build_cache", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id})
	if msg, ok := invalidMessage(err); !ok || msg != "edge-01 is not connected, so its build cache cannot be cleared now. Try again once its helper is back." {
		t.Fatalf("a server whose helper is away: %v", err)
	}
}

func TestClearBuildCache_RecordsWhatWasFreed(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	f.connected[id] = true
	asked := make(chan uuid.UUID, 1)
	f.clear = func(_ context.Context, server uuid.UUID) (int64, error) {
		asked <- server
		return 31 * gib, nil
	}

	out, err := f.exec(t, "server.clear_build_cache", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id})
	if err != nil || out["clearing"] != true {
		t.Fatalf("clear: %v, %v", out, err)
	}
	// The action answers at once: the helper waits for running builds first.
	if summary, _, _ := f.activityAbout(t, "Started clearing"); summary != "Started clearing the build cache on edge-01. It waits for running builds to finish." {
		t.Fatalf("activity %q", summary)
	}
	select {
	case got := <-asked:
		if got != id {
			t.Fatalf("cleared %s, want %s", got, id)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the helper was never asked")
	}
	summary, action, actor := f.activityAbout(t, "Cleared the build cache")
	if summary != "Cleared the build cache on edge-01 (31 GB)." || action != "server.clear_build_cache" || actor != "k@example.com" {
		t.Fatalf("result recorded as %q by %q for %q", summary, actor, action)
	}
}

func TestClearBuildCache_RecordsWhyItFailed(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	f.connected[id] = true
	f.clear = func(context.Context, uuid.UUID) (int64, error) { return 0, errors.New("BuildKit did not answer.") }

	if _, err := f.exec(t, "server.clear_build_cache", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id}); err != nil {
		t.Fatal(err)
	}
	summary, _, _ := f.activityAbout(t, "Could not clear")
	if summary != "Could not clear the build cache on edge-01: BuildKit did not answer." {
		t.Fatalf("failure recorded as %q", summary)
	}
}

func TestBuildLimits_ChangeTellsTheHelper(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)

	if _, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "cpu": 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(t, "server.reset_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id}); err != nil {
		t.Fatal(err)
	}
	// A refused change sends nothing.
	if _, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "cpu": 99}); err == nil {
		t.Fatal("99 CPUs were accepted")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if !slices.Equal(f.pushed, []uuid.UUID{id, id}) {
		t.Fatalf("helpers told %v, want edge-01 twice", f.pushed)
	}
}

func TestSaveCacheUsed_ShownOnTheServer(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	ctx := context.Background()
	if s, _ := f.store.Get(ctx, f.wsA, id); s.BuildCacheBytes != 0 {
		t.Fatalf("a new server has %d bytes of build cache", s.BuildCacheBytes)
	}
	if err := f.store.SaveCacheUsed(ctx, id, 7*gib); err != nil {
		t.Fatal(err)
	}
	s, err := f.store.Get(ctx, f.wsA, id)
	if err != nil || s.BuildCacheBytes != 7*gib {
		t.Fatalf("build cache %d, %v; want 7 GiB", s.BuildCacheBytes, err)
	}
}

// #1798: the cache is also kept as an hourly figure, so the disk forecast can leave it out of each
// day it forecasts from, not just of today.
func TestSaveCacheUsed_KeptAsAnHourlyFigure(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	ctx := context.Background()
	for _, b := range []int64{3 * gib, 7 * gib} {
		if err := f.store.SaveCacheUsed(ctx, id, b); err != nil {
			t.Fatal(err)
		}
	}
	var n int
	var avg float64
	if err := f.pool.QueryRow(ctx, `select count(*), coalesce(max(avg), 0) from metric_rollups
		where step = 3600 and kind = 'server' and subject = $1 and name = 'cache'`, id.String()).Scan(&n, &avg); err != nil {
		t.Fatal(err)
	}
	if n != 1 || avg != float64(7*gib) {
		t.Fatalf("%d hourly figures, newest %.0f; want 1 of 7 GiB", n, avg)
	}
}

// #1798: a helper that has just restarted says 0 until it has looked: that does not wipe the hour's
// real figure. The hour is the UTC hour of now, worked out in Go.
func TestSaveCacheUsed_ZeroDoesNotOverwriteTheHour(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	ctx := context.Background()
	for _, b := range []int64{7 * gib, 0} {
		if err := f.store.SaveCacheUsed(ctx, id, b); err != nil {
			t.Fatal(err)
		}
	}
	var avg float64
	var at time.Time
	if err := f.pool.QueryRow(ctx, `select avg, at from metric_rollups where step = 3600 and kind = 'server' and subject = $1 and name = 'cache'`, id.String()).Scan(&avg, &at); err != nil {
		t.Fatal(err)
	}
	if avg != float64(7*gib) {
		t.Fatalf("the hour holds %.0f after a 0; want 7 GiB", avg)
	}
	if want := time.Now().UTC().Truncate(time.Hour); !at.Equal(want) && !at.Equal(want.Add(-time.Hour)) {
		t.Fatalf("hour row at %v, want %v", at, want)
	}
}

// #1798: a helper that has just restarted says 0 before it has looked: that does not replace the
// server's figure either, nor start a new hour at 0. Clearing the cache does say 0.
func TestSaveCacheUsed_ZeroKeepsTheFigureUntilCleared(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 8, 16*gib, 200*gib)
	ctx := context.Background()
	if err := f.store.SaveCacheUsed(ctx, id, 7*gib); err != nil {
		t.Fatal(err)
	}
	// A new hour: no row yet, and the helper's first word is 0.
	if _, err := f.pool.Exec(ctx, `delete from metric_rollups where name = 'cache'`); err != nil {
		t.Fatal(err)
	}
	if err := f.store.SaveCacheUsed(ctx, id, 0); err != nil {
		t.Fatal(err)
	}
	if s, _ := f.store.Get(ctx, f.wsA, id); s.BuildCacheBytes != 7*gib {
		t.Fatalf("a 0 replaced the figure: %d", s.BuildCacheBytes)
	}
	var n int
	_ = f.pool.QueryRow(ctx, `select count(*) from metric_rollups where name = 'cache'`).Scan(&n)
	if n != 0 {
		t.Fatalf("a 0 began a new hour: %d rows", n)
	}
	if err := f.store.ForgetCacheUsed(ctx, id); err != nil {
		t.Fatal(err)
	}
	if s, _ := f.store.Get(ctx, f.wsA, id); s.BuildCacheBytes != 0 {
		t.Fatalf("cleared, and still %d", s.BuildCacheBytes)
	}
}
