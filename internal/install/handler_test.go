// Tests for the install routes: the rendered script, the CA certificate and
// the helper downloads.
package install_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/install"
)

type fakeCA []byte

func (f fakeCA) CertPEM() []byte { return f }

func get(t *testing.T, h http.Handler, path string) (int, string, http.Header) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(body), rec.Header()
}

func TestInstallScript_RefusesUnsupportedOSMessage(t *testing.T) {
	h := install.Handler("https://control.example.com", t.TempDir(), fakeCA("pem"))
	code, body, _ := get(t, h, "/install.sh")
	if code != http.StatusOK {
		t.Fatalf("status = %d", code)
	}
	for _, want := range []string{
		"#!/bin/sh",
		"set -eu",
		"Supported: Ubuntu 26.04 or 24.04, Debian 13 or 12.",
		"STACKSTEAD_URL='https://control.example.com'",
		"--ca-file",
		"systemctl enable --now stackstead-agent",
		"Connected. This server now appears in your dashboard.",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("script is missing %q", want)
		}
	}
	for _, bad := range []string{"--no-verify", "curl -k", "--insecure", "{{"} {
		if strings.Contains(body, bad) {
			t.Errorf("script contains %q", bad)
		}
	}
}

// The public address goes into a single-quoted shell string; a quote in it
// must not end the string and run as a command.
func TestInstallScript_QuotesPublicURL(t *testing.T) {
	h := install.Handler("https://x.example/'; rm -rf / #", t.TempDir(), fakeCA("pem"))
	_, body, _ := get(t, h, "/install.sh")
	if !strings.Contains(body, `STACKSTEAD_URL='https://x.example/'\''; rm -rf / #'`) {
		t.Fatalf("public address not quoted safely:\n%s", body)
	}
}

func TestCAPEM_Served(t *testing.T) {
	h := install.Handler("https://c.example", t.TempDir(), fakeCA("-----BEGIN CERTIFICATE-----"))
	code, body, hdr := get(t, h, "/ca.pem")
	if code != http.StatusOK || body != "-----BEGIN CERTIFICATE-----" || !strings.Contains(hdr.Get("Content-Type"), "pem") {
		t.Fatalf("ca.pem = %d %q %q", code, body, hdr.Get("Content-Type"))
	}
}

func TestDownloads_UnknownArch404(t *testing.T) {
	h := install.Handler("https://c.example", t.TempDir(), fakeCA("pem"))
	for _, arch := range []string{"386", "amd64%2F..%2Fmaster.key"} {
		code, body, _ := get(t, h, "/downloads/agent/linux/"+arch)
		if code != http.StatusNotFound || !strings.Contains(body, "amd64 and arm64") {
			t.Errorf("%s: %d %q", arch, code, body)
		}
	}
}

func TestDownloads_MissingBuild404(t *testing.T) {
	h := install.Handler("https://c.example", t.TempDir(), fakeCA("pem"))
	code, body, _ := get(t, h, "/downloads/agent/linux/arm64")
	if code != http.StatusNotFound || !strings.Contains(body, "has not been built") {
		t.Fatalf("missing build = %d %q", code, body)
	}
}

func TestDownloads_ServesBuiltHelper(t *testing.T) {
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "downloads"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "downloads", "agent-linux-amd64"), []byte("ELF"), 0o644); err != nil {
		t.Fatal(err)
	}
	h := install.Handler("https://c.example", dir, fakeCA("pem"))
	code, body, hdr := get(t, h, "/downloads/agent/linux/amd64")
	if code != http.StatusOK || body != "ELF" || hdr.Get("Content-Type") != "application/octet-stream" {
		t.Fatalf("download = %d %q %q", code, body, hdr.Get("Content-Type"))
	}
}
