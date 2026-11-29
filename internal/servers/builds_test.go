// Tests for build limits: the defaults worked out from a server's size, saved
// values over those defaults, and the actions that change and reset them.
package servers_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"

	"github.com/google/uuid"
)

const (
	gib = int64(1) << 30
	tib = int64(1) << 40
)

func TestBuildDefaults_OwnersServer(t *testing.T) {
	got := servers.DefaultBuildLimits(16, 32*gib, 320*gib)
	want := servers.BuildLimits{CPU: 8, MemoryBytes: 12 * gib, Slots: 3, CacheBytes: 32 * gib}
	if got != want {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
}

func TestBuildDefaults_SmallServer(t *testing.T) {
	got := servers.DefaultBuildLimits(2, 4*gib, 40*gib)
	want := servers.BuildLimits{CPU: 1, MemoryBytes: 4 * gib * 2 / 5, Slots: 1, CacheBytes: 4 * gib}
	if got != want {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
}

func TestBuildDefaults_HugeServerCaps(t *testing.T) {
	got := servers.DefaultBuildLimits(64, 256*gib, 4*tib)
	want := servers.BuildLimits{CPU: 32, MemoryBytes: 12 * gib, Slots: 3, CacheBytes: 40 * gib}
	if got != want {
		t.Fatalf("defaults = %+v, want %+v", got, want)
	}
}

// A one-CPU server still gets a whole CPU and one slot, and a server that
// has not reported its size yet has no memory or cache to give.
func TestBuildDefaults_EdgesOfTheTable(t *testing.T) {
	if got := servers.DefaultBuildLimits(1, 2*gib, 20*gib); got.CPU != 1 || got.Slots != 1 || got.MemoryBytes != 2*gib*2/5 || got.CacheBytes != 2*gib {
		t.Fatalf("one CPU = %+v", got)
	}
	if got := servers.DefaultBuildLimits(3, 16*gib, 100*gib); got.CPU != 1.5 || got.Slots != 1 || got.MemoryBytes != 16*gib*2/5 {
		t.Fatalf("three CPUs = %+v", got)
	}
	if got := servers.DefaultBuildLimits(8, 20*gib, 100*gib); got.Slots != 2 || got.MemoryBytes != 8*gib {
		t.Fatalf("20 GiB = %+v, want 8 GiB of build memory and 2 slots", got)
	}
	if got := servers.DefaultBuildLimits(0, 0, 0); got != (servers.BuildLimits{CPU: 1, Slots: 1}) {
		t.Fatalf("unknown size = %+v", got)
	}
}

// Saved values win over the defaults, one by one. Slots follow the build
// memory in use until someone saves a number of slots.
func TestBuildLimits_SavedOverDefaults(t *testing.T) {
	s := servers.Server{CPUCount: 16, MemTotalBytes: 32 * gib, DiskTotalBytes: 320 * gib}
	if got, want := servers.EffectiveBuildLimits(s), servers.DefaultBuildLimits(16, 32*gib, 320*gib); got != want {
		t.Fatalf("nothing saved = %+v, want the defaults %+v", got, want)
	}
	mem := 16 * gib
	s.SavedBuildLimits = &servers.SavedBuildLimits{MemoryBytes: &mem}
	if got, want := servers.EffectiveBuildLimits(s), (servers.BuildLimits{CPU: 8, MemoryBytes: 16 * gib, Slots: 4, CacheBytes: 32 * gib}); got != want {
		t.Fatalf("memory saved = %+v, want %+v", got, want)
	}
	slots, cpu, cache := 2, 4.0, 20*gib
	s.SavedBuildLimits = &servers.SavedBuildLimits{MemoryBytes: &mem, Slots: &slots, CPU: &cpu, CacheBytes: &cache}
	if got, want := servers.EffectiveBuildLimits(s), (servers.BuildLimits{CPU: 4, MemoryBytes: 16 * gib, Slots: 2, CacheBytes: 20 * gib}); got != want {
		t.Fatalf("all saved = %+v, want %+v", got, want)
	}
}

// sized inserts a server that has reported its size.
func (f *fixture) sized(t *testing.T, ws uuid.UUID, name string, cpus int, mem, disk int64) uuid.UUID {
	t.Helper()
	id := f.addServer(t, ws, name)
	if _, err := f.pool.Exec(context.Background(), `update servers set cpu_count = $2, mem_total_bytes = $3, disk_total_bytes = $4 where id = $1`, id, cpus, mem, disk); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) lastActivity(t *testing.T) string {
	t.Helper()
	var s string
	if err := f.pool.QueryRow(context.Background(), `select summary from activity order by id desc limit 1`).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *fixture) limits(t *testing.T, ws, id uuid.UUID) servers.BuildLimits {
	t.Helper()
	s, err := f.store.Get(context.Background(), ws, id)
	if err != nil {
		t.Fatal(err)
	}
	return servers.EffectiveBuildLimits(s)
}

func TestSetBuildLimits_AdminOnlyAndBounds(t *testing.T) {
	f := newFixture(t)
	id := f.sized(t, f.wsA, "edge-01", 16, 32*gib, 320*gib)
	defaults := servers.DefaultBuildLimits(16, 32*gib, 320*gib)

	for _, r := range []tenancy.Role{tenancy.RoleViewer, tenancy.RoleDeveloper} {
		if _, err := f.exec(t, "server.set_build_limits", r, f.wsA, map[string]any{"serverId": id, "slots": 2}); !errors.Is(err, actions.ErrForbidden) {
			t.Fatalf("%s set: err = %v, want forbidden", r, err)
		}
		if _, err := f.exec(t, "server.reset_build_limits", r, f.wsA, map[string]any{"serverId": id}); !errors.Is(err, actions.ErrForbidden) {
			t.Fatalf("%s reset: err = %v, want forbidden", r, err)
		}
	}
	// Another workspace's admin cannot find the server.
	if _, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsB, map[string]any{"serverId": id, "slots": 2}); !errors.Is(err, servers.ErrNotFound) {
		t.Fatalf("other workspace: err = %v, want not found", err)
	}

	refused := []struct {
		name string
		in   map[string]any
		say  string
	}{
		{"nothing to change", map[string]any{}, "Say which build limit to change"},
		{"memory below 1 GiB", map[string]any{"memoryBytes": gib - 1}, "at least 1 GB"},
		{"memory above 80% of the server's", map[string]any{"memoryBytes": 32*gib*4/5 + 1}, "at most 25.6 GB"},
		{"no slots", map[string]any{"slots": 0}, "between 1 and 8"},
		{"nine slots", map[string]any{"slots": 9}, "between 1 and 8"},
		{"cache below 1 GiB", map[string]any{"cacheBytes": gib - 1}, "at least 1 GB"},
		{"cache larger than the disk allows", map[string]any{"cacheBytes": 320*gib*4/5 + 1}, "at most 256 GB"},
		{"no CPU", map[string]any{"cpu": 0}, "between 0.5 and 16"},
		{"more CPUs than the server has", map[string]any{"cpu": 17}, "between 0.5 and 16"},
	}
	for _, c := range refused {
		c.in["serverId"] = id
		_, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, c.in)
		msg, ok := servers.IsInvalid(err)
		if !ok || !strings.Contains(msg, c.say) {
			t.Fatalf("%s: err = %v, want a message with %q", c.name, err, c.say)
		}
		if strings.Contains(msg, "—") {
			t.Fatalf("%s: message has an em dash: %s", c.name, msg)
		}
	}
	if got := f.limits(t, f.wsA, id); got != defaults {
		t.Fatalf("refused changes saved something: %+v", got)
	}

	// Raising memory alone moves the slots with it, and the Activity says both.
	if _, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "memoryBytes": 16 * gib}); err != nil {
		t.Fatal(err)
	}
	if got, want := f.limits(t, f.wsA, id), (servers.BuildLimits{CPU: 8, MemoryBytes: 16 * gib, Slots: 4, CacheBytes: 32 * gib}); got != want {
		t.Fatalf("after memory = %+v, want %+v", got, want)
	}
	if got, want := f.lastActivity(t), "Changed build limits on edge-01: memory from 12 GB to 16 GB, build slots from 3 to 4. The next builds use them."; got != want {
		t.Fatalf("activity = %q\nwant       %q", got, want)
	}

	// A later change keeps what was saved before.
	if _, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "slots": 2, "cpu": 4, "cacheBytes": 20 * gib}); err != nil {
		t.Fatal(err)
	}
	if got, want := f.limits(t, f.wsA, id), (servers.BuildLimits{CPU: 4, MemoryBytes: 16 * gib, Slots: 2, CacheBytes: 20 * gib}); got != want {
		t.Fatalf("after the rest = %+v, want %+v", got, want)
	}
	if got, want := f.lastActivity(t), "Changed build limits on edge-01: CPUs from 8 to 4, build slots from 4 to 2, build cache from 32 GB to 20 GB. The next builds use them."; got != want {
		t.Fatalf("activity = %q\nwant       %q", got, want)
	}

	// Reset goes back to the defaults for the server's size.
	if _, err := f.exec(t, "server.reset_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id}); err != nil {
		t.Fatal(err)
	}
	if got := f.limits(t, f.wsA, id); got != defaults {
		t.Fatalf("after reset = %+v, want the defaults %+v", got, defaults)
	}
	if got, want := f.lastActivity(t), "Reset build limits on edge-01 to the defaults: 8 CPUs, 12 GB of memory, 3 build slots, 32 GB of build cache. The next builds use them."; got != want {
		t.Fatalf("activity = %q\nwant       %q", got, want)
	}
	var saved *string
	if err := f.pool.QueryRow(context.Background(), `select build_limits::text from servers where id = $1`, id).Scan(&saved); err != nil || saved != nil {
		t.Fatalf("after reset the saved limits = %v (%v), want none", saved, err)
	}
}

// A server that has not connected yet has no size to check the limits
// against, so they cannot be set.
func TestSetBuildLimits_ServerSizeNotKnownYet(t *testing.T) {
	f := newFixture(t)
	id := f.addServer(t, f.wsA, "new-01")
	_, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "slots": 2})
	if msg, ok := servers.IsInvalid(err); !ok || !strings.Contains(msg, "new-01 has not connected yet") {
		t.Fatalf("err = %v, want a message saying the server has not connected yet", err)
	}
}

// Builds can be turned off per server, even before its size is known; the
// saved limits are kept, and turning them on again restores them (#780).
func TestSetBuildLimits_TurnBuildsOffAndOn(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	id := f.sized(t, f.wsA, "small-01", 1, gib, 25*gib)
	for _, r := range []tenancy.Role{tenancy.RoleViewer, tenancy.RoleDeveloper} {
		if _, err := f.exec(t, "server.set_build_limits", r, f.wsA, map[string]any{"serverId": id, "off": true}); !errors.Is(err, actions.ErrForbidden) {
			t.Fatalf("%s: err = %v, want forbidden", r, err)
		}
	}
	s, _ := f.store.Get(ctx, f.wsA, id)
	if servers.BuildsOff(s) || !servers.SuggestBuildsOff(s) {
		t.Fatalf("a 1 GB server: off %v, suggested %v; want on, and off suggested", servers.BuildsOff(s), servers.SuggestBuildsOff(s))
	}
	if _, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "off": true}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.lastActivity(t), "Turned builds off on small-01") {
		t.Fatalf("activity = %q", f.lastActivity(t))
	}
	s, _ = f.store.Get(ctx, f.wsA, id)
	if !servers.BuildsOff(s) || servers.SuggestBuildsOff(s) {
		t.Fatalf("after: off %v, suggested %v; want off and no more suggestion", servers.BuildsOff(s), servers.SuggestBuildsOff(s))
	}
	if _, _, off, err := servers.HelperBuilds(ctx, f.pool, id); err != nil || !off {
		t.Fatalf("helper told off = %v, %v", off, err)
	}
	if _, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": id, "off": false}); err != nil {
		t.Fatal(err)
	}
	if _, limits, off, err := servers.HelperBuilds(ctx, f.pool, id); err != nil || off || limits == nil {
		t.Fatalf("on again: limits %+v, off %v, %v", limits, off, err)
	}
	// A server that has not said its size can still be set not to build.
	fresh := f.addServer(t, f.wsA, "new-01")
	if _, err := f.exec(t, "server.set_build_limits", tenancy.RoleAdmin, f.wsA, map[string]any{"serverId": fresh, "off": true}); err != nil {
		t.Fatalf("size unknown: %v", err)
	}
}

func TestSuggestBuildsOffOnlyForSmallKnownServers(t *testing.T) {
	for _, c := range []struct {
		mem  int64
		want bool
	}{{0, false}, {gib, true}, {2*gib - 1, true}, {2 * gib, false}, {16 * gib, false}} {
		if got := servers.SuggestBuildsOff(servers.Server{MemTotalBytes: c.mem}); got != c.want {
			t.Errorf("%d bytes: suggested %v, want %v", c.mem, got, c.want)
		}
	}
}
