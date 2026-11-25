// Tests for DNS-01 certificates and the workspace app domain, with a fake
// issuer and a fake Cloudflare.
package domains_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeIssuer hands out a made-up certificate and remembers what it was asked.
type fakeIssuer struct {
	mu    sync.Mutex
	asked [][]string
}

func (f *fakeIssuer) Obtain(_ context.Context, token string, hosts []string) ([]byte, []byte, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, hosts)
	return []byte("CERT for " + strings.Join(hosts, ",")), []byte("KEY"), time.Now().Add(90 * 24 * time.Hour), nil
}

// cloudflareOK is a Cloudflare that accepts everything, with zone example.com.
func cloudflareOK(t *testing.T) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var result any = map[string]any{"status": "active", "id": "r1"}
		switch {
		case r.URL.Path == "/zones":
			result = []map[string]any{{"id": "z1", "name": "example.com"}}
		case r.Method == http.MethodGet && strings.HasSuffix(r.URL.Path, "/dns_records"):
			result = []any{}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": result})
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func setupCerts(t *testing.T) (*fixture, *domains.Certs, *fakeIssuer) {
	t.Helper()
	f := setup(t)
	box, _ := secrets.LoadOrCreateKey(filepath.Join(t.TempDir(), "k2"))
	cf := cloudflareOK(t)
	iss := &fakeIssuer{}
	certs := &domains.Certs{Pool: f.pool, Box: box, Issuer: iss, CloudflareURL: cf,
		Push: func(ctx context.Context, server uuid.UUID) { _ = f.eng.PushDesired(ctx, server, nil) }}
	integrations.RegisterActions(f.reg, box, integrations.Options{Registry: registry.Client{Insecure: true, AllowPrivate: true}, CloudflareURL: cf})
	f.reg2(t, certs, box)
	f.must(t, admin, "integration.cloudflare.add", map[string]any{"name": "main", "token": "cf-token"})
	return f, certs, iss
}

func TestCerts_IssuedViaDNS01AndPushed(t *testing.T) {
	f, certs, iss := setupCerts(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	waitFor(t, func() bool {
		bundles, _ := certs.Bundles(ctx, f.pool, f.srv)
		return len(bundles) == 1
	})
	bundles, _ := certs.Bundles(ctx, f.pool, f.srv)
	if string(bundles[0].CertPEM) != "CERT for shop.example.com" || bundles[0].Hosts[0] != "shop.example.com" {
		t.Fatalf("bundle = %+v", bundles[0])
	}
	if len(iss.asked) != 1 {
		t.Fatalf("issuer asked %v", iss.asked)
	}
	var sealed []byte
	_ = f.pool.QueryRow(ctx, `select key_sealed from certificates where workspace_id = $1`, f.ws).Scan(&sealed)
	if len(sealed) == 0 || strings.Contains(string(sealed), "KEY") {
		t.Fatal("the private key is not sealed")
	}
	// The certificate reaches the server's proxy with the next desired state.
	waitFor(t, func() bool {
		f.hub.mu.Lock()
		defer f.hub.mu.Unlock()
		d := f.hub.desired[len(f.hub.desired)-1]
		return len(d.Proxy.Certs) == 1
	})
}

func TestWildcard_NewServicesUseIt(t *testing.T) {
	f, certs, iss := setupCerts(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	s, _ := services.Get(ctx, f.pool, admin, f.ws, f.web)
	if got := domains.Temporary(ctx, f.pool, s); got != "web.apps.example.com" {
		t.Fatalf("temporary address = %q", got)
	}
	waitFor(t, func() bool {
		iss.mu.Lock()
		defer iss.mu.Unlock()
		return len(iss.asked) == 1 && iss.asked[0][0] == "*.apps.example.com"
	})
	waitFor(t, func() bool { b, _ := certs.Bundles(ctx, f.pool, f.srv); return len(b) == 1 })
	if _, err := f.exec(admin, "workspace.set_app_domain", map[string]any{"domain": "apps.other.net"}); err == nil || !strings.Contains(err.Error(), "Cloudflare") {
		t.Fatalf("an app domain outside the connected zones = %v", err)
	}
	_ = proto.CertBundle{}
}

func waitFor(t *testing.T, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatal("condition not met within 5 s")
		}
		time.Sleep(20 * time.Millisecond)
	}
}
