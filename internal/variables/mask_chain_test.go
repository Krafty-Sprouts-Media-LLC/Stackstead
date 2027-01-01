package variables_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// What is hidden is the text the app really gets: a secret filled in along a
// chain, and one that reads the shared value of its own name.
func TestMaskerFollowsChains(t *testing.T) {
	f := setup(t)
	f.set(t, map[string]any{"name": "REGION", "value": "eu-west"})
	f.set(t, map[string]any{"name": "PREFIX", "value": "${REGION}", "expand": true})
	f.set(t, map[string]any{"name": "ACCESS", "value": "${PREFIX}-abc12345", "expand": true, "secret": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "API_KEY", "value": "shared-plain-998877"})
	f.set(t, map[string]any{"name": "API_KEY", "value": "${API_KEY}", "expand": true, "secret": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "LOOP_A", "value": "${LOOP_B}", "expand": true, "secret": true, "serviceId": f.web})
	f.set(t, map[string]any{"name": "LOOP_B", "value": "x${LOOP_A}", "expand": true, "secret": true, "serviceId": f.web})
	r := f.resolve(t, f.web, variables.Next, nil)
	mask, err := variables.MaskerFor(t.Context(), f.pool, f.box, f.ws, f.web, variables.Next)
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"ACCESS", "API_KEY"} {
		if r.Env[n] == "" || strings.Contains(mask("line "+r.Env[n]), r.Env[n]) {
			t.Errorf("%s = %q is shown", n, r.Env[n])
		}
	}
}
