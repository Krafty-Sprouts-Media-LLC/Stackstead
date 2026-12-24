package agent

import (
	"errors"
	"strings"
	"testing"
	"time"
)

// Lines as certmagic writes them (async.go, config.go), #2224.
const (
	leLimited = `{"level":"error","ts":1,"logger":"tls.obtain","msg":"could not get certificate from issuer","identifier":"shop.example.com","issuer":"acme-v02.api.letsencrypt.org-directory","error":"HTTP 429 urn:ietf:params:acme:error:rateLimited - too many failed authorizations (5) for \"shop.example.com\" in the last 1h0m0s"}`
	zeroNo    = `{"level":"error","ts":1,"logger":"tls.obtain","msg":"could not get certificate from issuer","identifier":"shop.example.com","issuer":"acme.zerossl.com-v2-DV90","error":"account pre-registration callback: no email"}`
	obtained  = `{"level":"info","ts":1,"logger":"tls.obtain","msg":"certificate obtained successfully","identifier":"shop.example.com","issuer":"acme-v02.api.letsencrypt.org-directory"}`
)

func TestCertificateReasonIsTheIssuersOwn(t *testing.T) {
	p := &Proxy{}
	none := errors.New("remote error: tls: internal error")
	now := time.Date(2026, 12, 24, 17, 0, 0, 0, time.UTC)
	hear := func(line string) {
		t.Helper()
		host, issuer, why, ok := CertLine(line)
		if !ok {
			t.Fatalf("not read: %s", line)
		}
		p.CertSaid(host, issuer, why)
	}

	if got := p.whyNoCert("shop.example.com", none, now); got != "" {
		t.Errorf("just added: %q, want nothing: it is being issued", got)
	}
	if got := p.whyNoCert("shop.example.com", none, now.Add(time.Hour)); !strings.Contains(got, "over 30 minutes") {
		t.Errorf("an hour with no reason: %q", got)
	}
	hear(leLimited)
	hear(zeroNo) // asked after, and never hides the first one's reason
	want := `Let's Encrypt refused it: too many failed authorizations (5) for "shop.example.com" in the last 1h0m0s`
	if got := p.whyNoCert("shop.example.com", none, now); got != want {
		t.Errorf("refused: %q, want %q", got, want)
	}
	if got := p.whyNoCert("shop.example.com", errors.New("connection refused"), now); got != "connection refused" {
		t.Errorf("the proxy not answering: %q, want its own error", got)
	}
	hear(`{"level":"error","ts":1,"logger":"tls.obtain","msg":"will retry","error":"[shop.example.com] Obtain: saving assets: write /data/caddy/x: no space left on device","attempt":1,"retrying_in":60}`)
	if got := p.whyNoCert("shop.example.com", none, now); !strings.HasPrefix(got, "It was issued, but the server could not save it: ") || !strings.HasSuffix(got, "no space left on device") {
		t.Errorf("not saved: %q", got)
	}
	hear(obtained)
	if got := p.whyNoCert("shop.example.com", none, now); got != "" {
		t.Errorf("after one was issued: %q, want nothing", got)
	}
	for _, other := range []string{`{"level":"info","logger":"tls.obtain","msg":"acquiring lock","identifier":"shop.example.com"}`, `{"level":"error","logger":"http.log.error","msg":"\"tls.x"}`, "not json"} {
		if _, _, _, ok := CertLine(other); ok {
			t.Errorf("read as a certificate line: %s", other)
		}
	}
}
