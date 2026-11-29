// Tests for environment-based configuration loading.
package config

import (
	"net"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tlsx"
)

func setEnv(t *testing.T, kv map[string]string) {
	t.Helper()
	for _, k := range []string{"STACKSTEAD_DATABASE_URL", "STACKSTEAD_DATA_DIR", "STACKSTEAD_HTTP_ADDR", "STACKSTEAD_HELPER_ADDR", "STACKSTEAD_PUBLIC_URL", "STACKSTEAD_HELPER_PUBLIC_URL", "STACKSTEAD_HTTPS_ADDR", "STACKSTEAD_TLS", "STACKSTEAD_ACME_EMAIL", "STACKSTEAD_ACME_STAGING", "STACKSTEAD_PUBLIC_IP", "STACKSTEAD_LOCAL_SERVER_ID", "STACKSTEAD_DEV_SIGNIN"} {
		t.Setenv(k, "")
	}
	for k, v := range kv {
		t.Setenv(k, v)
	}
}

func TestLoad_RequiresDatabaseURL(t *testing.T) {
	setEnv(t, map[string]string{"STACKSTEAD_PUBLIC_URL": "https://control.example.com"})
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "STACKSTEAD_DATABASE_URL") {
		t.Fatalf("err = %v, want mention of STACKSTEAD_DATABASE_URL", err)
	}
}

func TestLoad_RequiresPublicURL(t *testing.T) {
	setEnv(t, map[string]string{"STACKSTEAD_DATABASE_URL": "postgres://x"})
	_, err := Load()
	if err == nil || !strings.Contains(err.Error(), "STACKSTEAD_PUBLIC_URL") {
		t.Fatalf("err = %v, want mention of STACKSTEAD_PUBLIC_URL", err)
	}
}

func TestLoad_Defaults(t *testing.T) {
	setEnv(t, map[string]string{"STACKSTEAD_DATABASE_URL": "postgres://x", "STACKSTEAD_PUBLIC_URL": "https://control.example.com"})
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	// An https address means automatic HTTPS: port 80 answers certificate checks.
	if c.TLS != tlsx.Auto || c.HTTPAddr != ":80" || c.HTTPSAddr != ":443" || c.HelperAddr != ":7443" || c.DataDir != "/var/lib/stackstead" {
		t.Fatalf("defaults = %+v", c)
	}
	if c.HelperPublicURL != "https://control.example.com:7443" {
		t.Fatalf("HelperPublicURL = %q", c.HelperPublicURL)
	}
}

// A helper address set by hand is told apart from the one worked out from the
// public address, because only the second moves with the dashboard (issue 882).
func TestLoad_HelperPublicURLSetByHandIsRemembered(t *testing.T) {
	setEnv(t, map[string]string{"STACKSTEAD_DATABASE_URL": "postgres://x", "STACKSTEAD_PUBLIC_URL": "https://control.example.com"})
	c, err := Load()
	if err != nil || c.HelperPublicURLSet {
		t.Fatalf("worked out from the public address: set = %v, %v", c.HelperPublicURLSet, err)
	}
	setEnv(t, map[string]string{"STACKSTEAD_DATABASE_URL": "postgres://x", "STACKSTEAD_PUBLIC_URL": "https://control.example.com", "STACKSTEAD_HELPER_PUBLIC_URL": "https://helpers.example.net:7443"})
	c, err = Load()
	if err != nil || !c.HelperPublicURLSet || c.HelperPublicURL != "https://helpers.example.net:7443" {
		t.Fatalf("set by hand: %+v, %v", c, err)
	}
}

func TestLoad_HelperPublicURLDropsExistingPort(t *testing.T) {
	setEnv(t, map[string]string{"STACKSTEAD_DATABASE_URL": "postgres://x", "STACKSTEAD_PUBLIC_URL": "http://localhost:8080"})
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.HelperPublicURL != "https://localhost:7443" {
		t.Fatalf("HelperPublicURL = %q", c.HelperPublicURL)
	}
}

func TestLoad_PlainHTTPMeansTLSOffOn8080(t *testing.T) {
	setEnv(t, map[string]string{"STACKSTEAD_DATABASE_URL": "postgres://x", "STACKSTEAD_PUBLIC_URL": "http://localhost:8080"})
	c, err := Load()
	if err != nil || c.TLS != tlsx.Off || c.HTTPAddr != ":8080" {
		t.Fatalf("plain http = %+v, %v", c, err)
	}
}

func TestLoad_TLSSettings(t *testing.T) {
	setEnv(t, map[string]string{
		"STACKSTEAD_DATABASE_URL": "postgres://x", "STACKSTEAD_PUBLIC_URL": "https://49-12-188-31.sslip.io",
		"STACKSTEAD_TLS": "internal", "STACKSTEAD_ACME_EMAIL": "ops@example.com", "STACKSTEAD_ACME_STAGING": "1",
		"STACKSTEAD_PUBLIC_IP": "49.12.188.31",
	})
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.TLS != tlsx.Internal || c.ACMEEmail != "ops@example.com" || !c.ACMEStaging || !c.PublicIP.Equal(net.ParseIP("49.12.188.31")) {
		t.Fatalf("tls settings = %+v", c)
	}
}

func TestLoad_RejectsBadTLSAndIP(t *testing.T) {
	for k, v := range map[string]string{"STACKSTEAD_TLS": "letsencrypt", "STACKSTEAD_PUBLIC_IP": "not-an-ip"} {
		setEnv(t, map[string]string{"STACKSTEAD_DATABASE_URL": "postgres://x", "STACKSTEAD_PUBLIC_URL": "https://c.example", k: v})
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), k) {
			t.Errorf("%s=%s: err = %v", k, v, err)
		}
	}
}

// Behind the shared proxy the control server listens on this machine only,
// and knows which server is its own machine.
func TestConfig_ProxyModeListensLocally(t *testing.T) {
	setEnv(t, map[string]string{"STACKSTEAD_DATABASE_URL": "postgres://x", "STACKSTEAD_PUBLIC_URL": "https://control.example.com",
		"STACKSTEAD_TLS": "proxy", "STACKSTEAD_LOCAL_SERVER_ID": "0195f4c2-1111-7222-8333-444455556666"})
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.TLS != tlsx.Proxy || c.HTTPAddr != "127.0.0.1:8080" || c.LocalServerID.String() != "0195f4c2-1111-7222-8333-444455556666" || !c.TLS.SecureCookies() {
		t.Fatalf("proxy mode = %+v", c)
	}
	t.Setenv("STACKSTEAD_LOCAL_SERVER_ID", "not-an-id")
	if _, err := Load(); err == nil || !strings.Contains(err.Error(), "STACKSTEAD_LOCAL_SERVER_ID") {
		t.Fatalf("bad id = %v", err)
	}
}

func TestLoad_DevSignInOnlyOnLocalPlainHTTP(t *testing.T) {
	setEnv(t, map[string]string{
		"STACKSTEAD_DATABASE_URL": "postgres://x",
		"STACKSTEAD_PUBLIC_URL":   "http://localhost:8080",
		"STACKSTEAD_HTTP_ADDR":    "127.0.0.1:8080",
		"STACKSTEAD_DEV_SIGNIN":   "1",
	})
	c, err := Load()
	if err != nil || !c.DevSignIn {
		t.Fatalf("local plain HTTP: DevSignIn = %v, err = %v", c.DevSignIn, err)
	}
}

func TestLoad_DevSignInRefusedAnywhereElse(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"a real address":               {"STACKSTEAD_PUBLIC_URL": "https://control.example.com"},
		"HTTPS on localhost":           {"STACKSTEAD_PUBLIC_URL": "https://localhost:8443", "STACKSTEAD_TLS": "internal"},
		"listening on every interface": {"STACKSTEAD_PUBLIC_URL": "http://localhost:8080", "STACKSTEAD_HTTP_ADDR": ":8080"},
	} {
		env["STACKSTEAD_DATABASE_URL"] = "postgres://x"
		env["STACKSTEAD_DEV_SIGNIN"] = "1"
		setEnv(t, env)
		if _, err := Load(); err == nil || !strings.Contains(err.Error(), "STACKSTEAD_DEV_SIGNIN") {
			t.Fatalf("%s: err = %v, want a refusal naming STACKSTEAD_DEV_SIGNIN", name, err)
		}
	}
}

func TestLoad_DevSeedNeedsTheDevSignIn(t *testing.T) {
	local := map[string]string{
		"STACKSTEAD_DATABASE_URL": "postgres://x",
		"STACKSTEAD_PUBLIC_URL":   "http://localhost:8080",
		"STACKSTEAD_HTTP_ADDR":    "127.0.0.1:8080",
		"STACKSTEAD_DEV_SEED":     "1",
	}
	// Alone, the seed switch does nothing: nothing seeds a real installation.
	setEnv(t, local)
	if c, err := Load(); err != nil || c.DevSeed {
		t.Fatalf("seed without the dev sign-in: DevSeed = %v, err = %v", c.DevSeed, err)
	}
	local["STACKSTEAD_DEV_SIGNIN"] = "1"
	setEnv(t, local)
	if c, err := Load(); err != nil || !c.DevSeed {
		t.Fatalf("seed on local plain HTTP: DevSeed = %v, err = %v", c.DevSeed, err)
	}
}
