// Tests that a part's Variables list the panel's address as set by
// Stackstead, from the same engine a deploy reads it from (#1689).
package api_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

func TestServiceVariablesListThePanelAddress(t *testing.T) {
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		eng, err := deploys.NewEngine(context.Background(), deploys.EngineDeps{Pool: d.Pool, Box: d.Box,
			PanelURL: func() string { return "https://panel.example.com" }})
		if err != nil {
			t.Fatal(err)
		}
		d.Automatic = eng.Automatic
	})
	c, ws := e.admin()
	_, _, web, _ := e.project(t, c, ws)
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+web+"/variables", nil)
	got := toJSON(out)
	if code != 200 || !strings.Contains(got, `"name":"STACKSTEAD_PANEL_URL"`) || !strings.Contains(got, `"source":"automatic"`) ||
		!strings.Contains(got, "https://panel.example.com") {
		t.Fatalf("variables = %d %s", code, got)
	}
}
