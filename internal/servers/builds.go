// Build limits: how much of a server its image builds may use. The defaults
// come from the server's size, someone can save other values per server, and
// every limit is a ceiling for builds, not a reservation taken from the apps.
package servers

import (
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const gib = int64(1) << 30

// The bounds of the defaults and of what someone may save.
const (
	maxDefaultBuildMemory = 12 * gib // the most memory builds get by default
	maxDefaultBuildCache  = 40 * gib // the most disk the build cache gets by default
	memoryPerBuildSlot    = 4 * gib  // one build at a time for each of these
	maxDefaultBuildSlots  = 4
	minBuildMemory        = gib
	minBuildCache         = gib
	minBuildCPU           = 0.5
	maxBuildSlots         = 8
)

// BuildLimits is what image builds on one server may use: CPUs, memory
// shared by the builds running at once, how many builds run at once, and
// the disk the build cache may fill.
type BuildLimits struct {
	CPU         float64 `json:"cpu"`
	MemoryBytes int64   `json:"memoryBytes"`
	CacheBytes  int64   `json:"cacheBytes"`
	Slots       int     `json:"slots"`
}

// SavedBuildLimits is the limits someone chose for a server. A nil field
// follows the default for the server's size.
type SavedBuildLimits struct {
	// Off is set when builds are turned off on the server (#780): no builder
	// runs and its memory is free for the apps. The other limits stay saved.
	Off         *bool    `json:"off,omitempty"`
	CPU         *float64 `json:"cpu,omitempty"`
	MemoryBytes *int64   `json:"memoryBytes,omitempty"`
	Slots       *int     `json:"slots,omitempty"`
	CacheBytes  *int64   `json:"cacheBytes,omitempty"`
}

// smallServer is the memory under which turning builds off is suggested: a
// real build needs a few GB, and an idle builder takes memory from the apps.
const smallServer = 2 * gib

// BuildsOff reports whether builds are turned off on s.
func BuildsOff(s Server) bool {
	return s.SavedBuildLimits != nil && s.SavedBuildLimits.Off != nil && *s.SavedBuildLimits.Off
}

// SuggestBuildsOff reports whether to suggest turning builds off on s: its
// memory is known, is under 2 GB and builds are still on.
func SuggestBuildsOff(s Server) bool {
	return !BuildsOff(s) && s.MemTotalBytes > 0 && s.MemTotalBytes < smallServer
}

// NoBuildsSentence is what someone is told when an image would be built on a
// server that does not build (#780).
func NoBuildsSentence(name string) string {
	return name + " does not build images: builds are turned off here. Build the image elsewhere, with GitHub Actions or on another server, and deploy that, or turn builds on in this server's Settings."
}

// BuildsOffOn reports whether builds are turned off on a server, and its name.
func BuildsOffOn(ctx context.Context, q db.Querier, serverID uuid.UUID) (off bool, name string, err error) {
	s, err := scan(q.QueryRow(ctx, `select `+cols+` from servers where id = $1`, serverID))
	if err != nil {
		return false, "", err
	}
	return BuildsOff(s), s.Name, nil
}

// DefaultBuildLimits works the build limits out from a server's size: half
// its CPUs (at least one), 40% of its memory up to 12 GiB, one build at a
// time for every 4 GiB of that memory (between 1 and 4), and 10% of its
// disk up to 40 GiB for the build cache. A server whose size is not known
// yet gets no memory and no cache, so nothing builds there.
func DefaultBuildLimits(cpus int, memBytes, diskBytes int64) BuildLimits {
	l := BuildLimits{
		CPU:         max(float64(cpus)/2, 1),
		MemoryBytes: min(max(memBytes, 0)*2/5, maxDefaultBuildMemory),
		CacheBytes:  min(max(diskBytes, 0)/10, maxDefaultBuildCache),
	}
	l.Slots = defaultBuildSlots(l.MemoryBytes)
	return l
}

// defaultBuildSlots is one build at a time for every 4 GiB of build memory,
// between 1 and 4.
func defaultBuildSlots(memoryBytes int64) int {
	return int(min(max(memoryBytes/memoryPerBuildSlot, 1), maxDefaultBuildSlots))
}

// EffectiveBuildLimits is the limits builds on a server run under: each
// saved value over its default. Slots follow the build memory in use until
// someone saves a number of slots.
func EffectiveBuildLimits(s Server) BuildLimits {
	l := DefaultBuildLimits(s.CPUCount, s.MemTotalBytes, s.DiskTotalBytes)
	saved := s.SavedBuildLimits
	if saved == nil {
		return l
	}
	if saved.CPU != nil {
		l.CPU = *saved.CPU
	}
	if saved.MemoryBytes != nil {
		l.MemoryBytes = *saved.MemoryBytes
		l.Slots = defaultBuildSlots(l.MemoryBytes)
	}
	if saved.Slots != nil {
		l.Slots = *saved.Slots
	}
	if saved.CacheBytes != nil {
		l.CacheBytes = *saved.CacheBytes
	}
	return l
}

// registerBuildActions adds the actions that change and reset a server's
// build limits, and the one that clears its build cache.
func registerBuildActions(reg *actions.Registry, d ActionDeps) {
	reg.Register(actions.Definition{
		Name: "server.set_build_limits", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServerID    uuid.UUID
				CPU         *float64
				MemoryBytes *int64
				Slots       *int
				CacheBytes  *int64
				Off         *bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := lockIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if in.CPU == nil && in.MemoryBytes == nil && in.Slots == nil && in.CacheBytes == nil && in.Off == nil {
				return actions.Result{}, actions.Invalid("Say which build limit to change: builds on or off, CPUs, memory, build slots or build cache.")
			}
			onlyOff := in.Off != nil && in.CPU == nil && in.MemoryBytes == nil && in.Slots == nil && in.CacheBytes == nil
			if !onlyOff && (s.CPUCount <= 0 || s.MemTotalBytes <= 0 || s.DiskTotalBytes <= 0) {
				return actions.Result{}, actions.Invalid(s.Name + " has not connected yet, so its size is not known. Set its build limits after its helper connects.")
			}
			if msg := checkBuildLimits(s, in.CPU, in.MemoryBytes, in.Slots, in.CacheBytes); msg != "" {
				return actions.Result{}, actions.Invalid(msg)
			}

			before := EffectiveBuildLimits(s)
			saved := SavedBuildLimits{}
			if s.SavedBuildLimits != nil {
				saved = *s.SavedBuildLimits
			}
			if in.CPU != nil {
				saved.CPU = in.CPU
			}
			if in.MemoryBytes != nil {
				saved.MemoryBytes = in.MemoryBytes
			}
			if in.Slots != nil {
				saved.Slots = in.Slots
			}
			if in.CacheBytes != nil {
				saved.CacheBytes = in.CacheBytes
			}
			wasOff := BuildsOff(s)
			if in.Off != nil {
				saved.Off = in.Off
			}
			raw, err := json.Marshal(saved)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update servers set build_limits = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, raw); err != nil {
				return actions.Result{}, err
			}
			s.SavedBuildLimits = &saved
			after := EffectiveBuildLimits(s)

			summary := "Saved build limits on " + s.Name + " at the values builds already use."
			if nowOff := BuildsOff(s); nowOff != wasOff {
				if nowOff {
					summary = "Turned builds off on " + s.Name + ". Its builder stops once running builds finish and its memory is free for the apps. Apps that build from Git here must build elsewhere."
				} else {
					summary = "Turned builds on on " + s.Name + ". Its builder starts again."
				}
			} else if diff := buildLimitChanges(before, after); len(diff) > 0 {
				summary = "Changed build limits on " + s.Name + ": " + strings.Join(diff, ", ") + ". The next builds use them."
			}
			return actions.Result{
				Output:      map[string]any{"limits": after, "defaults": DefaultBuildLimits(s.CPUCount, s.MemTotalBytes, s.DiskTotalBytes)},
				Activity:    activity.Entry{Summary: summary, TargetKind: "server", TargetID: s.ID.String()},
				AfterCommit: d.limitsChanged(s.ID),
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "server.reset_build_limits", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ServerID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := lockIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update servers set build_limits = null where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID); err != nil {
				return actions.Result{}, err
			}
			def := DefaultBuildLimits(s.CPUCount, s.MemTotalBytes, s.DiskTotalBytes)
			summary := "Reset build limits on " + s.Name + " to the defaults for its size."
			if s.MemTotalBytes > 0 && s.DiskTotalBytes > 0 {
				summary = "Reset build limits on " + s.Name + " to the defaults: " + countOf(def.CPU, "CPU") + ", " + sizeOf(def.MemoryBytes) + " of memory, " +
					countOf(float64(def.Slots), "build slot") + ", " + sizeOf(def.CacheBytes) + " of build cache. The next builds use them."
			}
			return actions.Result{
				Output:      map[string]any{"limits": def, "defaults": def},
				Activity:    activity.Entry{Summary: summary, TargetKind: "server", TargetID: s.ID.String()},
				AfterCommit: d.limitsChanged(s.ID),
			}, nil
		},
	})
}

// clearCacheWait is how long the control server waits for a helper to clear
// its build cache before it records that it could not.
const clearCacheWait = 2 * time.Hour

// registerClearCache adds server.clear_build_cache. The action answers at
// once and the helper clears the cache in the background, after the builds
// running then; a second Activity record says what that freed.
func registerClearCache(reg *actions.Registry, d ActionDeps) {
	const name = "server.clear_build_cache"
	reg.Register(actions.Definition{
		Name: name, Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ServerID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := getIn(ctx, tx, c.WorkspaceID, in.ServerID)
			if err != nil {
				return actions.Result{}, err
			}
			if d.ClearBuildCache == nil || d.Connected == nil || !d.Connected(s.ID) {
				return actions.Result{}, actions.Invalid(s.Name + " is not connected, so its build cache cannot be cleared now. Try again once its helper is back.")
			}
			return actions.Result{
				Output: map[string]any{"clearing": true},
				Activity: activity.Entry{
					Summary:    "Started clearing the build cache on " + s.Name + ". It waits for running builds to finish.",
					TargetKind: "server", TargetID: s.ID.String(),
				},
				AfterCommit: func() { go d.clearCache(name, c, s) },
			}, nil
		},
	})
}

// clearCache has s's helper clear its build cache and records how it went.
func (d ActionDeps) clearCache(name string, c actions.Call, s Server) {
	ctx, cancel := context.WithTimeout(context.Background(), clearCacheWait)
	defer cancel()
	freed, err := d.ClearBuildCache(ctx, s.ID)
	summary := "Cleared the build cache on " + s.Name + " (" + sizeOf(freed) + ")."
	switch {
	case err != nil:
		summary = "Could not clear the build cache on " + s.Name + ": " + strings.TrimSuffix(err.Error(), ".") + "."
	case freed == 0:
		summary = "Cleared the build cache on " + s.Name + ". It was already empty."
	}
	if err == nil {
		// Cleared: a 0 the helper reports from now is believed (#1798).
		_ = d.Store.ForgetCacheUsed(context.WithoutCancel(ctx), s.ID)
	}
	e := actions.Followup(name, c, activity.Entry{Summary: summary, TargetKind: "server", TargetID: s.ID.String()})
	// Nothing is left to tell if even this fails: the helper's own log has it.
	_ = activity.Insert(context.WithoutCancel(ctx), d.Store.pool, e)
}

// limitsChanged sends a server's helper its new build limits once the change
// is saved, or does nothing when no one listens.
func (d ActionDeps) limitsChanged(id uuid.UUID) func() {
	if d.OnBuildLimits == nil {
		return nil
	}
	return func() { d.OnBuildLimits(id) }
}

// lockIn reads a server and holds its row until the action's transaction
// ends, so two changes to its limits cannot overwrite each other.
func lockIn(ctx context.Context, tx pgx.Tx, wsID, id uuid.UUID) (Server, error) {
	return scan(tx.QueryRow(ctx, `select `+cols+` from servers where workspace_id = $1 and id = $2 and removed_at is null for update`, wsID, id))
}

// checkBuildLimits returns why the given limits cannot be saved on s, in
// plain words, or "" when they can. Only the limits given are checked.
func checkBuildLimits(s Server, cpu *float64, memory *int64, slots *int, cache *int64) string {
	if cpu != nil && (*cpu < minBuildCPU || *cpu > float64(s.CPUCount)) {
		return "Build CPUs must be between " + number(minBuildCPU) + " and " + strconv.Itoa(s.CPUCount) + ", the number of CPUs " + s.Name + " has."
	}
	if memory != nil {
		most := s.MemTotalBytes / 5 * 4
		if most < minBuildMemory {
			return s.Name + " has " + sizeOf(s.MemTotalBytes) + " of memory, too little to change build memory. Builds need at least " + sizeOf(minBuildMemory) + "."
		}
		if *memory < minBuildMemory || *memory > most {
			return "Build memory must be at least " + sizeOf(minBuildMemory) + " and at most " + sizeOf(most) + ", which is 80% of the memory " + s.Name + " has."
		}
	}
	if slots != nil && (*slots < 1 || *slots > maxBuildSlots) {
		return "Build slots must be between 1 and " + strconv.Itoa(maxBuildSlots) + "."
	}
	if cache != nil {
		most := s.DiskTotalBytes / 5 * 4
		if most < minBuildCache {
			return s.Name + " has a " + sizeOf(s.DiskTotalBytes) + " disk, too small to change the build cache. The cache needs at least " + sizeOf(minBuildCache) + "."
		}
		if *cache < minBuildCache || *cache > most {
			return "The build cache must be at least " + sizeOf(minBuildCache) + " and at most " + sizeOf(most) + ", which is 80% of the disk " + s.Name + " has."
		}
	}
	return ""
}

// buildLimitChanges names each limit that differs, old value then new.
func buildLimitChanges(before, after BuildLimits) []string {
	var out []string
	if before.CPU != after.CPU {
		out = append(out, "CPUs from "+number(before.CPU)+" to "+number(after.CPU))
	}
	if before.MemoryBytes != after.MemoryBytes {
		out = append(out, "memory from "+sizeOf(before.MemoryBytes)+" to "+sizeOf(after.MemoryBytes))
	}
	if before.Slots != after.Slots {
		out = append(out, "build slots from "+strconv.Itoa(before.Slots)+" to "+strconv.Itoa(after.Slots))
	}
	if before.CacheBytes != after.CacheBytes {
		out = append(out, "build cache from "+sizeOf(before.CacheBytes)+" to "+sizeOf(after.CacheBytes))
	}
	return out
}

// number writes n with at most one decimal: 8, 1.5.
func number(n float64) string {
	return strconv.FormatFloat(float64(int64(n*10+0.5))/10, 'f', -1, 64)
}

// sizeOf writes a number of bytes the way the dashboard does: 12 GB, 1.6 GB.
func sizeOf(bytes int64) string {
	return number(float64(bytes)/float64(gib)) + " GB"
}

// countOf writes a number with its noun: 1 CPU, 8 CPUs, 3 build slots.
func countOf(n float64, noun string) string {
	if n == 1 {
		return "1 " + noun
	}
	return number(n) + " " + noun + "s"
}

// HelperBuilds is what a server's helper is told about builds: the server's
// name, for the messages it writes, and the limits builds run within. The
// limits are nil while the server's size is not known (its helper has not
// connected yet), so nothing builds on a guess.
func HelperBuilds(ctx context.Context, q db.Querier, serverID uuid.UUID) (name string, limits *proto.BuildLimits, off bool, err error) {
	s, err := scan(q.QueryRow(ctx, `select `+cols+` from servers where id = $1`, serverID))
	if err != nil {
		return "", nil, false, err
	}
	if BuildsOff(s) {
		return s.Name, nil, true, nil
	}
	l := EffectiveBuildLimits(s)
	if l.MemoryBytes <= 0 || l.CacheBytes <= 0 {
		return s.Name, nil, false, nil
	}
	return s.Name, &proto.BuildLimits{CPU: l.CPU, MemoryBytes: l.MemoryBytes, CacheBytes: l.CacheBytes, Slots: l.Slots}, false, nil
}
