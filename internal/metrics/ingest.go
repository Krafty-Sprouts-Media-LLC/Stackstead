// Package metrics stores the samples helpers send (servers, services, sites
// and the copies that died) and answers range queries for the charts.
package metrics

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

// Insert stores one sample. A repeated sample (same server and time, for
// example resent after a reconnect) is ignored.
func Insert(ctx context.Context, q db.Querier, serverID uuid.UUID, m proto.Metrics) error {
	_, err := q.Exec(ctx,
		`insert into server_metrics (server_id, at, cpu_pct, mem_used_bytes, disk_used_bytes, load1, load5, load15, net_rx_bps, net_tx_bps, own)
		 values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) on conflict (server_id, at) do nothing`,
		serverID, m.At, m.CPUPct, int64(m.MemUsedBytes), int64(m.DiskUsedBytes), m.Load1, m.Load5, m.Load15,
		int64(m.NetRxBps), int64(m.NetTxBps), ownJSON(m.Own))
	return err
}

// ownJSON is what Stackstead itself uses, as stored; nil when the helper
// did not say.
func ownJSON(own []proto.OwnPart) []byte {
	if own == nil {
		return nil
	}
	b, err := json.Marshal(own)
	if err != nil {
		return nil
	}
	return b
}

// InsertContainers stores each service's use on one server at one time.
// Samples naming no valid service are skipped; a repeated one is ignored.
func InsertContainers(ctx context.Context, q db.Querier, serverID uuid.UUID, at time.Time, cs []proto.ContainerSample) error {
	ours, err := ownParts(ctx, q, serverID, ids(cs, func(c proto.ContainerSample) string { return c.ServiceID }))
	if err != nil {
		return err
	}
	for _, c := range cs {
		svc, err := uuid.Parse(c.ServiceID)
		if err != nil || !ours[svc] {
			continue
		}
		if _, err := q.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes,
			net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) on conflict do nothing`,
			svc, serverID, at, c.CPUPct, c.MemBytes, c.MemLimitBytes,
			int64(c.NetRxBps), int64(c.NetTxBps), int64(c.DiskReadBps), int64(c.DiskWriteBps)); err != nil {
			return err
		}
		if err := insertCopies(ctx, q, svc, serverID, at, c.Copies); err != nil {
			return err
		}
	}
	return nil
}

// InsertPeakFinals raises the peak of each ended run's newest minute (#1795): a
// run is its container and start, and its part is this server's. It never adds a
// row and never touches the average, the count or the limit; a run with no row is
// left alone. It does not depend on the part having a copy in the sample.
func InsertPeakFinals(ctx context.Context, q db.Querier, serverID uuid.UUID, fs []proto.PeakFinal) error {
	ours, err := ownParts(ctx, q, serverID, ids(fs, func(f proto.PeakFinal) string { return f.ServiceID }))
	if err != nil {
		return err
	}
	for _, f := range fs {
		svc, err := uuid.Parse(f.ServiceID)
		if err != nil || !ours[svc] || f.Name == "" || len(f.Name) > 255 || f.StartedAt.IsZero() || f.PeakBytes <= 0 {
			continue
		}
		if _, err := q.Exec(ctx, `update copy_memory set peak_bytes = greatest(peak_bytes, $5)
			where service_id = $1 and server_id = $2 and container = $3 and started_at = $4 and step = 60
				and at = (select max(m.at) from copy_memory m
					where m.service_id = $1 and m.server_id = $2 and m.container = $3 and m.started_at = $4 and m.step = 60)`,
			svc, serverID, f.Name, f.StartedAt, f.PeakBytes); err != nil {
			return err
		}
	}
	return nil
}

// insertCopies folds each copy's memory into its minute row (#308).
func insertCopies(ctx context.Context, q db.Querier, svc, serverID uuid.UUID, at time.Time, cs []proto.CopyMem) error {
	for _, c := range cs {
		if c.Name == "" || c.StartedAt.IsZero() || c.MemBytes < 0 || len(c.Name) > 255 {
			continue
		}
		if _, err := q.Exec(ctx, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, limit_bytes, samples)
			values ($1, $2, $3, $4, 60, date_trunc('minute', $5::timestamptz), $6, $8, $7, 1)
			on conflict (service_id, container, started_at, step, at) do update set
				avg_bytes = (copy_memory.avg_bytes * copy_memory.samples + excluded.avg_bytes) / (copy_memory.samples + 1),
				peak_bytes = greatest(copy_memory.peak_bytes, excluded.peak_bytes),
				limit_bytes = excluded.limit_bytes, samples = copy_memory.samples + 1`,
			// The helper's highest working set between samples (#1795), when it sent one above the sample.
			svc, serverID, c.Name, c.StartedAt, at, c.MemBytes, max(c.MemLimitBytes, 0), max(c.MemBytes, c.PeakBytes)); err != nil {
			return err
		}
	}
	return nil
}

// oomJobs are the job names a helper may send with an out-of-memory kill.
var oomJobs = map[string]bool{"backup": true, "base-backup": true, "restore": true, "files": true, "builder": true, "proxy": true}

// InsertOOMKills stores a sample's out-of-memory kills (#306). A kill naming
// a part this server does not run is dropped (never another's); one naming
// no valid part or job counts as outside Stackstead's apps. A sample sent
// twice is stored once. received is when the control server got it.
func InsertOOMKills(ctx context.Context, q db.Querier, serverID uuid.UUID, at, received time.Time, ks []proto.OOMKill) error {
	for _, k := range ks {
		if k.Kills <= 0 {
			continue
		}
		var svc *uuid.UUID
		var job *string
		switch {
		case oomJobs[k.Job]:
			job = &k.Job
		case k.ServiceID != "":
			id, err := uuid.Parse(k.ServiceID)
			if err != nil {
				continue
			}
			if ok, err := onServer(ctx, q, id, serverID); err != nil {
				return err
			} else if !ok {
				continue
			}
			svc = &id
		}
		process := k.Process
		if len(process) > 64 {
			process = process[:64]
		}
		if _, err := q.Exec(ctx, `insert into oom_kills (server_id, service_id, job, at, process, kills, at_limit, received_at)
			values ($1, $2, $3, $4, $5, $6, $7, $8) on conflict do nothing`,
			serverID, svc, job, at, strings.ReplaceAll(strings.ToValidUTF8(process, ""), "\x00", ""), min(k.Kills, 1_000_000), k.AtLimit, received); err != nil {
			return err
		}
	}
	return nil
}

// InsertDeaths stores the copies that died. A death sent twice (resent after
// a reconnect) is ignored.
func InsertDeaths(ctx context.Context, q db.Querier, serverID uuid.UUID, ds []proto.Death) error {
	for _, d := range ds {
		svc, err := uuid.Parse(d.ServiceID)
		if err != nil {
			continue
		}
		if ok, err := onServer(ctx, q, svc, serverID); err != nil {
			return err
		} else if !ok {
			continue // a part this server does not run: never another's
		}
		var code *int // not known: Docker restarted the copy before its exit was seen
		if !d.ExitUnknown {
			code = &d.ExitCode
		}
		if _, err := q.Exec(ctx, `insert into service_deaths (service_id, server_id, at, exit_code, container, oom_killed)
			values ($1, $2, $3, $4, $5, $6) on conflict do nothing`, svc, serverID, d.At, code, d.Container, d.OOMKilled); err != nil {
			return err
		}
	}
	return nil
}

// StoppedCopyKeep is how long the last lines of a stopped copy are kept (#960).
const StoppedCopyKeep = 7 * 24 * time.Hour

// StoppedCleaner returns the function that masks one part's secrets in text.
type StoppedCleaner func(ctx context.Context, service uuid.UUID) (func(string) string, error)

// InsertStoppedCopies stores the last lines of copies that stopped, cut to
// the limits again here (a helper may send more), and drops a part's copies
// beyond its newest StoppedCopiesPerPart. A copy sent twice is ignored.
//
// clean, when set, hides the part's secrets in every line before it is
// stored, with the values the part has now: a secret rotated later no longer
// matches anything, so a stored line must never hold it in clear (#1014). A
// copy whose secrets cannot be loaded is not stored (fail closed).
func InsertStoppedCopies(ctx context.Context, q db.Querier, serverID uuid.UUID, cs []proto.StoppedCopy, clean StoppedCleaner) error {
	return InsertStoppedCopiesLogged(ctx, q, serverID, cs, clean, nil)
}

// InsertStoppedCopiesLogged is InsertStoppedCopies that also tells logf when
// a copy is dropped because its part's secrets cannot be loaded (#1026): the
// drop is safe, but without a line a missing crash log cannot be explained.
// logf may be nil.
func InsertStoppedCopiesLogged(ctx context.Context, q db.Querier, serverID uuid.UUID, cs []proto.StoppedCopy, clean StoppedCleaner, logf func(string, ...any)) error {
	for _, c := range cs {
		svc, err := uuid.Parse(c.ServiceID)
		if err != nil || c.Container == "" || c.At.IsZero() {
			continue
		}
		if ok, err := onServer(ctx, q, svc, serverID); err != nil {
			return err
		} else if !ok {
			continue // a part this server does not run: never another's
		}
		lines := proto.CutStoppedLines(c.Lines)
		// A copy that wrote nothing is kept only when it was replaced: Logs says where it
		// stopped (#1786). One that stopped on its own is told by its death.
		if len(lines) == 0 {
			if !c.Replaced {
				continue
			}
			lines = []proto.LogLine{}
		}
		var mask func(string) string
		if clean != nil {
			if mask, err = clean(ctx, svc); err != nil {
				if logf != nil {
					logf("warning: dropped the stopped copy %s of part %s: its secrets could not be loaded: %v", c.Container, svc, err)
				}
				continue // without the secrets to hide, nothing is kept
			}
		}
		size := 0
		for i := range lines {
			if mask != nil {
				lines[i].Text = mask(lines[i].Text)
			}
			size += len(lines[i].Text)
			// A time PostgreSQL cannot read would fail every answer that reads it.
			if y := lines[i].At.Year(); y < 2000 || y > 9999 {
				lines[i].At = c.At
			}
			lines[i].Container, lines[i].ServiceID, lines[i].Cursor = "", "", ""
		}
		body, err := json.Marshal(lines)
		if err != nil {
			return err
		}
		if _, err := q.Exec(ctx, `insert into stopped_copies (service_id, container, stopped_at, server_id, exit_code, replaced, lines, bytes)
			values ($1, $2, $3, $4, $5, $6, $7, $8) on conflict do nothing`,
			svc, c.Container, c.At, serverID, c.ExitCode, c.Replaced, body, size); err != nil {
			return err
		}
		// Copies with lines and copies without (a replaced copy that wrote nothing) each keep the
		// newest StoppedCopiesPerPart, so a part deployed often cannot push out its crash copies.
		if _, err := q.Exec(ctx, `delete from stopped_copies where service_id = $1 and (container, stopped_at) not in (
			select container, stopped_at from (
				select container, stopped_at, row_number() over (partition by lines = '[]'::jsonb order by stopped_at desc, container) as n
				from stopped_copies where service_id = $1) k where n <= $2)`,
			svc, proto.StoppedCopiesPerPart); err != nil {
			return err
		}
	}
	return nil
}

// InsertSites stores each address's requests since the previous sample. With no
// request there is no answer time: it is stored as unknown, never as 0 ms.
func InsertSites(ctx context.Context, q db.Querier, serverID uuid.UUID, at time.Time, ss []proto.SiteSample) error {
	ours, err := ownParts(ctx, q, serverID, ids(ss, func(x proto.SiteSample) string { return x.ServiceID }))
	if err != nil {
		return err
	}
	for _, x := range ss {
		svc, err := uuid.Parse(x.ServiceID)
		if err != nil || x.Host == "" || !ours[svc] {
			continue
		}
		var p50, p95 *float64
		if x.Requests > 0 {
			p50, p95 = &x.P50Ms, &x.P95Ms
		}
		if _, err := q.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, r2xx, r3xx, r4xx, r5xx, p50_ms, p95_ms)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) on conflict do nothing`,
			x.Host, svc, serverID, at, x.Requests, x.R2xx, x.R3xx, x.R4xx, x.R5xx, p50, p95); err != nil {
			return err
		}
	}
	return nil
}

// InsertDatabases stores each database's own numbers, and its statement
// totals when they came with them. Samples naming no
// valid service are skipped; a repeated one is ignored.
func InsertDatabases(ctx context.Context, q db.Querier, serverID uuid.UUID, at time.Time, ds []proto.DatabaseSample) error {
	ours, err := ownParts(ctx, q, serverID, ids(ds, func(d proto.DatabaseSample) string { return d.ServiceID }))
	if err != nil {
		return err
	}
	for _, d := range ds {
		svc, err := uuid.Parse(d.ServiceID)
		if err != nil || !ours[svc] {
			continue
		}
		for name, v := range d.Values {
			if !slices.Contains(Names[KindDatabase], name) {
				continue
			}
			if _, err := q.Exec(ctx, `insert into database_samples (service_id, server_id, at, name, value)
				values ($1, $2, $3, $4, $5) on conflict do nothing`, svc, serverID, at, name, v); err != nil {
				return err
			}
		}
		// The exact version it runs, for updates within its major (#710).
		if d.Version != "" {
			if _, err := q.Exec(ctx, `insert into database_versions (service_id, running, running_at)
				select $1, $2, $3 where exists (select 1 from services where id = $1)
				on conflict (service_id) do update set running = $2, running_at = $3`, svc, d.Version, at); err != nil {
				return err
			}
		}
		if st := d.Statements; st != nil && st.On {
			for _, r := range st.Rows {
				if _, err := q.Exec(ctx, `insert into statement_samples (service_id, at, queryid, query, calls, total_ms, rows, whole_table)
					values ($1, $2, $3, $4, $5, $6, $7, $8) on conflict do nothing`,
					svc, at, r.QueryID, r.Query, r.Calls, r.TotalMs, r.Rows, r.WholeTable); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// InsertLogCounts adds each service's error and warning lines per minute,
// for the parts of serverID's workspace.
func InsertLogCounts(ctx context.Context, q db.Querier, serverID uuid.UUID, cs []proto.LogCount) error {
	ours, err := ownParts(ctx, q, serverID, ids(cs, func(c proto.LogCount) string { return c.ServiceID }))
	if err != nil {
		return err
	}
	for _, c := range cs {
		svc, err := uuid.Parse(c.ServiceID)
		if err != nil || !ours[svc] {
			continue
		}
		if _, err := q.Exec(ctx, `insert into log_counts (service_id, minute, errors, warns) values ($1, $2, $3, $4)
			on conflict (service_id, minute) do update set errors = log_counts.errors + excluded.errors, warns = log_counts.warns + excluded.warns`,
			svc, c.Minute.UTC().Truncate(time.Minute), c.Errors, c.Warns); err != nil {
			return err
		}
	}
	return nil
}

// ownParts is which of ids are parts of server's own workspace. A helper's
// samples are kept only for those: it may report a part of its workspace
// that another of its servers runs (a move's or a restore's copy), never
// another workspace's.
func ownParts(ctx context.Context, q db.Querier, server uuid.UUID, ids []uuid.UUID) (map[uuid.UUID]bool, error) {
	out := map[uuid.UUID]bool{}
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := q.Query(ctx, `select s.id from services s join servers v on v.workspace_id = s.workspace_id
		where v.id = $1 and s.id = any($2)`, server, ids)
	if err != nil {
		return nil, err
	}
	got, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	for _, id := range got {
		out[id] = true
	}
	return out, nil
}

// ids are the valid part ids among xs.
func ids[T any](xs []T, id func(T) string) []uuid.UUID {
	var out []uuid.UUID
	for _, x := range xs {
		if u, err := uuid.Parse(id(x)); err == nil {
			out = append(out, u)
		}
	}
	return out
}

// onServer reports whether service runs on server: what a helper reports is
// kept only for parts its own server runs, so a helper (or one taken over)
// can never write into another server's, or another workspace's, parts.
func onServer(ctx context.Context, q db.Querier, service, server uuid.UUID) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists (select 1 from services s join environments e on e.id = s.environment_id
		where s.id = $1 and e.server_id = $2)`, service, server).Scan(&ok)
	return ok, err
}
