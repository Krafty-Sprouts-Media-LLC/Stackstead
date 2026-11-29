// Package config loads the control server settings from environment variables.
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tlsx"

	"github.com/google/uuid"
)

// Config holds the control server settings.
type Config struct {
	// DatabaseURL is the PostgreSQL connection string (STACKSTEAD_DATABASE_URL, required).
	DatabaseURL string
	// DataDir holds the master key, certificates and downloads (STACKSTEAD_DATA_DIR).
	DataDir string
	// TLS is how the dashboard is served (STACKSTEAD_TLS: auto, internal, off or proxy).
	// The default follows PublicURL: off for http://, auto for https://.
	TLS tlsx.Mode
	// HTTPAddr serves the dashboard when TLS is off; otherwise it is port 80,
	// for certificate checks and the redirect to HTTPS (STACKSTEAD_HTTP_ADDR).
	HTTPAddr string
	// HTTPSAddr serves the dashboard when TLS is on (STACKSTEAD_HTTPS_ADDR).
	HTTPSAddr string
	// HelperAddr is where helpers connect, with mutual TLS (STACKSTEAD_HELPER_ADDR).
	HelperAddr string
	// PublicURL is the address people use to open the dashboard (STACKSTEAD_PUBLIC_URL, required).
	// It seeds the stored address on first start; later the owner can change it in the dashboard.
	PublicURL string
	// HelperPublicURL is the address helpers dial (STACKSTEAD_HELPER_PUBLIC_URL).
	HelperPublicURL string
	// HelperPublicURLSet is true when STACKSTEAD_HELPER_PUBLIC_URL was set by
	// hand: that address never moves with the dashboard's (issue 882).
	HelperPublicURLSet bool
	// PublicIP is this server's public address, used to check a new domain's DNS (STACKSTEAD_PUBLIC_IP).
	PublicIP net.IP
	// ACMEEmail is the contact for Let's Encrypt expiry notices (STACKSTEAD_ACME_EMAIL, optional).
	ACMEEmail string
	// ACMEStaging uses Let's Encrypt's staging service (STACKSTEAD_ACME_STAGING=1), for testing.
	ACMEStaging bool
	// GitHubURL is GitHub's web address, for GitHub Enterprise (STACKSTEAD_GITHUB_URL, default https://github.com).
	GitHubURL string
	// LocalServerID is the server (in Servers) on the control server's own
	// machine, set when apps run beside it (STACKSTEAD_LOCAL_SERVER_ID).
	LocalServerID uuid.UUID
	// DevSignIn offers "Sign in as <the first instance admin>" without a
	// password (STACKSTEAD_DEV_SIGNIN=1). Local development only: Load refuses
	// it unless the dashboard is plain HTTP on localhost and listens on the
	// loopback address alone. The dev command sets it; nothing else does.
	DevSignIn bool
	// DevSeed loads the sample workspace into an empty installation
	// (STACKSTEAD_DEV_SEED=1; see internal/devseed). It rides on DevSignIn's
	// check, so it is local development only; the dev command sets both.
	DevSeed bool
}

// Load reads the configuration from the environment, applying defaults.
func Load() (Config, error) {
	c := Config{
		DatabaseURL:     os.Getenv("STACKSTEAD_DATABASE_URL"),
		DataDir:         envOr("STACKSTEAD_DATA_DIR", "/var/lib/stackstead"),
		HTTPSAddr:       envOr("STACKSTEAD_HTTPS_ADDR", ":443"),
		HelperAddr:      envOr("STACKSTEAD_HELPER_ADDR", ":7443"),
		PublicURL:       os.Getenv("STACKSTEAD_PUBLIC_URL"),
		HelperPublicURL: os.Getenv("STACKSTEAD_HELPER_PUBLIC_URL"),
		ACMEEmail:       os.Getenv("STACKSTEAD_ACME_EMAIL"),
		ACMEStaging:     os.Getenv("STACKSTEAD_ACME_STAGING") == "1",
		GitHubURL:       envOr("STACKSTEAD_GITHUB_URL", "https://github.com"),
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("STACKSTEAD_DATABASE_URL is not set: point it at the PostgreSQL database for the control server")
	}
	if c.PublicURL == "" {
		return Config{}, fmt.Errorf("STACKSTEAD_PUBLIC_URL is not set: use the address people open in their browser, for example https://control.example.com")
	}
	u, err := url.Parse(c.PublicURL)
	if err != nil || u.Hostname() == "" {
		return Config{}, fmt.Errorf("STACKSTEAD_PUBLIC_URL %q is not a valid address", c.PublicURL)
	}

	mode, err := tlsx.ParseMode(os.Getenv("STACKSTEAD_TLS"))
	if err != nil {
		return Config{}, err
	}
	if mode == "" {
		mode = tlsx.Auto
		if strings.HasPrefix(c.PublicURL, "http://") {
			mode = tlsx.Off
		}
	}
	c.TLS = mode
	defaultHTTP := ":80"
	switch mode {
	case tlsx.Off:
		defaultHTTP = ":8080"
	case tlsx.Proxy:
		defaultHTTP = "127.0.0.1:8080" // only the proxy on this machine reaches it
	}
	c.HTTPAddr = envOr("STACKSTEAD_HTTP_ADDR", defaultHTTP)

	if s := os.Getenv("STACKSTEAD_PUBLIC_IP"); s != "" {
		if c.PublicIP = net.ParseIP(s); c.PublicIP == nil {
			return Config{}, fmt.Errorf("STACKSTEAD_PUBLIC_IP %q is not an IP address", s)
		}
	}
	if s := os.Getenv("STACKSTEAD_LOCAL_SERVER_ID"); s != "" {
		if c.LocalServerID, err = uuid.Parse(s); err != nil {
			return Config{}, fmt.Errorf("STACKSTEAD_LOCAL_SERVER_ID %q is not a server id", s)
		}
	}
	if os.Getenv("STACKSTEAD_DEV_SIGNIN") == "1" {
		if err := devSignInAllowed(c, u); err != nil {
			return Config{}, err
		}
		c.DevSignIn = true
		c.DevSeed = os.Getenv("STACKSTEAD_DEV_SEED") == "1"
	}
	c.HelperPublicURLSet = c.HelperPublicURL != ""
	if c.HelperPublicURL == "" {
		c.HelperPublicURL = "https://" + net.JoinHostPort(u.Hostname(), portOf(c.HelperAddr))
	}
	return c, nil
}

// devSignInAllowed refuses the dev sign-in on anything but this machine:
// plain HTTP, a localhost address, and listening on the loopback address only.
func devSignInAllowed(c Config, u *url.URL) error {
	local := func(h string) bool { return h == "localhost" || net.ParseIP(h).IsLoopback() }
	host, _, err := net.SplitHostPort(c.HTTPAddr)
	if c.TLS != tlsx.Off || u.Scheme != "http" || !local(u.Hostname()) || err != nil || !local(host) {
		return fmt.Errorf("STACKSTEAD_DEV_SIGNIN is for local development only: it needs STACKSTEAD_PUBLIC_URL on http://localhost, STACKSTEAD_TLS off and STACKSTEAD_HTTP_ADDR on 127.0.0.1")
	}
	return nil
}

// portOf returns the port part of a listen address such as ":7443", defaulting to 7443.
func portOf(addr string) string {
	if _, p, err := net.SplitHostPort(addr); err == nil && p != "" {
		return p
	}
	return "7443"
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}
