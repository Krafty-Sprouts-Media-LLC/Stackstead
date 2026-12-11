// Server memory running short (#1619): servers book what their parts
// really use, not their ceilings, so a server whose real use stays near
// full is said before the kernel has to stop anything.
package alerts

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
)

// KindServerMemoryShort is a server whose memory has stayed above
// shortShare of its total for shortFor. Not KindServerOOM, which says the
// kernel killed something.
const KindServerMemoryShort = "server-memory-short"

const (
	// shortShare is the share of a server's memory past which it is short.
	shortShare = 0.9
	// shortClear is the share under which an open alert clears: lower than
	// shortShare, so a server hovering at the line keeps one alert (#1728).
	shortClear = 0.85
	// shortFor is how long its use stays above shortShare before it is said.
	shortFor = 10 * time.Minute
	// shortLook is how far back the samples are read: enough for shortFor
	// and a few missed ones.
	shortLook = time.Hour
	// shortFresh is how recent the newest sample must be to count: an older
	// one is a server not reporting, said by its own alert.
	shortFresh = 3 * time.Minute
)

// serverShortRule raises KindServerMemoryShort when every sample of the
// server's memory for the last shortFor was above shortShare of its total,
// and clears it once the newest one is at or under shortClear.
func (r *Rules) serverShortRule(ctx context.Context, ws, server uuid.UUID, name string, now time.Time) error {
	var total int64
	var newest, start *time.Time
	var newestUsed *int64
	// start: when use was last seen at or under the line, so how long it
	// has been above it without a break; with none in the hour, its first
	// sample.
	err := r.pool().QueryRow(ctx, `with m as (
			select at, mem_used_bytes from server_metrics where server_id = $1 and at > $2 and at <= $3 and mem_used_bytes is not null),
		v as (select coalesce(mem_total_bytes, 0) as total from servers where id = $1)
		select v.total,
			(select max(at) from m), (select mem_used_bytes from m order by at desc limit 1),
			coalesce((select max(at) from m where mem_used_bytes <= v.total * $4::float8), (select min(at) from m))
		from v`, server, now.Add(-shortLook), now, shortShare).Scan(&total, &newest, &newestUsed, &start)
	if err != nil {
		return err
	}
	if total <= 0 || newest == nil || now.Sub(*newest) > shortFresh {
		return nil // not known, or not reporting: it stays as it is
	}
	if float64(*newestUsed) <= float64(total)*shortClear {
		return r.E.Clear(ctx, &ws, KindServerMemoryShort, server)
	}
	if float64(*newestUsed) <= float64(total)*shortShare {
		return nil // between the lines: an open alert stays, none is raised
	}
	if start == nil || newest.Sub(*start) < shortFor {
		return nil
	}
	var most []string
	rows, err := r.pool().Query(ctx, `select s.name, c.mem_bytes from (
			select distinct on (service_id) service_id, mem_bytes from container_samples
			where server_id = $1 and at > $2 and mem_bytes is not null order by service_id, at desc) c
		join services s on s.id = c.service_id and s.workspace_id = $3 order by c.mem_bytes desc, s.name limit 3`, server, now.Add(-shortLook), ws)
	if err != nil {
		return err
	}
	for rows.Next() {
		var part string
		var b int64
		if err := rows.Scan(&part, &b); err != nil {
			rows.Close()
			return err
		}
		most = append(most, fmt.Sprintf("%s (%s)", part, sizeWords(b)))
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	what := fmt.Sprintf("It has used more than 90%% of its %s for 10 minutes.", sizeWords(total))
	if len(most) > 0 {
		what += " Using the most: " + strings.Join(most, ", ") + "."
	}
	return r.E.Raise(ctx, Alert{WorkspaceID: &ws, Kind: KindServerMemoryShort, SubjectKind: "server", SubjectID: server, Name: name, Severity: Action,
		Title:   name + "'s memory is nearly full",
		What:    what,
		Matters: "If it fills up, the kernel stops processes to free memory, and the apps on it slow down or stop. Nothing has been stopped yet.",
		Todo:    "Move an app to another server, or give " + name + " more memory.",
		Link:    "/w/" + ws.String() + "/servers/" + server.String(),
	})
}
