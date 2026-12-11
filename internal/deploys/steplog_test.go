// Tests that a deploy's own log is stamped in UTC on a control server in another zone (#1792).
package deploys_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

func TestDeployLog_StampedInUTCOnAServerInAnotherZone(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	wat := time.FixedZone("WAT", 3600)
	now := time.Date(2026, 12, 11, 6, 3, 2, 0, wat)
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: newHelper(), Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	id, err := deploys.Create(ctx, f.pool, deploys.Deployment{WorkspaceID: f.ws, EnvironmentID: f.env, ServiceID: &f.web,
		Trigger: deploys.TriggerDashboard, Tag: "v1", StartedBy: "dev@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	d, err := deploys.Get(ctx, f.pool, f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	deploys.LogLine(e, d, "Stopping the old copies of web")
	got, err := deploys.Get(ctx, f.pool, f.ws, id)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got.Log, "05:03:02  Stopping the old copies of web") {
		t.Fatalf("log = %q, want it to start with the UTC time 05:03:02", got.Log)
	}
}
