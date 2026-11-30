// Tests for DNS-01 certificates and the workspace app domain, with a fake
// issuer and a fake Cloudflare.
package domains_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"math/big"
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
	// lasts is how long the certificates it hands out last (90 days by default).
	lasts time.Duration
}

func (f *fakeIssuer) Obtain(_ context.Context, _ uuid.UUID, token string, hosts []string) ([]byte, []byte, time.Time, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, hosts)
	lasts := f.lasts
	if lasts == 0 {
		lasts = 90 * 24 * time.Hour
	}
	return []byte("CERT for " + strings.Join(hosts, ",")), []byte("KEY"), time.Now().Add(lasts), nil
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

// selfSigned is a PEM certificate that expires at notAfter.
func selfSigned(t *testing.T, notAfter time.Time) []byte {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	tpl := &x509.Certificate{SerialNumber: big.NewInt(1), NotBefore: time.Now().Add(-time.Hour), NotAfter: notAfter,
		Subject: pkix.Name{CommonName: "shop.example.com"}}
	der, err := x509.CreateCertificate(rand.Reader, tpl, tpl, &key.PublicKey, key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
}

// #556: a stored certificate near expiry is renewed; one far from it is not.
func TestRenewDue(t *testing.T) {
	now := time.Now()
	if !domains.RenewDue(selfSigned(t, now.Add(10*24*time.Hour)), now) {
		t.Fatal("a certificate with 10 days left is not due")
	}
	if domains.RenewDue(selfSigned(t, now.Add(60*24*time.Hour)), now) {
		t.Fatal("a certificate with 60 days left is due")
	}
	if !domains.RenewDue([]byte("not a certificate"), now) {
		t.Fatal("an unreadable certificate is not due")
	}
}

// #556: a "renewal" that hands back a certificate still near expiry is a
// failure, kept to be shown, never stored as if it were renewed.
func TestCerts_NotRenewedIsAFailure(t *testing.T) {
	f, certs, iss := setupCerts(t)
	ctx := context.Background()
	iss.lasts = 5 * 24 * time.Hour
	err := certs.Obtain(ctx, f.ws, []string{"stale.example.com"})
	if err == nil || !strings.Contains(err.Error(), "not renewed") {
		t.Fatalf("Obtain = %v, want a not-renewed error", err)
	}
	var lastErr *string
	var sealed []byte
	if err := f.pool.QueryRow(ctx, `select last_error, cert_sealed from certificates where workspace_id = $1 and hosts = $2`,
		f.ws, []string{"stale.example.com"}).Scan(&lastErr, &sealed); err != nil {
		t.Fatal(err)
	}
	if lastErr == nil || !strings.Contains(*lastErr, "not renewed") || len(sealed) != 0 {
		t.Fatalf("last_error = %v, cert stored = %v", lastErr, len(sealed) > 0)
	}
}

// #561: a certificate whose last try failed waits 6 hours before the next.
func TestCerts_DueWaitsAfterFailure(t *testing.T) {
	f, certs, _ := setupCerts(t)
	ctx := context.Background()
	if _, err := f.pool.Exec(ctx, `insert into certificates (id, workspace_id, hosts, not_after, last_error, updated_at)
		values ($1, $2, $3, now() + interval '5 days', 'CAA forbids it', now())`,
		uuid.Must(uuid.NewV7()), f.ws, []string{"failing.example.com"}); err != nil {
		t.Fatal(err)
	}
	has := func() bool {
		list, err := certs.Due(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range list {
			if d.Hosts[0] == "failing.example.com" {
				return true
			}
		}
		return false
	}
	if has() {
		t.Fatal("a certificate that just failed is due again at once")
	}
	if _, err := f.pool.Exec(ctx, `update certificates set updated_at = now() - interval '7 hours' where hosts = $1`,
		[]string{"failing.example.com"}); err != nil {
		t.Fatal(err)
	}
	if !has() {
		t.Fatal("a certificate that failed 7 hours ago and expires in 5 days is not due")
	}
}
