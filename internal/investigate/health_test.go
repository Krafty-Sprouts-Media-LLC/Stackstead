// Tests for the investigation tools about health: a service's metrics with
// peaks against its limits, a server showing only the services the caller
// may see (and not found when it runs none of them), a public address's
// incidents, and a service's backup coverage.
package investigate_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/investigate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
)

func TestMetricsPeaksAndLimits(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	for i, mem := range []int64{100 << 20, 450 << 20, 200 << 20} {
		_, _ = w.pool.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, $4, $5, $6)`,
			w.web, w.server, w.now.Add(-time.Duration(30-i*10)*time.Minute), float32(10*(i+1)), mem, int64(512<<20))
	}
	out, err := w.ask(w.dev, all, "service_metrics", map[string]any{"service": w.web.String()})
	if err != nil {
		t.Fatal(err)
	}
	mem := out["memory"].(map[string]any)
	if mem["peak"].(float64) != float64(450<<20) || mem["limit"].(float64) != float64(512<<20) || mem["end"].(float64) != float64(200<<20) {
		t.Fatalf("memory = %v", mem)
	}
}

// #1775: samples from a server of another workspace are not the part's.
func TestMetricsIgnoreAnotherWorkspacesServer(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	other, theirs := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'Other')`, other); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into servers (id, workspace_id, name) values ($1, $2, 'theirs-01')`, theirs, other); err != nil {
		t.Fatal(err)
	}
	for srv, mem := range map[uuid.UUID]int64{w.server: 100 << 20, theirs: 900 << 20} {
		if _, err := w.pool.Exec(ctx, `insert into container_samples (service_id, server_id, at, cpu_pct, mem_bytes, mem_limit_bytes) values ($1, $2, $3, 5, $4, $5)`,
			w.web, srv, w.now.Add(-10*time.Minute), mem, int64(512<<20)); err != nil {
			t.Fatal(err)
		}
		if _, err := w.pool.Exec(ctx, `insert into site_samples (host, service_id, server_id, at, requests) values ('shop.example.com', $1, $2, $3, $4)`,
			w.web, srv, w.now.Add(-10*time.Minute), mem>>20); err != nil {
			t.Fatal(err)
		}
	}
	out, err := w.ask(w.dev, all, "service_metrics", map[string]any{"service": w.web.String()})
	if err != nil {
		t.Fatal(err)
	}
	if mem := out["memory"].(map[string]any); mem["peak"].(float64) != float64(100<<20) {
		t.Fatalf("memory = %v", mem)
	}
	if req := out["requests"].(map[string]any); req["peak"].(float64) != 100 {
		t.Fatalf("requests = %v", req)
	}
}

func TestServerShowsOnlyVisibleServices(t *testing.T) {
	w := newWorld(t)
	out, err := w.ask(w.dev, all, "server_status", map[string]any{"server": "main-01"})
	if err != nil {
		t.Fatal(err)
	}
	if got := names(out["services"]); len(got) != 1 || got[0] != "a-web" {
		t.Fatalf("a developer on A sees %v on the shared server", got)
	}
}

func TestServerWithNoVisibleProjectNotFound(t *testing.T) {
	w := newWorld(t)
	other := uuid.Must(uuid.NewV7())
	_, _ = w.pool.Exec(context.Background(), `insert into servers (id, workspace_id, name) values ($1, $2, 'lonely-01')`, other, w.ws)
	if _, err := w.ask(w.dev, all, "server_status", map[string]any{"server": "lonely-01"}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("a server running none of the key's projects = %v", err)
	}
	if _, err := w.ask(owner, &actions.Scope{Projects: []uuid.UUID{w.projA}}, "server_status", map[string]any{"server": "lonely-01"}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("an owner's key for A on a server without A = %v", err)
	}
}

func TestUptimeIncidents(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	check := uuid.New()
	_, _ = w.pool.Exec(ctx, `insert into uptime_checks (id, workspace_id, service_id, address) values ($1, $2, $3, 'shop.example')`, check, w.ws, w.web)
	_, _ = w.pool.Exec(ctx, `insert into uptime_results (check_id, at, up, status, ms) values ($1, $2, false, 502, 120)`, check, w.now.Add(-10*time.Minute))
	_, _ = w.pool.Exec(ctx, `insert into uptime_incidents (id, check_id, started_at, ended_at, cause) values ($1, $2, $3, $4, 'it answered 502')`,
		uuid.New(), check, w.now.Add(-12*time.Minute), w.now.Add(-5*time.Minute))
	out, err := w.ask(w.dev, all, "uptime", map[string]any{"address": "shop.example"})
	if err != nil {
		t.Fatal(err)
	}
	inc := out["incidents"].([]any)
	if len(inc) != 1 || inc[0].(map[string]any)["untrusted_cause"] != "it answered 502" {
		t.Fatalf("uptime = %v", out)
	}
}

func TestBackupStatusCoverage(t *testing.T) {
	w := newWorld(t)
	out, err := w.ask(w.dev, all, "backup_status", map[string]any{"service": w.web.String()})
	if err != nil {
		t.Fatal(err)
	}
	if out["state"] == nil || out["name"] != "a-web" {
		t.Fatalf("backup status = %v", out)
	}
	if _, err := w.ask(w.dev, all, "backup_status", map[string]any{"service": w.other.String()}); !errors.Is(err, projects.ErrNotFound) {
		t.Fatalf("another project's backups = %v", err)
	}
}

// A backup's failure reason is error text from the run: it is cleaned and
// sent as untrusted_reason (mid-review I6).
func TestCoverageAnswerCleansReason(t *testing.T) {
	x := backups.ServiceCoverage{Name: "a-web", State: "late", Reason: "Nothing has been backed up recently. The last try: auth sk_live_SECRET refused"}
	out := investigate.CoverageAnswer(x, func(s string) string { return strings.ReplaceAll(s, "sk_live_SECRET", "[hidden]") })
	if _, ok := out["reason"]; ok {
		t.Fatalf("a plain reason is still sent: %v", out)
	}
	if r := out["untrusted_reason"].(string); strings.Contains(r, "sk_live_SECRET") || !strings.Contains(r, "[hidden]") {
		t.Fatalf("reason = %q", r)
	}
	if out["name"] != "a-web" || out["state"] != "late" {
		t.Fatalf("answer = %v", out)
	}
}

func TestListServersShowsOnlyServersWithVisibleServices(t *testing.T) {
	w := newWorld(t)
	other := uuid.Must(uuid.NewV7())
	_, _ = w.pool.Exec(context.Background(), `insert into servers (id, workspace_id, name) values ($1, $2, 'lonely-01')`, other, w.ws)
	for who, a := range map[string]actions.Actor{"a developer on A": w.dev, "an owner": owner} {
		out, err := w.ask(a, all, "list_servers", map[string]any{})
		if err != nil {
			t.Fatal(err)
		}
		list, _ := out["servers"].([]any)
		if len(list) != 1 {
			t.Fatalf("%s sees %v", who, out)
		}
		s := list[0].(map[string]any)
		if s["name"] != "main-01" || s["services"].(float64) < 1 {
			t.Fatalf("%s: %v", who, s)
		}
	}
}

// backup_status carries the reason of the newest skipped run: it names only apps the reader can see (#1952).
func TestBackupStatusReasonNamesOnlyVisibleApps(t *testing.T) {
	w := newWorld(t)
	ctx := context.Background()
	st, policy := uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into backup_storages (id, workspace_id, name, endpoint, bucket, access_key_id, secret_sealed) values ($1, $2, 'B2', 'e', 'b', 'k', '\x00')`, []any{st, w.ws}},
		{`insert into backup_policies (id, workspace_id, name, every, keep_daily) values ($1, $2, 'Nightly', 'day', 7)`, []any{policy, w.ws}},
		{`insert into backup_policy_storages (policy_id, storage_id) values ($1, $2)`, []any{policy, st}},
		{`insert into service_backup (service_id, policy_id, parts) values ($1, $2, '{settings}')`, []any{w.web, policy}},
		{`insert into backup_runs (id, workspace_id, service_id, storage_id, server_id, part, status, reason, queued_at, finished_at)
			values ($1, $2, $3, $4, $5, 'settings', 'skipped', $6, $7, $7)`, []any{uuid.New(), w.ws, w.web, st, w.server,
			"Skipped: b-web's database base backup had been running on main-01 since 03:00 UTC", w.now.Add(-time.Hour)}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatal(err)
		}
	}
	out, err := w.ask(w.dev, all, "backup_status", map[string]any{"service": w.web.String()})
	if err != nil {
		t.Fatal(err)
	}
	if reason, _ := out["untrusted_reason"].(string); strings.Contains(reason, "b-web") || !strings.Contains(reason, "another app's database base backup") {
		t.Fatalf("a developer limited to A reads %q", reason)
	}
	out, _ = w.ask(owner, all, "backup_status", map[string]any{"service": w.web.String()})
	if reason, _ := out["untrusted_reason"].(string); !strings.Contains(reason, "b-web's database base backup") {
		t.Fatalf("an owner reads %q; the reason stays whole", reason)
	}
}
