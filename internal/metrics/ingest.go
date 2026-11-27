// Package metrics stores the samples helpers send (servers, services, sites
// and the copies that died) and answers range queries for the charts.
package metrics

import (
	"context"
	"slices"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"

	"github.com/google/uuid"
)

// Insert stores one sample. A repeated sample (same server and time, for
// example resent after a reconnect) is ignored.
func Insert(ctx context.Context, q db.Querier, serverID uuid.UUID, m proto.Metrics) error {
	_, err := q.Exec(ctx,
		`insert into server_metrics (server_id, at, cpu_pct, mem_used_bytes, disk_used_bytes, load1, load5, load15, net_rx_bps, net_tx_bps)
		 values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) on conflict (server_id, at) do nothing`,
		serverID, m.At, m.CPUPct, int64(m.MemUsedBytes), int64(m.DiskUsedBytes), m.Load1, m.Load5, m.Load15,
		int64(m.NetRxBps), int64(m.NetTxBps))
	return err
}

// InsertContainers stores each service's use on one server at one time.
// Samples naming no valid service are skipped; a repeated one is ignored.
func InsertContainers(ctx context.Context, q db.Querier, serverID uuid.UUID, at time.Time, cs []proto.ContainerSample) error {
	for _, c := range cs {
		svc, err := uuid.Parse(c.ServiceID)
		if err != nil {
			continue
		}
		if _, err := q.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes,
			net_rx_bps, net_tx_bps, disk_read_bps, disk_write_bps)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10) on conflict do nothing`,
			svc, serverID, at, c.CPUPct, c.MemBytes, c.MemLimitBytes,
			int64(c.NetRxBps), int64(c.NetTxBps), int64(c.DiskReadBps), int64(c.DiskWriteBps)); err != nil {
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

// InsertSites stores each address's requests since the previous sample.
func InsertSites(ctx context.Context, q db.Querier, serverID uuid.UUID, at time.Time, ss []proto.SiteSample) error {
	for _, x := range ss {
		svc, err := uuid.Parse(x.ServiceID)
		if err != nil || x.Host == "" {
			continue
		}
		if _, err := q.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests, r2xx, r3xx, r4xx, r5xx, p50_ms, p95_ms)
			values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11) on conflict do nothing`,
			x.Host, svc, serverID, at, x.Requests, x.R2xx, x.R3xx, x.R4xx, x.R5xx, x.P50Ms, x.P95Ms); err != nil {
			return err
		}
	}
	return nil
}

// InsertDatabases stores each database's own numbers, and its statement
// totals when they came with them. Samples naming no
// valid service are skipped; a repeated one is ignored.
func InsertDatabases(ctx context.Context, q db.Querier, serverID uuid.UUID, at time.Time, ds []proto.DatabaseSample) error {
	for _, d := range ds {
		svc, err := uuid.Parse(d.ServiceID)
		if err != nil {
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

// InsertLogCounts adds each service's error and warning lines per minute.
func InsertLogCounts(ctx context.Context, q db.Querier, cs []proto.LogCount) error {
	for _, c := range cs {
		svc, err := uuid.Parse(c.ServiceID)
		if err != nil {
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
