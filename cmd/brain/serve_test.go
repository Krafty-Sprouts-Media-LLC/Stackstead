// Tests for brain serve and brain migrate against a real, empty database.
package main

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tlsx"

	"github.com/jackc/pgx/v5"
)

func TestServe_StartsBothListenersAndShutsDown(t *testing.T) {
	cfg := config.Config{
		DatabaseURL: dbtest.URL(t), DataDir: t.TempDir(),
		TLS: tlsx.Off, HTTPAddr: "127.0.0.1:0", HelperAddr: "127.0.0.1:0",
		PublicURL: "http://127.0.0.1", HelperPublicURL: "https://127.0.0.1:7443",
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type addrs struct{ http, helper string }
	ready := make(chan addrs, 1)
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, cfg, serveOptions{Logf: t.Logf, Ready: func(h, hp string) { ready <- addrs{h, hp} }})
	}()
	var a addrs
	select {
	case a = <-ready:
	case err := <-done:
		t.Fatalf("serve stopped before it was ready: %v", err)
	case <-time.After(60 * time.Second):
		t.Fatal("serve did not become ready")
	}

	getOK := func(path string) []byte {
		t.Helper()
		res, err := http.Get("http://" + a.http + path)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = res.Body.Close() }()
		body, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatalf("GET %s = %d %s", path, res.StatusCode, body)
		}
		return body
	}
	getOK("/api/v1/setup/status")
	if !bytes.Contains(getOK("/install.sh"), []byte("STACKSTEAD_URL='http://127.0.0.1'")) {
		t.Fatal("install.sh does not carry the public address")
	}
	if _, err := os.Stat(filepath.Join(cfg.DataDir, "setup-token")); err != nil {
		t.Fatalf("setup token not created: %v", err)
	}
	// The dashboard is mounted at /, but an unknown API path still gets a JSON 404.
	res, err := http.Get("http://" + a.http + "/api/v1/no-such-thing")
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != 404 || !strings.Contains(res.Header.Get("Content-Type"), "json") {
		t.Fatalf("unknown API path = %d %q", res.StatusCode, res.Header.Get("Content-Type"))
	}

	roots := x509.NewCertPool()
	if !roots.AppendCertsFromPEM(getOK("/ca.pem")) {
		t.Fatal("ca.pem is not a certificate")
	}
	conn, err := tls.Dial("tcp", a.helper, &tls.Config{RootCAs: roots, ServerName: "127.0.0.1", MinVersion: tls.VersionTLS13})
	if err != nil {
		t.Fatalf("helper port TLS: %v", err)
	}
	_ = conn.Close()

	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("serve returned %v after shutdown", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("serve did not stop within 10 s")
	}
	if _, err := http.Get("http://" + a.http + "/api/v1/setup/status"); err == nil {
		t.Fatal("dashboard port still answers after shutdown")
	}
}

func TestMigrate_CreatesTables(t *testing.T) {
	url := dbtest.URL(t)
	t.Setenv("STACKSTEAD_DATABASE_URL", url)
	t.Setenv("STACKSTEAD_PUBLIC_URL", "https://control.example.com")
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate"}, &out, &errOut); code != 0 {
		t.Fatalf("migrate = %d, stderr %q", code, errOut.String())
	}
	if !strings.Contains(out.String(), "up to date") {
		t.Fatalf("stdout = %q", out.String())
	}
	c, err := pgx.Connect(context.Background(), url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close(context.Background()) }()
	var n int
	if err := c.QueryRow(context.Background(), "select count(*) from users").Scan(&n); err != nil {
		t.Fatalf("users table missing after migrate: %v", err)
	}
}

func TestServe_MissingConfigExplains(t *testing.T) {
	t.Setenv("STACKSTEAD_DATABASE_URL", "")
	var out, errOut bytes.Buffer
	if code := run([]string{"serve"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "STACKSTEAD_DATABASE_URL") {
		t.Fatalf("serve without config = %d, stderr %q", code, errOut.String())
	}
}

func TestSetupLink_ExplainsThenPrints(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("STACKSTEAD_DATABASE_URL", dbtest.URL(t))
	t.Setenv("STACKSTEAD_PUBLIC_URL", "https://49-12-188-31.sslip.io")
	t.Setenv("STACKSTEAD_DATA_DIR", dir)
	var out, errOut bytes.Buffer
	if code := run([]string{"migrate"}, &out, &errOut); code != 0 {
		t.Fatalf("migrate = %d %s", code, errOut.String())
	}
	out.Reset()
	if code := run([]string{"setup-link"}, &out, &errOut); code != 1 || !strings.Contains(errOut.String(), "has not made its setup link yet") {
		t.Fatalf("before serve = %d, stderr %q", code, errOut.String())
	}
	if _, err := os.Stat(filepath.Join(dir, "setup-token")); !os.IsNotExist(err) {
		t.Fatal("setup-link created the token file")
	}
	if err := os.WriteFile(filepath.Join(dir, "setup-token"), []byte("tok123"), 0o600); err != nil {
		t.Fatal(err)
	}
	if code := run([]string{"setup-link"}, &out, &errOut); code != 0 || out.String() != "https://49-12-188-31.sslip.io/setup?token=tok123\n" {
		t.Fatalf("after = %d %q", code, out.String())
	}
}
