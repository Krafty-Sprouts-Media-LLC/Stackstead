// Tests that the import counts an address as set by Stackstead only when
// something will set it (#1698): a part only in a profile, a file with no
// part on the web, and parts the Dokploy importer renames.
package compose_test

import (
	"context"
	"slices"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

func reportLines(p compose.ImportPlan) []string {
	var lines []string
	for _, l := range p.Report {
		lines = append(lines, l.Text)
	}
	return lines
}

// A profiled part's address is set only if the part is kept: the plan says
// so, and names it for the part that refers to it.
func TestPlan_ProfiledAddressIfKept(t *testing.T) {
	p, err := compose.PlanWith(context.Background(), []byte(`services:
  web:
    image: nginx:1.29
    ports: ["8080:80"]
    environment:
      T: ${STACKSTEAD_URL_TOOLS}
  tools:
    image: nginx:1.29
    ports: ["8081:80"]
    profiles: [tools]
`), nil, compose.Options{KeepProfiled: true})
	if err != nil {
		t.Fatal(err)
	}
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not planned")
	}
	if slices.Contains(web.Settings.RequiredVars, "STACKSTEAD_URL_TOOLS") {
		t.Fatalf("required = %v: tools may be kept", web.Settings.RequiredVars)
	}
	if web.AddressIfKept["STACKSTEAD_URL_TOOLS"] != "tools" {
		t.Fatalf("address if kept = %v, want STACKSTEAD_URL_TOOLS by tools", web.AddressIfKept)
	}
	want := "web: T gets its value from STACKSTEAD_URL_TOOLS, which Stackstead sets if tools is kept: tools's address."
	if !reportSays(reportLines(p), want) {
		t.Fatalf("report %q, want %q", reportLines(p), want)
	}
}

// With no part on the web, PUBLIC_URL is no one's address: it is asked for.
func TestPlan_PublicURLWithNoAddressedPart(t *testing.T) {
	p := plan(t, []byte(`services:
  worker:
    image: busybox:1.37
    environment:
      U: ${PUBLIC_URL}
`), nil)
	w := svc(p, "worker")
	if w == nil {
		t.Fatal("worker not planned")
	}
	if !slices.Contains(w.Settings.RequiredVars, "PUBLIC_URL") {
		t.Fatalf("required = %v, want PUBLIC_URL", w.Settings.RequiredVars)
	}
	if want := "worker: U gets its value from PUBLIC_URL, which you set in Stackstead."; !reportSays(reportLines(p), want) {
		t.Fatalf("report %q, want %q", reportLines(p), want)
	}
}

// Parts renamed after planning (the Dokploy importer's <stack>-<part>) are
// read by their new names: STACKSTEAD_URL_WEB is then no one's address.
func TestPlan_RenamedPartsAddresses(t *testing.T) {
	file := []byte(`services:
  web:
    image: nginx:1.29
    ports: ["8080:80"]
  worker:
    image: busybox:1.37
    environment:
      OLD: ${STACKSTEAD_URL_WEB}
      NEW: ${STACKSTEAD_URL_SHOP_WEB}
`)
	p, err := compose.PlanWith(context.Background(), file, nil, compose.Options{Rename: func(n string) string { return "shop-" + n }})
	if err != nil {
		t.Fatal(err)
	}
	w := svc(p, "worker")
	if w == nil {
		t.Fatal("worker not planned")
	}
	if !slices.Contains(w.Settings.RequiredVars, "STACKSTEAD_URL_WEB") || slices.Contains(w.Settings.RequiredVars, "STACKSTEAD_URL_SHOP_WEB") {
		t.Fatalf("required = %v, want STACKSTEAD_URL_WEB and not STACKSTEAD_URL_SHOP_WEB", w.Settings.RequiredVars)
	}
	if want := "worker: NEW gets its value from STACKSTEAD_URL_SHOP_WEB, which Stackstead sets: shop-web's address."; !reportSays(reportLines(p), want) {
		t.Fatalf("report %q, want %q", reportLines(p), want)
	}
}
