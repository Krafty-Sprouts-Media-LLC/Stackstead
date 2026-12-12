// Tests that Add an app offers only the variables a Compose file really
// reads: a $$ and a $${NAME} are text, not references (#1833).
package apps

import "testing"

func TestDollarTextIsNotOfferedAsVariables(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      PASS: \"pa$$word\"\n      ESC: \"$${KEEP}\"\n      REAL: \"${SITE_URL:-x}$$y\"\n",
		"Dockerfile":   dockerfileApp,
	}))
	v := vars(p)
	for _, n := range []string{"word", "KEEP", "y"} {
		if _, ok := v[n]; ok {
			t.Errorf("%s is offered as a variable, but the file only has it as text: %+v", n, v[n])
		}
	}
	if _, ok := v["SITE_URL"]; !ok {
		t.Errorf("SITE_URL, a real reference, is not offered: %v", v)
	}
}
