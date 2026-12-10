// Tests that every app part gets the panel's own address at each deploy, as
// STACKSTEAD_PANEL_URL, following a change of that address, and that a
// database part gets none (#1689).
package deploys_test

import (
	"context"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestDeployGivesAppsThePanelAddress(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	h := newHelper()
	var panel atomic.Value
	panel.Store("https://panel.example.com/")
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		PanelURL: func() string { return panel.Load().(string) }})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	g := f.group(t, nil, f.web)

	f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	web, ok := desiredHas(h.lastDesired(), f.web)
	if !ok || web.Env[variables.PanelURL] != "https://panel.example.com" {
		t.Fatalf("web got STACKSTEAD_PANEL_URL=%q, want the panel's address", web.Env[variables.PanelURL])
	}

	// The panel moves to its own domain: the next deploy carries it.
	panel.Store("https://stackstead.example.org")
	f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if web, _ := desiredHas(h.lastDesired(), f.web); web.Env[variables.PanelURL] != "https://stackstead.example.org" {
		t.Fatalf("after the address changed, web got %q", web.Env[variables.PanelURL])
	}

	// What the Variables list shows is what a deploy sets: the app part has
	// it, a database part has none.
	admin := dev
	s, err := services.Get(ctx, f.pool, admin, f.ws, f.web)
	if err != nil {
		t.Fatal(err)
	}
	auto, err := e.Automatic(ctx, f.pool, s)
	if err != nil || auto[variables.PanelURL].Value != "https://stackstead.example.org" || auto[variables.PanelURL].Secret {
		t.Fatalf("web's automatic = %v %v", auto, err)
	}
	dbID := oldDatabase(t, f, "db", "postgres")
	d, err := services.Get(ctx, f.pool, admin, f.ws, dbID)
	if err != nil {
		t.Fatal(err)
	}
	if auto, err := e.Automatic(ctx, f.pool, d); err != nil || auto[variables.PanelURL].Value != "" {
		t.Fatalf("a database part gets the panel's address: %v %v", auto, err)
	}
}

// Review of #1689: a part deployed before Stackstead gave the panel's
// address (an upgrade to 1.12.3) is not shown as waiting for a deploy for
// that alone; a change of the address it was given is.
func TestPanelAddressAloneIsNotAChangeWaitingAfterAnUpgrade(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	h := newHelper()
	var panel atomic.Value
	panel.Store("") // the version before gave none
	e, err := deploys.NewEngine(ctx, deploys.EngineDeps{Pool: f.pool, Box: f.box, Hub: h,
		PanelURL: func() string { return panel.Load().(string) }})
	if err != nil {
		t.Fatal(err)
	}
	h.eng = e
	e.RegisterActions(f.reg)
	g := f.group(t, nil, f.web)
	f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v1", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	if web, _ := desiredHas(h.lastDesired(), f.web); web.Env[variables.PanelURL] != "" {
		t.Fatalf("with no address, web got %q", web.Env[variables.PanelURL])
	}

	panel.Store("https://panel.example.com")
	if w, err := e.Waiting(ctx, f.ws, f.env); err != nil || len(w) != 0 {
		t.Fatalf("after the upgrade, waiting = %+v %v; want none", w, err)
	}

	f.deploy(t, e, deploys.Request{GroupID: &g, Tag: "v2", Trigger: deploys.TriggerDashboard, IncludeStaged: true})
	panel.Store("https://stackstead.example.org")
	w, err := e.Waiting(ctx, f.ws, f.env)
	if err != nil || len(w) != 1 || !strings.Contains(w[0].Target, variables.PanelURL) {
		t.Fatalf("after the address changed, waiting = %+v %v; want web, naming %s", w, err, variables.PanelURL)
	}
}
