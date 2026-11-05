// Tests for environment-based configuration loading.
package config

import (
	"strings"
	"testing"
)

func setEnv(t *testing.T, kv map[string]string) {
	t.Helper()
	for _, k := range []string{"STACKSTEAD_DATABASE_URL", "STACKSTEAD_DATA_DIR", "STACKSTEAD_HTTP_ADDR", "STACKSTEAD_HELPER_ADDR", "STACKSTEAD_PUBLIC_URL", "STACKSTEAD_HELPER_PUBLIC_URL"} {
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
	if c.HTTPAddr != ":8080" || c.HelperAddr != ":7443" || c.DataDir != "/var/lib/stackstead" {
		t.Fatalf("defaults = %+v", c)
	}
	if c.HelperPublicURL != "https://control.example.com:7443" {
		t.Fatalf("HelperPublicURL = %q", c.HelperPublicURL)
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
