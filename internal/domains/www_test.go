package domains_test

import (
	"context"
	"net"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestSiteTwin(t *testing.T) {
	for host, want := range map[string]string{
		"example.com": "www.example.com", "www.example.com": "example.com", "example.com.ng": "www.example.com.ng",
		"www.example.com.ng": "example.com.ng", "app.example.com": "", "www.app.example.com": "",
	} {
		if got := domains.SiteTwin(host); got != want {
			t.Errorf("%s: %q, want %q", host, got, want)
		}
	}
}

type fixedDNS map[string]string

func (f fixedDNS) LookupHost(_ context.Context, host string) ([]string, error) {
	if ip := f[host]; ip != "" {
		return []string{ip}, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

// #2267: the switch is turned on and off for a domain that is there, and its
// other name redirects at once; a name that is an address of its own is left
// to it, and only admins turn it.
func TestWWWIsTurnedOnForADomainThatIsThere(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	id := f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "example.com"})["id"].(uuid.UUID)
	domain := func() domains.Domain {
		t.Helper()
		own, err := domains.OfService(ctx, f.pool, f.web)
		if err != nil || len(own) == 0 {
			t.Fatalf("domains = %v, %v", own, err)
		}
		return own[0]
	}
	ours := []net.IP{net.ParseIP("203.0.113.7")}
	dns := fixedDNS{"www.example.com": "203.0.113.7"}
	if _, ok := f.routes(t)["www.example.com"]; ok {
		t.Fatal("www is routed before the switch")
	}
	if tw := domains.TwinOf(ctx, f.pool, dns, f.ws, domain(), ours); tw == nil || *tw != (domains.Twin{Host: "www.example.com", Here: true}) {
		t.Fatalf("before: %+v", tw)
	}
	developer := actions.Actor{Kind: actions.ActorPerson, Label: "d@example.com", Role: tenancy.RoleDeveloper}
	if _, err := f.exec(developer, "domain.www", map[string]any{"id": id, "on": true}); err == nil {
		t.Fatal("a developer turned it on")
	}
	f.must(t, admin, "domain.www", map[string]any{"id": id, "on": true})
	if r := f.routes(t)["www.example.com"]; r.RedirectTo != "example.com" {
		t.Fatalf("www route = %+v", r)
	}
	if tw := domains.TwinOf(ctx, f.pool, fixedDNS{}, f.ws, domain(), ours); tw == nil || !tw.On || tw.Here {
		t.Fatalf("on, with no record: %+v", tw)
	}
	f.must(t, admin, "domain.www", map[string]any{"id": id, "on": false})
	if _, ok := f.routes(t)["www.example.com"]; ok {
		t.Fatal("www is still routed after the switch went off")
	}
	// An address of its own does what it says.
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "www.example.com"})
	if _, err := f.exec(admin, "domain.www", map[string]any{"id": id, "on": true}); err == nil {
		t.Fatal("turned on over an address of its own")
	}
	if tw := domains.TwinOf(ctx, f.pool, dns, f.ws, domain(), ours); tw != nil {
		t.Fatalf("a twin that is an address of its own: %+v", tw)
	}
	if _, err := f.exec(admin, "domain.www", map[string]any{"id": uuid.New(), "on": true}); err == nil {
		t.Fatal("a domain that is not there")
	}
}
