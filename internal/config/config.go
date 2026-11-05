// Package config loads the control server settings from environment variables.
package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
)

// Config holds the control server settings.
type Config struct {
	// DatabaseURL is the PostgreSQL connection string (STACKSTEAD_DATABASE_URL, required).
	DatabaseURL string
	// DataDir holds the master key, certificates and downloads (STACKSTEAD_DATA_DIR).
	DataDir string
	// HTTPAddr is where the dashboard and API listen (STACKSTEAD_HTTP_ADDR).
	HTTPAddr string
	// HelperAddr is where helpers connect, with mutual TLS (STACKSTEAD_HELPER_ADDR).
	HelperAddr string
	// PublicURL is the address people use to open the dashboard (STACKSTEAD_PUBLIC_URL, required).
	PublicURL string
	// HelperPublicURL is the address helpers dial (STACKSTEAD_HELPER_PUBLIC_URL).
	HelperPublicURL string
}

// Load reads the configuration from the environment, applying defaults.
func Load() (Config, error) {
	c := Config{
		DatabaseURL:     os.Getenv("STACKSTEAD_DATABASE_URL"),
		DataDir:         envOr("STACKSTEAD_DATA_DIR", "/var/lib/stackstead"),
		HTTPAddr:        envOr("STACKSTEAD_HTTP_ADDR", ":8080"),
		HelperAddr:      envOr("STACKSTEAD_HELPER_ADDR", ":7443"),
		PublicURL:       os.Getenv("STACKSTEAD_PUBLIC_URL"),
		HelperPublicURL: os.Getenv("STACKSTEAD_HELPER_PUBLIC_URL"),
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("STACKSTEAD_DATABASE_URL is not set: point it at the PostgreSQL database for the control server")
	}
	if c.PublicURL == "" {
		return Config{}, fmt.Errorf("STACKSTEAD_PUBLIC_URL is not set: use the address people open in their browser, for example https://control.example.com")
	}
	if c.HelperPublicURL == "" {
		u, err := url.Parse(c.PublicURL)
		if err != nil || u.Hostname() == "" {
			return Config{}, fmt.Errorf("STACKSTEAD_PUBLIC_URL %q is not a valid address", c.PublicURL)
		}
		c.HelperPublicURL = "https://" + net.JoinHostPort(u.Hostname(), portOf(c.HelperAddr))
	}
	return c, nil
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
