// Tests for starting a part again with its variables read again (a database
// password change): what runs now runs again with the new address; nothing
// staged is deployed or dropped; no release step; a failure keeps the
// copies that ran and says why.
package deploys_test

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestRestartWithVariables(t *testing.T) {
	f := setup(t)
	user := "shop_web"
	h := newHelper()
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Automatic: func(context.Context, db.Querier, services.Service) (map[string]variables.Automatic, error) {
			return map[string]variables.Automatic{"DATABASE_URL": {Value: "postgresql://" + user + ":pw@db:5432/app", Secret: true}}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	ctx := context.Background()

	// Never deployed: nothing runs, so nothing is done.
	if err := e.RestartWithVariables(ctx, f.ws, f.web, "Started again"); err != nil || len(h.kinds()) != 0 {
		t.Fatalf("never deployed = %v %v", err, h.kinds())
	}

	g := f.group(t, []string{"php", "artisan", "migrate"}, f.web)
	f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "MODE", "value": "staged-only"})
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": f.web, "settings": map[string]any{"replicas": 3}})
	staged := len(f.pending(t))

	user = "shop_web_b"
	steps := len(h.kinds())
	if err := e.RestartWithVariables(ctx, f.ws, f.web, "Started again with shop_web_b, the new database user"); err != nil {
		t.Fatal(err)
	}
	ds := h.lastDesired().Services[0]
	if ds.Env["DATABASE_URL"] != "postgresql://shop_web_b:pw@db:5432/app" || ds.Image != "ghcr.io/org/web:v1" || ds.Env["MODE"] != "" || ds.Replicas != 1 {
		t.Fatalf("started with %s %q MODE %q replicas %d", ds.Image, ds.Env["DATABASE_URL"], ds.Env["MODE"], ds.Replicas)
	}
	if slices.Contains(h.kinds()[steps:], string(proto.JobRelease)) {
		t.Fatalf("the release step ran: %v", h.kinds()[steps:])
	}
	if got := len(f.pending(t)); got != staged {
		t.Fatalf("staged changes %d, want %d kept", got, staged)
	}
	if s := f.svc(t); s.LiveTag != "v1" || s.Settings.Replicas != 3 || s.LiveSettings.Replicas != 1 {
		t.Fatalf("after: live %s, replicas next %d live %d", s.LiveTag, s.Settings.Replicas, s.LiveSettings.Replicas)
	}
	list, _ := deploys.ForService(ctx, f.pool, f.ws, f.web, 1)
	if len(list) != 1 || list[0].Trigger != deploys.TriggerRefresh || list[0].Label != "Started again with shop_web_b, the new database user" {
		t.Fatalf("deployment = %+v", list)
	}

	// A start that fails says why; the copies that ran keep running.
	h.fail[proto.JobHealth] = "web did not answer on port 3000"
	err = e.RestartWithVariables(ctx, f.ws, f.web, "Started again")
	if err == nil || !strings.Contains(err.Error(), "did not answer on port 3000") {
		t.Fatalf("failed start = %v", err)
	}

	// #2295: Retry starts what runs again too; a staged version stays staged.
	f.must(t, dev, "service.update_settings", map[string]any{"serviceId": f.web, "tag": "v2"})
	delete(h.fail, proto.JobHealth)
	list, _ = deploys.ForService(ctx, f.pool, f.ws, f.web, 1)
	f.must(t, dev, "deploy.retry", map[string]any{"deploymentId": list[0].ID})
	wait, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()
	if d, err := e.Wait(wait, list[0].ID); err != nil || d.Status != deploys.StatusSucceeded {
		t.Fatalf("the retry = %s %s (%v)", d.Status, d.Reason, err)
	}
	if s := f.svc(t); s.LiveTag != "v1" || s.Tag != "v2" || s.Settings.Replicas != 3 || s.LiveSettings.Replicas != 1 {
		t.Fatalf("after the retry: live %s, next %s, replicas next %d live %d", s.LiveTag, s.Tag, s.Settings.Replicas, s.LiveSettings.Replicas)
	}
}
