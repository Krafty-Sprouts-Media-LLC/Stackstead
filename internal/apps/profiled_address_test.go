package apps

import (
	"slices"
	"testing"
)

// A part referring to the address of a part only in a profile needs it set
// when that part is left out, and not when it is kept (#1698).
func TestProfiledAddressRequiredWhenLeftOut(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    image: ghcr.io/acme/web:1\n    ports: ['8080:8080']\n    environment:\n      T: ${STACKSTEAD_URL_TOOLS}\n  tools:\n    image: ghcr.io/acme/tools:1\n    ports: ['8081:8081']\n    profiles: [tools]\n",
	})
	required := func(keep bool) []string {
		p := readRepo(t, r)
		tools := part(t, p, "tools")
		if tools.Kind != KindLeftOut || tools.KeepAs == "" {
			t.Fatalf("tools = %+v, want offered left out", tools)
		}
		var sent []Part
		for _, x := range p.Parts {
			if x.Name == "tools" && keep {
				x.Kind = x.KeepAs
			}
			sent = append(sent, x)
		}
		if err := apply(&p, sent); err != nil {
			t.Fatal(err)
		}
		return partService(part(t, p, "web"), p).Settings.RequiredVars
	}
	if got := required(false); !slices.Contains(got, "STACKSTEAD_URL_TOOLS") {
		t.Fatalf("tools left out: required = %v, want STACKSTEAD_URL_TOOLS", got)
	}
	if got := required(true); slices.Contains(got, "STACKSTEAD_URL_TOOLS") {
		t.Fatalf("tools kept: required = %v, want no STACKSTEAD_URL_TOOLS", got)
	}
}

// A part with no profile, left out by hand, has no address either: a part
// referring to it needs the name set (#1713).
func TestAddressRequiredWhenLeftOutByHand(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    image: ghcr.io/acme/web:1\n    ports: ['8080:8080']\n    environment:\n      T: ${STACKSTEAD_URL_TOOLS}\n  tools:\n    image: ghcr.io/acme/tools:1\n    ports: ['8081:8081']\n",
	})
	required := func(keep bool) []string {
		p := readRepo(t, r)
		var sent []Part
		for _, x := range p.Parts {
			if x.Name == "tools" && !keep {
				x.Kind = KindLeftOut
			}
			sent = append(sent, x)
		}
		if err := apply(&p, sent); err != nil {
			t.Fatal(err)
		}
		return partService(part(t, p, "web"), p).Settings.RequiredVars
	}
	if got := required(false); !slices.Contains(got, "STACKSTEAD_URL_TOOLS") {
		t.Fatalf("tools left out: required = %v, want STACKSTEAD_URL_TOOLS", got)
	}
	if got := required(true); slices.Contains(got, "STACKSTEAD_URL_TOOLS") {
		t.Fatalf("tools kept: required = %v, want no STACKSTEAD_URL_TOOLS", got)
	}
}
