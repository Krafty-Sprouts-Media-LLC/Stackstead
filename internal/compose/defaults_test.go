package compose_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

// #745: ${NAME:-default} is optional and kept as a reference; ${NAME:?message}
// and ${NAME} are required. A reference to its own variable becomes the default.
func TestPlan_DefaultsAreOptional(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    environment:
      MEDIA_STORAGE: ${MEDIA_STORAGE:-server}
      APP_KEY: ${APP_KEY:?set APP_KEY}
      DB_URL: postgres://${DB_HOST}/app
`), nil)
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not imported")
	}
	if !slices.Equal(web.Settings.RequiredVars, []string{"APP_KEY", "DB_HOST"}) {
		t.Fatalf("required = %v, want APP_KEY and DB_HOST only", web.Settings.RequiredVars)
	}
	for _, v := range web.Vars {
		// A reference to itself has nothing to fill in: it is its default (#1086).
		if v.Name == "MEDIA_STORAGE" && (v.Value != "server" || v.Expand) {
			t.Fatalf("MEDIA_STORAGE = %+v, want the plain default", v)
		}
	}
}

// #894: a port written with a variable must not make the whole file
// unreadable; every service stays, and an unreadable port is dropped with a
// note.
func TestPlan_PortsWithVariables(t *testing.T) {
	file, err := os.ReadFile("testdata/ports/telema.yaml")
	if err != nil {
		t.Fatal(err)
	}
	p, err := compose.PlanWith(context.Background(), file, nil, compose.Options{FromRepo: true})
	if err != nil {
		t.Fatalf("the file was refused: %v", err)
	}
	for _, name := range []string{"postgres", "redis", "minio", "worker"} {
		if svc(p, name) == nil {
			t.Errorf("%s was left out of %d services", name, len(p.Services))
		}
	}
	if pg := svc(p, "postgres"); pg != nil && pg.Settings.Port != 5432 {
		t.Errorf("postgres port = %d, want 5432", pg.Settings.Port)
	}
	if w := svc(p, "worker"); w != nil && w.Settings.Port != 4000 {
		t.Errorf("worker port = %d, want 4000 (its host port had no default)", w.Settings.Port)
	}
	var said bool
	for _, l := range p.Report {
		if strings.Contains(l.Text, "ALSO_GONE") {
			said = true
		}
	}
	if !said {
		t.Errorf("the port that could not be read was dropped without a note: %+v", p.Report)
	}
}

// #1086: Telema's BETTER_AUTH_URL: ${BETTER_AUTH_URL:-http://localhost:3000}
// becomes a plain value, with a note because the default is a local address.
func TestPlan_SelfReferenceBecomesPlainValue(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    environment:
      BETTER_AUTH_URL: ${BETTER_AUTH_URL:-http://localhost:3000}
      PEER_URL: ${PEER_URL:-http://peer:3000}
`), nil)
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not imported")
	}
	got := map[string]compose.PlannedVar{}
	for _, v := range web.Vars {
		got[v.Name] = v
	}
	if v := got["BETTER_AUTH_URL"]; v.Value != "http://localhost:3000" || v.Expand {
		t.Fatalf("BETTER_AUTH_URL = %+v, want the plain default", v)
	}
	if v := got["PEER_URL"]; v.Value != "http://peer:3000" || v.Expand {
		t.Fatalf("PEER_URL = %+v", v)
	}
	if slices.Contains(web.Settings.RequiredVars, "BETTER_AUTH_URL") {
		t.Fatalf("a self reference with a default is not required: %v", web.Settings.RequiredVars)
	}
	var noted []string
	for _, n := range p.Report {
		noted = append(noted, n.Text)
	}
	if !strings.Contains(strings.Join(noted, "\n"), "BETTER_AUTH_URL defaults to an address on the same machine") || strings.Contains(strings.Join(noted, "\n"), "PEER_URL defaults") {
		t.Fatalf("notes = %v", noted)
	}
}
