// Tests that a value referring to a name Stackstead sets (a part's address,
// the panel's address) is not a variable to set, and that the import's
// report says Stackstead sets it (#1688 item 3, #1689).
package compose_test

import (
	"slices"
	"strings"
	"testing"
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
