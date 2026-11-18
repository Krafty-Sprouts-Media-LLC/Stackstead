// Tests for the check-in URL jobs call: found by its token, not found
// otherwise, and heard at most once a second.
package api_test

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestCheckinRateLimited(t *testing.T) {
	at := time.Now() // a fixed clock: both calls fall in the same second, however slow the machine
	e := newEnvWith(t, func(d *api.Deps) {
		d.Now = func() time.Time { return at }
		d.Notify = &notify.Deps{Pool: d.Pool}
		d.Alerts = &alerts.Engine{Pool: d.Pool, Notify: d.Notify}
	})
	ctx := context.Background()
	ws := uuid.New()
	token := "abcdefghijklmnopqrstuvwxyz0123456789ABCDEFG"
	_, _ = e.deps.Pool.Exec(ctx, `insert into workspaces (id, name) values ($1, 'W')`, ws)
	if _, err := e.deps.Pool.Exec(ctx, `insert into checkins (id, workspace_id, name, every_minutes, token) values ($1, $2, 'import', 60, $3)`, uuid.New(), ws, token); err != nil {
		t.Fatal(err)
	}
	get := func(path string) int {
		res, err := http.Post(e.srv.URL+path, "text/plain", nil)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = io.Copy(io.Discard, res.Body)
		_ = res.Body.Close()
		return res.StatusCode
	}
	if code := get("/c/" + token); code != 200 {
		t.Fatalf("first call = %d, want 200", code)
	}
	if code := get("/c/" + token + "/fail"); code != 429 {
		t.Fatalf("second call within a second = %d, want 429", code)
	}
	if code := get("/c/not-the-right-token-at-all-but-long-enough"); code != 404 {
		t.Fatalf("wrong token = %d, want 404", code)
	}
	var ok int
	_ = e.deps.Pool.QueryRow(ctx, `select count(*) from checkin_events where ok`).Scan(&ok)
	if ok != 1 {
		t.Fatalf("good calls recorded = %d, want 1", ok)
	}
}
