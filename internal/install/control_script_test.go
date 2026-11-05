// Tests for the control-server installer script: the steps it must take and
// the plain messages it must print. shellcheck runs on it in CI.
package install_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/install"
)

func TestControlScript_PrintsSetupLinkAndSupportedOSCheck(t *testing.T) {
	s := install.ControlScript
	for _, want := range []string{
		"#!/bin/sh",
		"set -eu",
		"Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12.",
		// PostgreSQL 18 from the official repository, own role and database.
		"apt.postgresql.org",
		"postgresql-18",
		"create role stackstead",
		"create database stackstead",
		// Address from the public IP when no domain is given.
		"https://api.ipify.org",
		".sslip.io",
		"/etc/stackstead/brain.env",
		"chmod 600",
		"STACKSTEAD_PUBLIC_IP=",
		"BIN=/usr/local/bin/stackstead-brain",
		"run_brain migrate",
		"stackstead-brain.service",
		"CAP_NET_BIND_SERVICE",
		"LINK=$(run_brain setup-link)",
		"Your control server is ready.",
		"Open this link to create your account (it works once):",
		"Later you can switch to your own domain in Instance, Control server.",
		"port 80 seems blocked",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("install-control.sh is missing %q", want)
		}
	}
	for _, bad := range []string{"curl -k", "--insecure", "--no-verify", "InsecureSkipVerify"} {
		if strings.Contains(s, bad) {
			t.Errorf("install-control.sh contains %q", bad)
		}
	}
}

func TestControlScript_Served(t *testing.T) {
	h := install.Handler("https://c.example", t.TempDir(), fakeCA("pem"))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/install-control.sh", nil))
	body, _ := io.ReadAll(rec.Result().Body)
	if rec.Code != 200 || string(body) != install.ControlScript {
		t.Fatalf("install-control.sh = %d (%d bytes)", rec.Code, len(body))
	}
}
