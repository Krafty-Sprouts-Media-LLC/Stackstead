// The last lines of copies that stopped or were replaced, kept 7 days
// (#960): what an app's Logs shows under the banner of a copy that is gone.
// Developers and above only, as for every output; every line is masked here
// with the part's secrets before it is answered.
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/loglevel"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// What one answer holds at most (#1014): many parts with many stopped copies
// of up to 64 KB each could make an answer of tens of megabytes. The newest
// copies are kept; older ones are left for the next, narrower look.
const (
	maxStoppedRows  = 100
	maxStoppedBytes = 2 << 20
	// Each part's own share (#1026): parts that keep crashing cannot hide the
	// copies of the others. "truncated" in the answer says when any were left out.
	maxStoppedRowsPerPart  = 10
	maxStoppedBytesPerPart = 256 << 10
)

// How many deaths one answer says at most, newest first: a part in a crash
// loop dies every few seconds, so each part has its own share and cannot push
// out the others' deaths.
const (
	maxStoppedDeaths        = 300
	maxStoppedDeathsPerPart = 60
)

// copyDeath is a copy that stopped on its own, as its server reported it
// (#1785): a copy Docker restarts in place leaves no stopped copy, and one
// killed for memory usually writes nothing, so this is Logs' only sign of it.
type copyDeath struct {
	ServiceID string    `json:"serviceId"`
	Part      string    `json:"part"`
	Container string    `json:"container"`
	Copy      int       `json:"copy,omitempty"`
	At        time.Time `json:"at"`
	ExitCode  *int      `json:"exitCode"`
	OOMKilled bool      `json:"oomKilled"`
	// PeakBytes and LimitBytes are the copy's highest memory on its last run
	// and its limit, when its memory was kept (#1795); left out otherwise.
	PeakBytes  int64 `json:"peakBytes,omitempty"`
	LimitBytes int64 `json:"limitBytes,omitempty"`
}

// lastPeakSQL is a lateral join that finds, for a copy named by columns of
// the row it joins to, its highest memory and its limit on its last run
// (#1795): the copy_memory lines of its latest start up to when it stopped,
// minute and hour rows alike. from is the table alias, at its stop time column.
const lastPeakSQL = `left join lateral (
		select max(m.peak_bytes) as peak, (array_agg(m.limit_bytes order by m.at desc))[1] as lim
		from copy_memory m
		where m.service_id = %[1]s.service_id and m.container = %[1]s.container
			and m.started_at = (select max(s.started_at) from copy_memory s
				where s.service_id = %[1]s.service_id and s.container = %[1]s.container and s.started_at <= %[1]s.%[2]s)
	) pk on true`

// stoppedCopy is one stopped copy as the dashboard reads it.
type stoppedCopy struct {
	ServiceID string    `json:"serviceId"`
	Part      string    `json:"part"`
	Container string    `json:"container"`
	Copy      int       `json:"copy,omitempty"`
	StoppedAt time.Time `json:"stoppedAt"`
	ExitCode  *int      `json:"exitCode"`
	Replaced  bool      `json:"replaced"`
	// PeakBytes and LimitBytes: see copyDeath (#1795).
	PeakBytes  int64           `json:"peakBytes,omitempty"`
	LimitBytes int64           `json:"limitBytes,omitempty"`
	Lines      []proto.LogLine `json:"lines"`
}

// stoppedCopies answers GET .../projects/{id}/logs/stopped?env=: the copies
// of the app's parts on one environment that stopped in the last 7 days,
// newest first, each with its last lines (oldest first), masked.
func (s *server) stoppedCopies(w http.ResponseWriter, r *http.Request) {
	if !actorFrom(r).Role.AtLeast(tenancy.RoleDeveloper) {
		WriteError(w, errViewerLogs, s.Logf)
		return
	}
	pid, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	ctx, ws := r.Context(), workspaceFrom(r)
	if _, err := projects.Get(ctx, s.Pool, actorFrom(r), ws, pid); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// The copy asked for by name, else the app's production copy (its
	// stored mark, never a name).
	envName := strings.TrimSpace(r.URL.Query().Get("env"))
	var envID uuid.UUID
	if err := s.Pool.QueryRow(ctx, `select e.id from environments e join projects p on p.id = e.project_id
		where e.workspace_id = $1 and e.project_id = $2 and ($3 = '' and e.id = p.production_env_id or $3 <> '' and lower(e.name) = lower($3))`,
		ws, pid, envName).Scan(&envID); err != nil {
		WriteError(w, errNotFound, s.Logf)
		return
	}
	now := time.Now().UTC()
	if s.Now != nil {
		now = s.Now()
	}
	since := now.Add(-metrics.StoppedCopyKeep)
	// Both the copies and the deaths are asked for by time (#1786, #1852): a part that restarts
	// every minute fills its newest 60 deaths within the hour, and the newest copies would take
	// every place of a search further back, so a search names its own time.
	from, until := since, time.Time{}
	if t, err := time.Parse(time.RFC3339, r.URL.Query().Get("from")); err == nil && t.After(from) {
		from = t
	}
	if t, err := time.Parse(time.RFC3339, r.URL.Query().Get("to")); err == nil {
		until = t
	}
	// A copy is in the time searched when it stopped in it, or when it wrote its first kept line
	// in it (its lines come before it stopped, so a copy that stopped later can still hold some).
	inWindow := `c.stopped_at >= $3 and ($4::timestamptz is null or c.stopped_at < $4
			or c.lines <> '[]'::jsonb and (c.lines->0->>'at')::timestamptz < $4)`
	var total int
	if err := s.Pool.QueryRow(ctx, `select count(*) from stopped_copies c
		join services x on x.id = c.service_id
		where x.workspace_id = $1 and x.environment_id = $2 and `+inWindow, ws, envID, from, nullTime(until)).Scan(&total); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	// The newest of each part's copies with lines and of those without (#1786) are kept, and of
	// all of them the answer holds maxStoppedRows: copies with lines first, so the replaced copies
	// of parts that write nothing cannot push a crash copy out (#1859). Newest first as answered.
	rows, err := s.Pool.Query(ctx, `select p.service_id, p.name, p.container, p.stopped_at, p.exit_code, p.replaced, p.lines, pk.peak, pk.lim from (
			select q.*, row_number() over (order by q.lines = '[]'::jsonb, q.stopped_at desc, q.container) as g from (
				select c.service_id, x.name, c.container, c.stopped_at, c.exit_code, c.replaced, c.lines,
					row_number() over (partition by c.service_id, c.lines = '[]'::jsonb order by c.stopped_at desc, c.container) as n
				from stopped_copies c
				join services x on x.id = c.service_id
				where x.workspace_id = $1 and x.environment_id = $2 and `+inWindow+`) q
			where q.n <= $6) p
		`+fmt.Sprintf(lastPeakSQL, "p", "stopped_at")+`
		where p.g <= $5
		order by p.stopped_at desc, p.container`, ws, envID, from, nullTime(until), maxStoppedRows, maxStoppedRowsPerPart)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	defer rows.Close()
	out := []stoppedCopy{}
	size := 0
	perPart := map[uuid.UUID]int{}
	clean := map[uuid.UUID]func(string) string{}
	for rows.Next() {
		var c stoppedCopy
		var svc uuid.UUID
		var raw []byte
		var peak, lim *int64
		if err := rows.Scan(&svc, &c.Part, &c.Container, &c.StoppedAt, &c.ExitCode, &c.Replaced, &raw, &peak, &lim); err != nil {
			WriteError(w, err, s.Logf)
			return
		}
		c.PeakBytes, c.LimitBytes = positive(peak), positive(lim)
		// Past the byte cap the older copies are left out, never cut in half.
		if size += len(raw); size > maxStoppedBytes && len(out) > 0 {
			break
		}
		// A part's own share of the bytes: its older copies give way to the others.
		if perPart[svc] += len(raw); perPart[svc] > maxStoppedBytesPerPart && perPart[svc] > len(raw) {
			size -= len(raw)
			continue
		}
		c.ServiceID = svc.String()
		if _, n, ok := proto.ParseContainerName(c.Container); ok {
			c.Copy = n
		}
		if err := json.Unmarshal(raw, &c.Lines); err != nil {
			continue
		}
		// Without the secrets to hide, no output is shown at all (fail closed).
		fn, ok := clean[svc]
		if !ok {
			if fn, err = variables.CleanerFor(ctx, s.Pool, s.Box, ws, svc); err != nil {
				WriteError(w, err, s.Logf)
				return
			}
			clean[svc] = fn
		}
		for i := range c.Lines {
			c.Lines[i].Text = fn(c.Lines[i].Text)
			c.Lines[i].Level = loglevel.Classify(c.Lines[i].Text)
			c.Lines[i].Container, c.Lines[i].ServiceID = c.Container, c.ServiceID
		}
		out = append(out, c)
	}
	if err := rows.Err(); err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	deaths, err := s.copyDeaths(r.Context(), ws, envID, from, until)
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	writeJSON(w, 200, map[string]any{"copies": out, "truncated": len(out) < total, "deaths": deaths})
}

// copyDeaths returns the deaths of the environment's parts since since, and before
// until when it is set, newest first.
func (s *server) copyDeaths(ctx context.Context, ws, envID uuid.UUID, since, until time.Time) ([]copyDeath, error) {
	rows, err := s.Pool.Query(ctx, `select p.service_id, p.name, p.container, p.at, p.exit_code, p.oom_killed, pk.peak, pk.lim from (
			select d.service_id, x.name, d.container, d.at, d.exit_code, d.oom_killed,
				row_number() over (partition by d.service_id order by d.at desc, d.container) as n
			from service_deaths d
			join services x on x.id = d.service_id
			where x.workspace_id = $1 and x.environment_id = $2 and d.at >= $3 and ($6::timestamptz is null or d.at < $6)) p
		`+fmt.Sprintf(lastPeakSQL, "p", "at")+`
		where p.n <= $5
		order by p.at desc, p.container
		limit $4`, ws, envID, since, maxStoppedDeaths, maxStoppedDeathsPerPart, nullTime(until))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []copyDeath{}
	for rows.Next() {
		var d copyDeath
		var svc uuid.UUID
		var peak, lim *int64
		if err := rows.Scan(&svc, &d.Part, &d.Container, &d.At, &d.ExitCode, &d.OOMKilled, &peak, &lim); err != nil {
			return nil, err
		}
		d.PeakBytes, d.LimitBytes = positive(peak), positive(lim)
		d.ServiceID = svc.String()
		if _, n, ok := proto.ParseContainerName(d.Container); ok {
			d.Copy = n
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// positive is *n when it is there and above 0, else 0 (left out of the answer).
func positive(n *int64) int64 {
	if n == nil || *n < 0 {
		return 0
	}
	return *n
}

// nullTime is t, or nil (SQL null) when it is not set.
func nullTime(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
