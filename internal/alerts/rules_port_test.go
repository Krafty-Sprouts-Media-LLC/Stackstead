// Tests for Visitors sent to the wrong port (issue 454): a part that listens
// on none of its port is told after a minute, with the port it listens on
// and the fix as its button; it ends once it listens there.
package alerts_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// listens sets the ports the part's running copy listens on.
func (w *rworld) listens(ports ...int) {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.actual[w.server] = proto.Actual{ProxyOK: true, Services: []proto.ActualService{{ID: w.svc.String(),
		Containers: []proto.ContainerState{{Name: "c1", ServiceID: w.svc.String(), State: "running", ListensOn: ports}}}}}
}

func (w *rworld) setPort(t *testing.T, port int) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `update services set live_settings = jsonb_set(live_settings, '{port}', to_jsonb($2::int)) where id = $1`, w.svc, port); err != nil {
		t.Fatal(err)
	}
}

func TestWrongPortAfterAMinuteWithTheFix(t *testing.T) {
	w := newRWorld(t)
	w.setPort(t, 3000)
	w.listens(80)
	w.tick(t, 0)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindWrongPort) != 0 {
		t.Fatal("told before a minute")
	}
	w.tick(t, 31*time.Second)
	if w.open(t, alerts.KindWrongPort) != 1 {
		t.Fatal("no wrong-port alert after a minute")
	}
	var what, severity, strength string
	var action []byte
	_ = w.pool.QueryRow(context.Background(), `select what, severity, cause_strength, cause_action from alerts where kind = $1 and state = 'open'`, alerts.KindWrongPort).Scan(&what, &severity, &strength, &action)
	if what != "shop-web listens on 80; Stackstead sends visitors to 3000." || severity != alerts.Outage || strength != alerts.Known {
		t.Fatalf("alert = %q %s %s", what, severity, strength)
	}
	if !strings.Contains(string(action), "Send visitors to 80") || !strings.Contains(string(action), "port=80") {
		t.Fatalf("fix = %s", action)
	}

	// Fixed: the port in its settings is the one it listens on.
	w.setPort(t, 80)
	w.tick(t, 30*time.Second)
	if w.open(t, alerts.KindWrongPort) != 0 {
		t.Fatal("still open once visitors go to 80")
	}
}

func TestWrongPortNotToldWhileNothingListensOrDuringADeploy(t *testing.T) {
	w := newRWorld(t)
	w.setPort(t, 3000)
	w.listens() // still starting: no port yet
	for range 4 {
		w.tick(t, time.Minute)
	}
	if w.ever(t, alerts.KindWrongPort) != 0 {
		t.Fatal("told while nothing listened")
	}
	w.deploying = true
	w.listens(80)
	for range 4 {
		w.tick(t, time.Minute)
	}
	if w.ever(t, alerts.KindWrongPort) != 0 {
		t.Fatal("told during a deploy")
	}
}

func TestWrongPortPrefers80AmongSeveral(t *testing.T) {
	a := alerts.WrongPortAlert(uuid.New(), uuid.New(), "nginx", 3000, []int{80, 443}, 80, "/p", "/s?port=80")
	if a.What != "nginx listens on 80 and 443; Stackstead sends visitors to 3000." || a.Cause.Action.Label != "Send visitors to 80" {
		t.Fatalf("alert = %q, %q", a.What, a.Cause.Action.Label)
	}
}
