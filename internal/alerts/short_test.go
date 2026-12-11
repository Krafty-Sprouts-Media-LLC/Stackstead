package alerts_test

// Server memory running short (#1619): a server whose real use stays above
// 90% of its memory for 10 minutes says so, and names the parts using the
// most; it clears once use falls back under 85%, so a server hovering at
// 90% does not raise and clear over and over (#1728).

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

// shortWorld is the rules world on a 10 GB server running shop-web,
// shop-worker, shop-db and shop-cache, which use 300, 1200, 900 and 100 MB.
func shortWorld(t *testing.T) *rworld {
	t.Helper()
	w := newRWorld(t)
	ctx := context.Background()
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := w.pool.Exec(ctx, sql, args...); err != nil {
			t.Fatalf("%s: %v", sql, err)
		}
	}
	exec(`update servers set mem_total_bytes = $2 where id = $1`, w.server, int64(10)<<30)
	used := map[uuid.UUID]int64{w.svc: 300 << 20}
	for name, mb := range map[string]int64{"shop-worker": 1200, "shop-db": 900, "shop-cache": 100} {
		id := uuid.New()
		exec(`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, status)
			select $2, workspace_id, environment_id, 'app', $3, 'x', '{}', '{}', 'running' from services where id = $1`, w.svc, id, name)
		used[id] = mb << 20
	}
	// It was fine before the tests start.
	exec(`insert into server_metrics (server_id, at, mem_used_bytes) values ($1, $2, $3)`, w.server, w.now, (int64(10)<<30)*80/100)
	for id, b := range used {
		exec(`insert into container_samples (service_id, server_id, at, mem_bytes) values ($1, $2, $3, $4)`, id, w.server, w.now.Add(-30*time.Second), b)
	}
	return w
}

// minutes ticks n minutes, the server using pct of its memory each one.
func (w *rworld) minutes(t *testing.T, n int, pct int64) {
	t.Helper()
	for range n {
		w.now = w.now.Add(time.Minute)
		if _, err := w.pool.Exec(context.Background(), `insert into server_metrics (server_id, at, mem_used_bytes) values ($1, $2, $3)`,
			w.server, w.now, (int64(10)<<30)*pct/100); err != nil {
			t.Fatal(err)
		}
		w.seen(t)
		w.step(t)
	}
}

func TestShortRaisesAfterTenMinutesAbove90(t *testing.T) {
	w := shortWorld(t)
	w.minutes(t, 10, 92)
	if w.open(t, alerts.KindServerMemoryShort) != 1 {
		t.Fatal("10 minutes at 92% opened nothing")
	}
	var title, what, todo, link, severity string
	if err := w.pool.QueryRow(context.Background(), `select title, what, todo, link, severity from alerts where kind = $1 and state = 'open'`, alerts.KindServerMemoryShort).
		Scan(&title, &what, &todo, &link, &severity); err != nil {
		t.Fatal(err)
	}
	if title != "edge-01's memory is nearly full" ||
		what != "It has used more than 90% of its 10 GB for 10 minutes. Using the most: shop-worker (1.2 GB), shop-db (900 MB), shop-web (300 MB)." ||
		todo != "Move an app to another server, or give edge-01 more memory." ||
		!strings.HasSuffix(link, "/servers/edge-01") || severity != string(alerts.Action) {
		t.Fatalf("words: %q / %q / %q / %q / %q", title, what, todo, link, severity)
	}
}

func TestShortWaitsUnderTenMinutes(t *testing.T) {
	w := shortWorld(t)
	w.minutes(t, 9, 95)
	if w.open(t, alerts.KindServerMemoryShort) != 0 {
		t.Fatal("9 minutes at 95% opened it")
	}
	// A dip under 90% starts the 10 minutes again.
	w.minutes(t, 1, 85)
	w.minutes(t, 9, 95)
	if w.open(t, alerts.KindServerMemoryShort) != 0 {
		t.Fatal("opened 9 minutes after a dip")
	}
}

func TestShortClearsBelow90(t *testing.T) {
	w := shortWorld(t)
	w.minutes(t, 11, 92)
	if w.open(t, alerts.KindServerMemoryShort) != 1 {
		t.Fatal("not raised")
	}
	w.minutes(t, 5, 80)
	if w.open(t, alerts.KindServerMemoryShort) != 0 {
		t.Fatal("still open at 80%")
	}
}

// A server hovering about the line keeps one alert, open, until its use
// falls under 85% (#1728).
func TestShortStaysOpenUntilUnder85(t *testing.T) {
	w := shortWorld(t)
	w.minutes(t, 11, 92)
	w.minutes(t, 3, 88)
	w.minutes(t, 3, 92)
	w.minutes(t, 3, 87)
	if w.open(t, alerts.KindServerMemoryShort) != 1 {
		t.Fatal("cleared above 85%")
	}
	var n int
	if err := w.pool.QueryRow(context.Background(), `select count(*) from alerts where kind = $1`, alerts.KindServerMemoryShort).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("%d alerts, want the one kept open", n)
	}
	w.minutes(t, 1, 84)
	if w.open(t, alerts.KindServerMemoryShort) != 0 {
		t.Fatal("still open at 84%")
	}
}

// Between the lines with no alert open, nothing is raised (#1728).
func TestShortRaisesNothingBetween85And90(t *testing.T) {
	w := shortWorld(t)
	w.minutes(t, 11, 88)
	if w.open(t, alerts.KindServerMemoryShort) != 0 {
		t.Fatal("11 minutes at 88% opened it")
	}
}

func TestShortIsNotServerOOM(t *testing.T) {
	w := shortWorld(t)
	w.minutes(t, 11, 97)
	if w.open(t, alerts.KindServerMemoryShort) != 1 || w.ever(t, alerts.KindServerOOM) != 0 {
		t.Fatalf("short %d, server-oom %d", w.open(t, alerts.KindServerMemoryShort), w.ever(t, alerts.KindServerOOM))
	}
}

// The recovery says the line it clears at (#1728).
func TestShortRecoverySaysUnder85(t *testing.T) {
	_, what, _, _ := alerts.Recovery(alerts.KindServerMemoryShort, "edge-01", 3*time.Hour)
	if !strings.HasPrefix(what, "edge-01's memory is back at or under 85% in use") {
		t.Fatalf("what = %q", what)
	}
}

// #1727: a part of another workspace never shows among the server's top users,
// even with samples recorded against this server.
func TestShortNamesOnlyThisWorkspacesParts(t *testing.T) {
	w := shortWorld(t)
	ctx := context.Background()
	other, oserver, oproj, oenv, osvc := uuid.New(), uuid.New(), uuid.New(), uuid.New(), uuid.New()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`insert into workspaces (id, name) values ($1, 'Other')`, []any{other}},
		{`insert into servers (id, workspace_id, name) values ($1, $2, 'theirs')`, []any{oserver, other}},
		{`insert into projects (id, workspace_id, name) values ($1, $2, 'Theirs')`, []any{oproj, other}},
		{`insert into environments (id, workspace_id, project_id, name, server_id) values ($1, $2, $3, 'production', $4)`, []any{oenv, other, oproj, oserver}},
		{`insert into services (id, workspace_id, environment_id, kind, name, image, settings, live_settings, status) values ($1, $2, $3, 'app', 'their-app', 'x', '{}', '{}', 'running')`, []any{osvc, other, oenv}},
		{`insert into container_samples (service_id, server_id, at, mem_bytes) values ($1, $2, $3, $4)`, []any{osvc, w.server, w.now.Add(-30 * time.Second), int64(5) << 30}},
	} {
		if _, err := w.pool.Exec(ctx, q.sql, q.args...); err != nil {
			t.Fatalf("%s: %v", q.sql, err)
		}
	}
	w.minutes(t, 10, 92)
	var what string
	if err := w.pool.QueryRow(ctx, `select what from alerts where kind = $1 and state = 'open'`, alerts.KindServerMemoryShort).Scan(&what); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(what, "their-app") || !strings.Contains(what, "shop-worker (1.2 GB)") {
		t.Fatalf("what: %q", what)
	}
}
