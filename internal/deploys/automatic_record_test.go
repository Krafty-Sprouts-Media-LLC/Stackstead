// Tests that a deploy records which variables Stackstead filled (names
// only, never values), so the next deploy can tell when a part stops
// getting the workspace's mail (#1286 review).
package deploys_test

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestDeployRecordsWhatStacksteadFilled(t *testing.T) {
	f := setup(t)
	h := newHelper()
	e, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		Automatic: func(context.Context, db.Querier, services.Service) (map[string]variables.Automatic, error) {
			return map[string]variables.Automatic{"SMTP_HOST": {Value: "smtp.example.com"}, "SMTP_PASS": {Value: "apps-password", Secret: true},
				"MODE": {Value: "auto"}}, nil
		}})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	// The part's own MODE wins over Stackstead's: not recorded as filled.
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "serviceId": f.web, "name": "MODE", "value": "own"})
	g := f.group(t, nil, f.web)
	f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	var raw []byte
	if err := f.pool.QueryRow(context.Background(), `select snapshot -> $1::text from deployments where service_id = $2 or $2 = any(service_ids)
		order by created_at desc limit 1`, f.web.String(), f.web).Scan(&raw); err != nil {
		t.Fatal(err)
	}
	var snap deploys.ServiceSnapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(snap.Automatic, []string{"SMTP_HOST", "SMTP_PASS", "STACKSTEAD_VERSION"}) {
		t.Fatalf("recorded %v (%s)", snap.Automatic, raw)
	}
	if strings.Contains(string(raw), "apps-password") || strings.Contains(string(raw), "smtp.example.com") {
		t.Fatal("a value was recorded")
	}
}
