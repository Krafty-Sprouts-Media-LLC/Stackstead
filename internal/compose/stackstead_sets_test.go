// Tests that a value referring to a name Stackstead sets (a part's address,
// the panel's address) is not a variable to set, and that the import's
// report says Stackstead sets it (#1688 item 3, #1689).
package compose_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

func reportSays(lines []string, want string) bool {
	return slices.ContainsFunc(lines, func(l string) bool { return strings.Contains(l, want) })
}

func TestPlan_AddressesStacksteadSetsAreNotRequired(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    ports: ["8080:80"]
    environment:
      APP_URL: ${SITE_URL:-${PUBLIC_URL}}
      SELF: ${PUBLIC_URL}
      API: ${STACKSTEAD_URL_API}/v1
      TEME_STACKSTEAD_URL: ${STACKSTEAD_PANEL_URL}
      TYPO: ${STACKSTEAD_URL_NOPE}
      KEY: ${APP_KEY:?set it}
  api:
    image: nginx:1.29
    ports: ["8081:80"]
`), nil)
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not imported")
	}
	for _, n := range []string{"PUBLIC_URL", "STACKSTEAD_URL_API", "STACKSTEAD_PANEL_URL", "SITE_URL"} {
		if slices.Contains(web.Settings.RequiredVars, n) {
			t.Errorf("required = %v, want no %s", web.Settings.RequiredVars, n)
		}
	}
	for _, n := range []string{"APP_KEY", "STACKSTEAD_URL_NOPE"} {
		if !slices.Contains(web.Settings.RequiredVars, n) {
			t.Errorf("required = %v, want %s", web.Settings.RequiredVars, n)
		}
	}
	var lines []string
	for _, l := range p.Report {
		lines = append(lines, l.Text)
	}
	for _, want := range []string{
		"web: SELF gets its value from PUBLIC_URL, which Stackstead sets: web's address.",
		"web: APP_URL gets its value from SITE_URL, which you set in Stackstead, and PUBLIC_URL, which Stackstead sets: web's address.",
		"web: API gets its value from STACKSTEAD_URL_API, which Stackstead sets: api's address.",
		"web: TEME_STACKSTEAD_URL gets its value from STACKSTEAD_PANEL_URL, which Stackstead sets: the panel's address.",
		"web: TYPO gets its value from STACKSTEAD_URL_NOPE, which you set in Stackstead.",
		"web: KEY gets its value from APP_KEY, which you set in Stackstead.",
	} {
		if !reportSays(lines, want) {
			t.Errorf("report lacks %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	for _, v := range web.Vars {
		if v.Name == "APP_URL" && (!v.Expand || v.Value != "${SITE_URL:-${PUBLIC_URL}}") {
			t.Errorf("APP_URL = %+v, want kept as written, filled in at deploy", v)
		}
	}
}

// Review of #1688: STACKSTEAD_URL_<PART> is Stackstead's only for a part with
// an address of its own. A part with no port, a scheduled one and a database
// get none, so those stay variables to set, as before. A part with no port
// reads PUBLIC_URL as its app's address. A bare $NAME is read as Compose does
// (#1691), so $PUBLIC_URL is the part's address like ${PUBLIC_URL}.
func TestPlan_OnlyAddressedPartsHaveAnAddress(t *testing.T) {
	p := plan(t, []byte(`services:
  web:
    image: nginx:1.29
    ports: ["8080:80"]
    environment:
      WK: ${STACKSTEAD_URL_WORKER}
      DBU: ${STACKSTEAD_URL_DB}
      JOB: ${STACKSTEAD_URL_NIGHTLY}
      BARE: $PUBLIC_URL
  worker:
    image: nginx:1.29
    environment:
      LINKS: ${PUBLIC_URL}/l
  nightly:
    image: nginx:1.29
    ports: ["8082:80"]
    x-stackstead:
      schedule: "0 3 * * *"
  db:
    image: postgres:18
`), nil)
	web := svc(p, "web")
	if web == nil {
		t.Fatal("web not imported")
	}
	for _, n := range []string{"STACKSTEAD_URL_WORKER", "STACKSTEAD_URL_DB", "STACKSTEAD_URL_NIGHTLY"} {
		if !slices.Contains(web.Settings.RequiredVars, n) {
			t.Errorf("web required = %v, want %s", web.Settings.RequiredVars, n)
		}
	}
	if w := svc(p, "worker"); w == nil || slices.Contains(w.Settings.RequiredVars, "PUBLIC_URL") {
		t.Errorf("worker = %+v, want PUBLIC_URL not required", w)
	}
	var lines []string
	for _, l := range p.Report {
		lines = append(lines, l.Text)
	}
	for _, want := range []string{
		"web: WK gets its value from STACKSTEAD_URL_WORKER, which you set in Stackstead.",
		"web: DBU gets its value from STACKSTEAD_URL_DB, which you set in Stackstead.",
		"web: JOB gets its value from STACKSTEAD_URL_NIGHTLY, which you set in Stackstead.",
		"web: BARE gets its value from PUBLIC_URL, which Stackstead sets: web's address.",
		"worker: LINKS gets its value from PUBLIC_URL, which Stackstead sets: its app's address.",
	} {
		if !reportSays(lines, want) {
			t.Errorf("report lacks %q:\n%s", want, strings.Join(lines, "\n"))
		}
	}
	for _, l := range lines {
		if strings.Contains(l, "\x00") {
			t.Errorf("an unfinished line: %q", l)
		}
	}
}

// A part only in a profile keeps its "If ... is kept:" words on a line
// about a reference.
func TestPlan_ReferenceLineOfAProfiledPart(t *testing.T) {
	p, err := compose.PlanWith(context.Background(), []byte(`services:
  web:
    image: nginx:1.29
    ports: ["8080:80"]
  tools:
    image: nginx:1.29
    profiles: ["tools"]
    environment:
      U: ${PUBLIC_URL}
`), nil, compose.Options{KeepProfiled: true})
	if err != nil {
		t.Fatal(err)
	}
	want := "If tools is kept: tools: U gets its value from PUBLIC_URL, which Stackstead sets: its app's address."
	if !strings.Contains(report(p), want) {
		t.Fatalf("report lacks %q:\n%s", want, report(p))
	}
}
