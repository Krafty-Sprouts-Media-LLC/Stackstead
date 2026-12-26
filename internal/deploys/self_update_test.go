// #2473: the deploy token of a part that updates its app reaches that part
// alone, with a deploy, and is hidden wherever its environment's secrets are.
package deploys_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/selfupdate"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestSelfUpdateTokenGoesToItsPartWithADeploy(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	h := newHelper()
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	job := f.worker(t)
	g := f.group(t, nil, f.web, job)
	deploy := func(tag string, staged bool) {
		t.Helper()
		f.deploy(t, e, deploys.Request{GroupID: &g, Tag: tag, Trigger: deploys.TriggerDashboard, IncludeStaged: staged})
	}
	has := func() string {
		t.Helper()
		web, ok := desiredHas(h.lastDesired(), f.web)
		if !ok {
			t.Fatal("web is not running")
		}
		return web.Env["UPDATE_TOKEN"]
	}
	set := func(u *services.SelfUpdate) {
		t.Helper()
		b, _ := json.Marshal(u)
		if _, err := f.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{selfUpdate}', $2) where id = $1`, f.web, b); err != nil {
			t.Fatal(err)
		}
	}
	deploy("v1", true)
	set(&services.SelfUpdate{Variable: "UPDATE_TOKEN", Key: "k1"})
	want := selfupdate.Token(f.box, f.web, "k1")

	// Staged, it waits as any setting does; a deploy of a tag alone leaves it.
	list, err := deploys.Pending(ctx, f.pool, f.box, f.ws, f.env)
	if err != nil || len(list) != 1 || list[0].Target != "selfUpdate" || list[0].After != "UPDATE_TOKEN" {
		t.Fatalf("pending = %+v %v", list, err)
	}
	deploy("v2", false)
	if got := has(); got != "" {
		t.Fatalf("a deploy without the staged changes gave it %q", got)
	}
	deploy("v3", true)
	if got := has(); got != want {
		t.Fatalf("web got %q, want its token", got)
	}
	worker, _ := desiredHas(h.lastDesired(), job)
	for n, v := range worker.Env {
		if strings.Contains(v, want) {
			t.Fatalf("the worker got web's token, in %s", n)
		}
	}
	// What the parts print never shows it.
	clean, err := variables.CleanerFor(ctx, f.pool, f.box, f.ws, job)
	if err != nil || strings.Contains(clean("using "+want), want) {
		t.Fatalf("the token shows in a log: %v", err)
	}
	// Switched off, the part runs on as it is until its next deploy.
	if _, err := f.pool.Exec(ctx, `update services set settings = settings - 'selfUpdate' where id = $1`, f.web); err != nil {
		t.Fatal(err)
	}
	deploy("v4", true)
	if got := has(); got != "" {
		t.Fatalf("switched off, web still got %q", got)
	}
}
