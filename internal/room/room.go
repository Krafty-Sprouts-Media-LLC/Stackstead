// Package room works out how much memory a server has left for new apps
// from what the server really uses (#2050), as other platforms do: nothing is
// set aside for an app in advance. Each part's memory limit is only its
// ceiling; under it, a part uses what it needs and the rest stays free for
// the others.
//
// Room for new apps = the server's memory − the most it really used in the
// last Window (its own measure, everything on it, builds left out) − Margin.
// A part added within the last Fresh counts its limit on top, until the
// server's own measure has caught up with it.
package room

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const (
	// Window is how far back the server's highest use is looked for.
	Window = 7 * 24 * time.Hour
	// Fresh is how long a new part counts its limit, until the server's
	// own measure includes it.
	Fresh = time.Hour
	// NoLimitBytes is what a new part without a memory limit counts.
	NoLimitBytes = 1 << 30
)

// Margin is what a server keeps free for the system and builds: 1 GB, or a
// tenth of a larger server.
func Margin(totalBytes int64) int64 {
	return max(1<<30, totalBytes/10)
}

// builder is the SQL for the builder's memory in the sample m, from what the
// helper reports Stackstead itself uses (#781): builds are what Margin is
// kept for, so they are not counted twice.
func builder(m string) string {
	return fmt.Sprintf(`coalesce((select sum((o ->> 'memBytes')::bigint) from jsonb_array_elements(
		case when jsonb_typeof(%[1]s.own) = 'array' then %[1]s.own else '[]'::jsonb end) o where o ->> 'name' = 'builder'), 0)`, m)
}

// Ceiling is the SQL for the memory limit of the part s in environment e,
// as it runs or will once deployed, 0 for none; a preview's is capped at
// proto.PreviewMemoryBytes (decision 0014).
func Ceiling(s, e string) string {
	c := fmt.Sprintf(`coalesce(nullif((coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'memoryBytes')::bigint, 0), 0)`, s)
	return fmt.Sprintf(`(case when %[2]s.pull_request is not null then least(coalesce(nullif(%[1]s, 0), %[3]d), %[3]d) else %[1]s end)`, c, e, proto.PreviewMemoryBytes)
}

// Copies is the SQL for how many copies of the part s run: none while
// paused, one while scheduled, else its replicas.
func Copies(s string) string {
	return fmt.Sprintf(`(case when coalesce((coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'paused')::boolean, false) then 0
		when coalesce(coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'schedule', '') <> '' then 1
		else greatest(coalesce((coalesce(%[1]s.live_settings, %[1]s.settings) ->> 'replicas')::int, 1), 1) end)`, s)
}

// Limits is the SQL for what the part s counts while new: its limit (or
// NoLimitBytes without one) for each copy it runs.
func Limits(s, e string) string {
	return fmt.Sprintf(`((case when %[1]s > 0 then %[1]s else %[2]d end) * %[3]s)::bigint`, Ceiling(s, e), NoLimitBytes, Copies(s))
}

// Used is the SQL for the memory the server whose id is the SQL expression
// server counts as used: the most it really used in any minute of the last
// Window, or its newest sample if higher, builds left out; plus the limits
// of parts added there within the last Fresh.
func Used(server string) string {
	return fmt.Sprintf(`(greatest(
		coalesce((select max(coalesce(a.peak, m.peak)) from metric_rollups m
			left join metric_rollups a on a.step = m.step and a.kind = m.kind and a.subject = m.subject and a.name = 'mem_apps' and a.at = m.at
			where m.step = 60 and m.kind = 'server' and m.subject = (%[1]s)::text and m.name = 'mem'
				and m.at >= now() - interval '%[2]d seconds'), 0),
		coalesce((select sm.mem_used_bytes - %[3]s from server_metrics sm where sm.server_id = %[1]s order by sm.at desc limit 1), 0))
	+ coalesce((select sum(%[4]s) from services ns join environments ne on ne.id = ns.environment_id
		where ne.server_id = %[1]s and ns.restore_of is null and ns.created_at > now() - interval '%[5]d seconds'), 0))::bigint`,
		server, int(Window.Seconds()), builder("sm"), Limits("ns", "ne"), int(Fresh.Seconds()))
}

// Server is one server's memory as Stackstead counts it.
type Server struct {
	TotalBytes  int64
	UsedBytes   int64
	MarginBytes int64
	// RoomBytes is the room for new apps: never below zero.
	RoomBytes int64
}

// Of is the server id's memory, room included. A server that has not said
// how much memory it has has no room.
func Of(ctx context.Context, q db.Querier, ws, server uuid.UUID) (Server, error) {
	var s Server
	err := q.QueryRow(ctx, `select coalesce(v.mem_total_bytes, 0), `+Used("v.id")+` from servers v where v.workspace_id = $1 and v.id = $2`, ws, server).
		Scan(&s.TotalBytes, &s.UsedBytes)
	return s.fill(), err
}

// New is the Server for a total and what is used, as Used counts it.
func New(total, used int64) Server {
	return Server{TotalBytes: total, UsedBytes: used}.fill()
}

func (s Server) fill() Server {
	s.MarginBytes = Margin(s.TotalBytes)
	if s.TotalBytes > 0 {
		s.RoomBytes = max(s.TotalBytes-s.UsedBytes-s.MarginBytes, 0)
	}
	return s
}

// InUse is the SQL for what the part s (in environment e) really needs: the
// most its copies used together in any minute of the last Window, or its
// limits when it has not run there yet; nothing while paused. For a move,
// whose part has history wherever it ran.
func InUse(s, e string) string {
	return fmt.Sprintf(`(case when %[1]s = 0 then 0 else coalesce((select max(r.peak) from metric_rollups r
		where r.step = 60 and r.kind = 'container' and r.subject = %[2]s.id::text and r.name = 'mem'
			and r.at >= now() - interval '%[3]d seconds'), %[4]s) end)::bigint`, Copies(s), s, int(Window.Seconds()), Limits(s, e))
}
