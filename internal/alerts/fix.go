package alerts

// An alert's fix in place (#850): for the kinds whose cure is one number, the
// choice and the button the dashboard draws right under the alert. The fix is
// worked out when the alert is read, from what is true then (what the server
// has free now), and is never stored. Applying it is done by the dashboard
// through the same actions the settings pages use (service.update_settings
// then deploy.start, or server.set_build_limits then deploy.start), so every
// confirmation, role check and Activity record is theirs. A kind with no such
// cure here (a filling disk waits for what #845 builds) offers only the link
// its cause already carries.

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
)

// The two fixes an alert can offer.
const (
	FixMemory      = "memory"       // give a part more memory, then deploy it
	FixBuildMemory = "build-memory" // give a server's builds more memory, then deploy again
)

// BuildFixMB is the build memory the build fix asks for: the 2 GB that
// Next.js and the like need.
const BuildFixMB = 2048

// memorySizes are the memory limits a part is offered, in MB (the sizes the
// part's own Memory line offers).
var memorySizes = []int{384, 512, 768, 1024, 2048, 3072}

// FixSize is one memory size a fix offers.
type FixSize struct {
	MB int `json:"mb"`
	// Current marks what the part has now (offered, so the row reads as a
	// scale, but not a change).
	Current bool `json:"current,omitempty"`
	// Suggested marks the size Stackstead would pick.
	Suggested bool `json:"suggested,omitempty"`
}

// Fix is the one-click cure an alert offers.
type Fix struct {
	Kind      string    `json:"kind"`
	ServiceID uuid.UUID `json:"serviceId"`
	Service   string    `json:"service"`
	ServerID  uuid.UUID `json:"serverId"`
	Server    string    `json:"server"`
	// CurrentMB is the part's memory limit (FixMemory) or the server's
	// build memory (FixBuildMemory) now.
	CurrentMB int `json:"currentMb"`
	// Sizes are the choices for FixMemory: the current size, then the ones
	// above it that the server has room for.
	Sizes []FixSize `json:"sizes,omitempty"`
	// ToMB is the build memory FixBuildMemory sets.
	ToMB int `json:"toMb,omitempty"`
	// Database is true when the part is a managed database (resized via PUT /databases/{id}/size).
	Database bool `json:"database,omitempty"`
}

// MemoryChoices are the sizes a part with a limit of currentMB may be given
// on a server with freeMB left: its own, then up to three above it whose
// extra memory fits. Suggested is the smallest at least twice the current
// limit, or the largest offered when none reaches that. Nil when there is
// nothing above the current size to offer: no fix is worth drawing then.
func MemoryChoices(currentMB, freeMB int) []FixSize {
	var up []int
	for _, m := range memorySizes {
		if m > currentMB && m-currentMB <= freeMB {
			up = append(up, m)
		}
	}
	if len(up) == 0 {
		return nil
	}
	if len(up) > 3 {
		up = up[:3]
	}
	pick := up[len(up)-1]
	for _, m := range up {
		if m >= 2*currentMB {
			pick = m
			break
		}
	}
	out := []FixSize{{MB: currentMB, Current: true}}
	for _, m := range up {
		out = append(out, FixSize{MB: m, Suggested: m == pick})
	}
	return out
}

// FixFor is the fix an open alert offers, or nil. short is the alert's cause
// in a few words (its Short): the fix follows the cause Stackstead found, not
// the kind alone, so a part that crashed for another reason is offered none.
func FixFor(ctx context.Context, q db.Querier, st *servers.Store, ws uuid.UUID, kind string, subject uuid.UUID, short string) *Fix {
	switch {
	case (kind == KindCrashing || kind == KindStopped) && (short == "out of memory" || short == "memory at its limit"):
		return memoryFix(ctx, q, ws, subject)
	case kind == KindDeployFailed && short == "the build ran out of memory":
		return buildFix(ctx, q, st, ws, subject)
	}
	return nil
}

// memoryFix is the memory choice for a part with a limit: sizes up to what
// the server can still book for it (#1619), its own booking included, and
// never past the server's memory less its margin.
func memoryFix(ctx context.Context, q db.Querier, ws, svc uuid.UUID) *Fix {
	var f Fix
	var svcKind string
	var limit, total, booked, own, copies int64
	err := q.QueryRow(ctx, `select s.id, s.name, s.kind, v.id, v.name, coalesce((s.live_settings ->> 'memoryBytes')::bigint, 0), coalesce(v.mem_total_bytes, 0),
			`+booking.OnServer("v.id")+`, `+booking.Part("s", "e")+` * `+booking.Copies("s")+`, greatest(`+booking.Copies("s")+`, 1)
		from services s join environments e on e.id = s.environment_id join servers v on v.id = e.server_id
		where s.id = $1 and s.workspace_id = $2 and v.removed_at is null`, svc, ws).
		Scan(&f.ServiceID, &f.Service, &svcKind, &f.ServerID, &f.Server, &limit, &total, &booked, &own, &copies)
	if err != nil || limit <= 0 || total <= 0 {
		return nil // no limit set: it is the server's memory that ran out, not a setting
	}
	can := total - booking.Margin(total)
	room := min(can, (can-booked+own)/copies)
	f.Kind, f.CurrentMB, f.Database = FixMemory, int(limit>>20), svcKind == "database"
	f.Sizes = MemoryChoices(f.CurrentMB, max(int(room>>20)-f.CurrentMB, 0))
	if f.Sizes == nil {
		return nil
	}
	return &f
}

// buildFix is "give builds 2 GB and retry", when it would raise the build
// memory and the server has room (builds may take at most half of it).
func buildFix(ctx context.Context, q db.Querier, st *servers.Store, ws, svc uuid.UUID) *Fix {
	var f Fix
	err := q.QueryRow(ctx, `select s.id, s.name, v.id, v.name
		from services s join environments e on e.id = s.environment_id join servers v on v.id = e.server_id
		where s.id = $1 and s.workspace_id = $2 and v.removed_at is null`, svc, ws).Scan(&f.ServiceID, &f.Service, &f.ServerID, &f.Server)
	if err != nil {
		return nil
	}
	srv, err := st.Get(ctx, ws, f.ServerID)
	if err != nil {
		return nil
	}
	cur := servers.EffectiveBuildLimits(srv).MemoryBytes
	const to = int64(BuildFixMB) << 20
	if cur >= to || to > srv.MemTotalBytes/2 {
		return nil
	}
	f.Kind, f.CurrentMB, f.ToMB = FixBuildMemory, int(cur>>20), BuildFixMB
	return &f
}
