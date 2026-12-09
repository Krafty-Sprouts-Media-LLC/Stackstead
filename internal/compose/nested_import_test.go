// Tests that a Compose file whose value nests a reference in a default
// deploys as the import read it (#1688), and that a reference to the
// panel's address needs nothing typed (#1689).
package compose_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestImport_NestedDefaultDeploysAsRead(t *testing.T) {
	f := setupDB(t)
	ctx := context.Background()
	f.must(t, dev, "compose.import", map[string]any{"environmentId": f.env, "file": `services:
  web:
    image: nginx:1.29
    ports: ["8080:80"]
    environment:
      APP_URL: ${SITE_URL:-${PUBLIC_URL}}
      TEME_STACKSTEAD_URL: ${STACKSTEAD_PANEL_URL}
`})
	var web uuid.UUID
	if err := f.pool.QueryRow(ctx, `select id from services where environment_id = $1 and name = 'web'`, f.env).Scan(&web); err != nil {
		t.Fatal(err)
	}
	auto := map[string]variables.Automatic{
		"PUBLIC_URL":       {Value: "https://web.203-0-113-7.sslip.io"},
		variables.PanelURL: {Value: "https://panel.example.com"},
	}
	r, err := variables.Resolve(ctx, f.pool, f.box, f.ws, web, auto, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	if r.Env["APP_URL"] != "https://web.203-0-113-7.sslip.io" {
		t.Errorf("APP_URL = %q, want PUBLIC_URL's value", r.Env["APP_URL"])
	}
	if r.Env["TEME_STACKSTEAD_URL"] != "https://panel.example.com" {
		t.Errorf("TEME_STACKSTEAD_URL = %q, want the panel's address", r.Env["TEME_STACKSTEAD_URL"])
	}
	if len(r.Unfilled)+len(r.NoAddress) > 0 {
		t.Errorf("unfilled %v, no address %v; want none", r.Unfilled, r.NoAddress)
	}
	if err := variables.Insert(ctx, f.pool, f.box, f.ws, f.env, &web, "SITE_URL", "https://blog.example.com", variables.Meta{Version: 1}); err != nil {
		t.Fatal(err)
	}
	if r, err = variables.Resolve(ctx, f.pool, f.box, f.ws, web, auto, variables.Next); err != nil {
		t.Fatal(err)
	}
	if r.Env["APP_URL"] != "https://blog.example.com" {
		t.Errorf("APP_URL = %q once SITE_URL is set, want SITE_URL's value", r.Env["APP_URL"])
	}
}
