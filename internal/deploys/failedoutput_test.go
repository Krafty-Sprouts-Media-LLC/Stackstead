// Tests for what a deploy that fails at its health check keeps (#896): the
// failed copy's own last lines, masked, in the deploy log, the reason and
// the part's step; and a build that says it is under way.
package deploys_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestDeploy_FailedHealthCheckKeepsTheCopysOutput(t *testing.T) {
	f := setup(t)
	e, h := newEngine(t, f)
	f.must(t, dev, "variable.set", map[string]any{"environmentId": f.env, "name": "DB_PASSWORD", "value": "pa55-w0rd-xyz", "secret": true})
	h.fail[proto.JobHealth] = "web stopped (exit code 1) before it was ready."
	h.output[proto.JobHealth] = "Error: DATABASE_URL is not set\nconnect ECONNREFUSED 127.0.0.1:6379\nDB_PASSWORD=pa55-w0rd-xyz"
	d := f.deploy(t, e, deploys.Request{ServiceID: &f.web, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if d.Status != deploys.StatusFailed {
		t.Fatalf("status = %s", d.Status)
	}
	for _, where := range []struct{ name, text string }{{"log", d.Log}, {"reason", d.Reason}} {
		if !strings.Contains(where.text, "DATABASE_URL is not set") || !strings.Contains(where.text, "ECONNREFUSED") {
			t.Fatalf("the %s lacks the app's own output: %q", where.name, where.text)
		}
		if strings.Contains(where.text, "pa55-w0rd-xyz") {
			t.Fatalf("the %s has the secret: %q", where.name, where.text)
		}
	}
	if !strings.Contains(d.Reason, "Its last output:") {
		t.Fatalf("reason = %q", d.Reason)
	}
	log, err := deploys.StepLog(context.Background(), f.pool, d.ID, "start:"+f.web.String())
	if err != nil || !strings.Contains(log, "DATABASE_URL is not set") || strings.Contains(log, "pa55-w0rd-xyz") {
		t.Fatalf("the part's step log = %q, %v", log, err)
	}
}
