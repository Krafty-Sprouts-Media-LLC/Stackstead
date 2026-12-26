package investigate

// The tools about health: a service's metrics over a range, a server's
// state with the services on it the caller may see, a public address's
// checks and incidents, and a service's backup coverage.

import (
	"context"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// Series sums up one measure over a range.
type Series struct {
	Start  *float64   `json:"start"`
	End    *float64   `json:"end"`
	Peak   *float64   `json:"peak"`
	PeakAt *time.Time `json:"peakAt,omitempty"`
	Limit  *float64   `json:"limit,omitempty"`
}

// series reads (at, value) rows into a Series.
func series(rows pgx.Rows) (Series, error) {
	var s Series
	for rows.Next() {
		var at time.Time
		var v *float64
		if err := rows.Scan(&at, &v); err != nil {
			rows.Close()
			return s, err
		}
		if v == nil {
			continue
		}
		x := *v
		if s.Start == nil {
			s.Start = &x
		}
		s.End = &x
		if s.Peak == nil || x > *s.Peak {
			p, a := x, at
			s.Peak, s.PeakAt = &p, &a
		}
	}
	rows.Close()
	return s, rows.Err()
}

func registerHealth(reg *actions.Registry, d Deps) {
	type metricsInput struct {
		ServiceInput
		RangeInput
	}
	reg.RegisterQuery(actions.Query{
		Name:        "service_metrics",
		Description: "A service's CPU (percent), memory (bytes, with its limit), requests, server errors (5xx) and response time (p95, ms) over a range: start, end, peak and when. Default range: the last hour.",
		MinRole:     tenancy.RoleViewer, Input: metricsInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[metricsInput](c)
			if err != nil {
				return nil, err
			}
			t, err := service(ctx, tx, c, in.Service)
			if err != nil {
				return nil, err
			}
			from, to := in.bounds(d.now())
			one := func(sql string) (Series, error) {
				rows, err := tx.Query(ctx, sql, t.ID, from, to, c.WorkspaceID)
				if err != nil {
					return Series{}, err
				}
				return series(rows)
			}
			out := map[string]any{"name": t.Name, "from": from, "to": to}
			for key, sql := range map[string]string{
				"cpuPercent":   `select at, sum(cpu_pct)::float8 from container_samples where service_id = $1 and at between $2 and $3 and server_id in (select id from servers where workspace_id = $4) group by at order by at`,
				"memory":       `select at, sum(mem_bytes)::float8 from container_samples where service_id = $1 and at between $2 and $3 and server_id in (select id from servers where workspace_id = $4) group by at order by at`,
				"requests":     `select at, sum(requests)::float8 from site_samples where service_id = $1 and at between $2 and $3 and server_id in (select id from servers where workspace_id = $4) group by at order by at`,
				"serverErrors": `select at, sum(r5xx)::float8 from site_samples where service_id = $1 and at between $2 and $3 and server_id in (select id from servers where workspace_id = $4) group by at order by at`,
				"p95Ms":        `select at, max(p95_ms)::float8 from site_samples where service_id = $1 and at between $2 and $3 and server_id in (select id from servers where workspace_id = $4) group by at order by at`,
			} {
				s, err := one(sql)
				if err != nil {
					return nil, err
				}
				out[key] = s
			}
			var limit *float64
			_ = tx.QueryRow(ctx, `select max(mem_limit_bytes)::float8 from container_samples where service_id = $1 and at between $2 and $3
				and server_id in (select id from servers where workspace_id = $4)`, t.ID, from, to, c.WorkspaceID).Scan(&limit)
			mem := out["memory"].(Series)
			mem.Limit = limit
			out["memory"] = mem
			return out, nil
		},
	})

	// ServerLine is one server in list_servers.
	type ServerLine struct {
		ID            uuid.UUID  `json:"id"`
		Name          string     `json:"name"`
		Online        bool       `json:"online"`
		LastReport    *time.Time `json:"lastReport"`
		HelperVersion string     `json:"helperVersion"`
		CPUs          int        `json:"cpus"`
		MemoryBytes   int64      `json:"memoryBytes"`
		DiskBytes     int64      `json:"diskBytes"`
		Services      int        `json:"services"`
	}
	reg.RegisterQuery(actions.Query{
		Name:        "list_servers",
		Description: "The workspace's servers you can see: each one's name, whether its helper is reporting, its size, and how many of the services you can see run on it. A server running nothing you can see is not listed. Use a name from here with server_status. The control server itself (the machine that runs Stackstead) is listed only if it was also added as a server.",
		MinRole:     tenancy.RoleViewer, Input: struct{}{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			list, err := visibleServices(ctx, tx, c)
			if err != nil {
				return nil, err
			}
			on := map[uuid.UUID]int{}
			for _, t := range list {
				on[t.ServerID]++
			}
			rows, err := tx.Query(ctx, `select id, name, coalesce(agent_version, ''), coalesce(cpu_count, 0), coalesce(mem_total_bytes, 0), coalesce(disk_total_bytes, 0), last_seen_at
				from servers where workspace_id = $1 and removed_at is null order by lower(name)`, c.WorkspaceID)
			if err != nil {
				return nil, err
			}
			defer rows.Close()
			out := []ServerLine{}
			now := d.now()
			for rows.Next() {
				var s ServerLine
				if err := rows.Scan(&s.ID, &s.Name, &s.HelperVersion, &s.CPUs, &s.MemoryBytes, &s.DiskBytes, &s.LastReport); err != nil {
					return nil, err
				}
				s.Services = on[s.ID]
				// As server_status: a server running nothing the caller may see
				// is not listed.
				if s.Services == 0 {
					continue
				}
				s.Online = s.LastReport != nil && now.Sub(*s.LastReport) < 2*time.Minute
				out = append(out, s)
			}
			if err := rows.Err(); err != nil {
				return nil, err
			}
			return map[string]any{"servers": out}, nil
		},
	})

	type serverInput struct {
		Server string `json:"server" jsonschema:"the server's id or name"`
		RangeInput
	}
	reg.RegisterQuery(actions.Query{
		Name:        "server_status",
		Description: "A server's CPU, memory and disk now and their peaks over a range, its size, helper version, when it last reported, and the services on it you can see.",
		MinRole:     tenancy.RoleViewer, Input: serverInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[serverInput](c)
			if err != nil {
				return nil, err
			}
			list, err := visibleServices(ctx, tx, c)
			if err != nil {
				return nil, err
			}
			var id uuid.UUID
			var name, agent string
			var cpus int
			var mem, disk int64
			var seen *time.Time
			err = tx.QueryRow(ctx, `select id, name, coalesce(agent_version, ''), coalesce(cpu_count, 0), coalesce(mem_total_bytes, 0), coalesce(disk_total_bytes, 0), last_seen_at
				from servers where workspace_id = $1 and removed_at is null and (id::text = $2 or lower(name) = lower($2))`, c.WorkspaceID, strings.TrimSpace(in.Server)).
				Scan(&id, &name, &agent, &cpus, &mem, &disk, &seen)
			if err != nil {
				return nil, projects.ErrNotFound
			}
			on := []ServiceLine{}
			for _, t := range list {
				if t.ServerID == id {
					on = append(on, ServiceLine{ID: t.ID, Name: t.Name, App: t.App, Environment: t.Environment, Kind: t.Kind})
				}
			}
			if len(on) == 0 {
				return nil, projects.ErrNotFound // a server running nothing the caller may see
			}
			from, to := in.bounds(d.now())
			out := map[string]any{"name": name, "helperVersion": agent, "cpus": cpus, "memoryBytes": mem, "diskBytes": disk,
				"lastReport": seen, "from": from, "to": to, "services": on}
			for key, col := range map[string]string{"cpuPercent": "cpu_pct", "memoryUsed": "mem_used_bytes", "diskUsed": "disk_used_bytes"} {
				rows, err := tx.Query(ctx, `select at, `+col+`::float8 from server_metrics where server_id = $1 and at between $2 and $3 order by at`, id, from, to)
				if err != nil {
					return nil, err
				}
				s, err := series(rows)
				if err != nil {
					return nil, err
				}
				out[key] = s
			}
			return out, nil
		},
	})

	type uptimeInput struct {
		Address string `json:"address" jsonschema:"the public address, as checked (for example shop.example.com)"`
		RangeInput
	}
	reg.RegisterQuery(actions.Query{
		Name:        "uptime",
		Description: "A public address's uptime checks over a range (default the last day): how many were up or down, response times, the last failures, incidents with their cause, and when its certificate ends.",
		MinRole:     tenancy.RoleViewer, Input: uptimeInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[uptimeInput](c)
			if err != nil {
				return nil, err
			}
			if in.From.IsZero() {
				in.From = d.now().Add(-24 * time.Hour)
			}
			from, to := in.bounds(d.now())
			var check, svc uuid.UUID
			var cert *time.Time
			if err := tx.QueryRow(ctx, `select id, service_id, cert_expires_at from uptime_checks where workspace_id = $1 and lower(address) = lower($2)`,
				c.WorkspaceID, strings.TrimSpace(in.Address)).Scan(&check, &svc, &cert); err != nil {
				return nil, projects.ErrNotFound
			}
			if _, err := service(ctx, tx, c, svc.String()); err != nil {
				return nil, err
			}
			var up, down int
			var avg, worst *float64
			_ = tx.QueryRow(ctx, `select count(*) filter (where up), count(*) filter (where not up), avg(ms)::float8, max(ms)::float8
				from uptime_results where check_id = $1 and at between $2 and $3`, check, from, to).Scan(&up, &down, &avg, &worst)
			type failure struct {
				At     time.Time `json:"at"`
				Status *int      `json:"status"`
				Error  string    `json:"untrusted_error"`
			}
			frows, err := tx.Query(ctx, `select at, status, error from uptime_results where check_id = $1 and at between $2 and $3 and not up order by at desc limit 10`, check, from, to)
			if err != nil {
				return nil, err
			}
			fails, err := pgx.CollectRows(frows, func(r pgx.CollectableRow) (failure, error) {
				var f failure
				return f, r.Scan(&f.At, &f.Status, &f.Error)
			})
			if err != nil {
				return nil, err
			}
			type incident struct {
				Started time.Time  `json:"started"`
				Ended   *time.Time `json:"ended"`
				Cause   string     `json:"untrusted_cause"`
			}
			irows, err := tx.Query(ctx, `select started_at, ended_at, cause from uptime_incidents where check_id = $1 and (ended_at is null or ended_at > $2) order by started_at desc limit 20`, check, from)
			if err != nil {
				return nil, err
			}
			incs, err := pgx.CollectRows(irows, func(r pgx.CollectableRow) (incident, error) {
				var x incident
				return x, r.Scan(&x.Started, &x.Ended, &x.Cause)
			})
			if err != nil {
				return nil, err
			}
			return map[string]any{"address": in.Address, "from": from, "to": to, "up": up, "down": down, "averageMs": avg, "slowestMs": worst,
				"lastFailures": fails, "incidents": incs, "certificateEnds": cert}, nil
		},
	})

	reg.RegisterQuery(actions.Query{
		Name:        "backup_status",
		Description: "A service's backup coverage: its policy, its state (covered, late, failing, not backed up) with the reason, each part's last good backup, and the oldest of them.",
		MinRole:     tenancy.RoleViewer, Input: ServiceInput{},
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (any, error) {
			in, err := decode[ServiceInput](c)
			if err != nil {
				return nil, err
			}
			t, err := service(ctx, tx, c, in.Service)
			if err != nil {
				return nil, err
			}
			list, err := backups.Coverage(ctx, tx, c.WorkspaceID, c.Actor, d.now())
			if err != nil {
				return nil, err
			}
			for _, x := range list {
				if x.ServiceID == t.ID {
					clean, err := variables.CleanerFor(ctx, tx, d.Box, c.WorkspaceID, t.ID)
					if err != nil {
						return nil, err
					}
					hide, err := newHider(ctx, tx, c)
					if err != nil {
						return nil, err
					}
					return coverageAnswer(x, func(s string) string { return hide.reason(clean(s)) }), nil
				}
			}
			return map[string]any{"name": t.Name, "state": "not backed up", "untrusted_reason": "It follows no backup policy."}, nil
		},
	})
}

// coverageAnswer is a service's backup coverage as a tool answers it. The
// reason can hold a run's error text, so it is cleaned and marked untrusted.
func coverageAnswer(x backups.ServiceCoverage, clean func(string) string) map[string]any {
	return map[string]any{"name": x.Name, "kind": x.Kind, "project": x.Project, "environment": x.Env, "policy": x.Policy,
		"state": x.State, "untrusted_reason": clean(x.Reason), "parts": x.Parts, "lastOk": x.LastOK, "sqliteHint": x.SQLite}
}
