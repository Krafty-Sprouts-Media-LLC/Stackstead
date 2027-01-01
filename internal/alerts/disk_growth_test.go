// Tests for naming the app that fills a disk, and a part that writes much
// outside its volumes (#2524).
package alerts_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
)

func TestDiskFillingNamesWhatGrew(t *testing.T) {
	w := newRWorld(t)
	_, env := w.project(t)
	for _, d := range []struct {
		ago   int
		bytes int64
	}{{7, 10 << 30}, {0, 50 << 30}} {
		if _, err := w.pool.Exec(t.Context(), `insert into disk_days (server_id, day, thing, environment_id, bytes) values ($1, $2, 'volume:x', $3, $4)`,
			w.server, w.now.UTC().AddDate(0, 0, -d.ago), env, d.bytes); err != nil {
			t.Fatal(err)
		}
	}
	w.diskDays(t, 663, 684, 705, 726, 747, 768, 789, 810)
	w.step(t)
	if what, _ := w.what(t, alerts.KindDiskFilling); !strings.HasSuffix(what, "(81% now). Shop grew most this week, by 40 GB.") {
		t.Fatalf("what = %q", what)
	}
}

func TestOutsideRule(t *testing.T) {
	w := newRWorld(t)
	measured := func(at time.Time, bytes int64) {
		t.Helper()
		if _, err := w.pool.Exec(t.Context(), `insert into disk_reports (server_id, at, report, tried_at) values ($1, $2, $3, $2)
			on conflict (server_id) do update set at = excluded.at, report = excluded.report`, w.server, at,
			fmt.Sprintf(`{"data":[{"service":%q,"bytes":%d},{"volume":"ss-vol-x","bytes":99999999999}]}`, w.svc, bytes)); err != nil {
			t.Fatal(err)
		}
		w.step(t)
	}
	measured(w.now, 4<<30)
	if w.ever(t, alerts.KindDiskOutside) != 0 {
		t.Fatal("raised at 4 GB")
	}
	measured(w.now, 40<<30)
	if what, sev := w.what(t, alerts.KindDiskOutside); what != "shop-web has written 40 GB on edge-01 outside its volumes." || sev != alerts.Action {
		t.Fatalf("what = %q %s", what, sev)
	}
	// Between the lines it stays; a deploy since the measure replaced the containers.
	measured(w.now, 9<<29)
	if w.open(t, alerts.KindDiskOutside) != 1 {
		t.Fatal("cleared at 4.5 GB")
	}
	if _, err := w.pool.Exec(t.Context(), `insert into deployments (id, workspace_id, environment_id, service_id, trigger, status, finished_at)
		select $1, workspace_id, environment_id, id, 'dashboard', 'succeeded', $3 from services where id = $2`, uuid.New(), w.svc, w.now.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	w.step(t)
	if w.open(t, alerts.KindDiskOutside) != 0 {
		t.Fatal("still open after a deploy")
	}
	// Measured since, and full again.
	measured(w.now.Add(2*time.Minute), 6<<30)
	if w.open(t, alerts.KindDiskOutside) != 1 {
		t.Fatal("not raised again")
	}
}
