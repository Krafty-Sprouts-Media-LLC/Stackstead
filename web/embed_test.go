// Tests for the dashboard file handler: single-page fallback, assets, caching,
// and leaving /api paths to the API.
package web

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

var site = fstest.MapFS{
	"index.html":          {Data: []byte("<!doctype html><title>dash</title>")},
	"favicon.svg":         {Data: []byte("<svg/>")},
	"assets/index-abc.js": {Data: []byte("console.log(1)")},
}

func get(t *testing.T, h http.Handler, method, path string) (int, string, http.Header) {
	t.Helper()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
	b, _ := io.ReadAll(rec.Result().Body)
	return rec.Code, string(b), rec.Header()
}

func TestHandler_SPAFallback(t *testing.T) {
	h := handlerFS(site)
	for _, p := range []string{"/", "/servers/x", "/setup?token=abc"} {
		code, body, hdr := get(t, h, "GET", p)
		if code != 200 || !strings.Contains(body, "<title>dash</title>") {
			t.Fatalf("%s = %d %q", p, code, body)
		}
		if hdr.Get("Cache-Control") != "no-cache" {
			t.Fatalf("%s Cache-Control = %q, want no-cache so new releases load", p, hdr.Get("Cache-Control"))
		}
	}
	code, body, hdr := get(t, h, "GET", "/api/nope")
	if code != 404 || strings.Contains(body, "<title>") || !strings.Contains(hdr.Get("Content-Type"), "json") {
		t.Fatalf("/api/nope = %d %q %q: API paths must not get the dashboard", code, body, hdr.Get("Content-Type"))
	}
}

func TestHandler_AssetsCachedAndMissingAssets404(t *testing.T) {
	h := handlerFS(site)
	code, body, hdr := get(t, h, "GET", "/assets/index-abc.js")
	if code != 200 || body != "console.log(1)" || !strings.Contains(hdr.Get("Cache-Control"), "immutable") {
		t.Fatalf("asset = %d %q %q", code, body, hdr.Get("Cache-Control"))
	}
	// A missing file must not turn into index.html: the browser would try to run HTML as a script.
	if code, _, _ := get(t, h, "GET", "/assets/gone-123.js"); code != 404 {
		t.Fatalf("missing asset = %d, want 404", code)
	}
}

func TestHandler_OnlyReads(t *testing.T) {
	if code, _, _ := get(t, handlerFS(site), "POST", "/servers"); code != http.StatusMethodNotAllowed {
		t.Fatalf("POST = %d, want 405", code)
	}
}

func TestHandler_NotBuiltExplains(t *testing.T) {
	code, body, _ := get(t, handlerFS(fstest.MapFS{".keep": {}}), "GET", "/")
	if code != http.StatusServiceUnavailable || !strings.Contains(body, "make build") {
		t.Fatalf("unbuilt = %d %q", code, body)
	}
}

func TestHandler_EmbeddedDistLoads(t *testing.T) {
	if Handler() == nil {
		t.Fatal("no handler for the embedded dashboard")
	}
}

// The dashboard is never shown inside another page, and a well-known address
// it does not have is not answered with a page (#334).
func TestDashboardIsNotFramed(t *testing.T) {
	h := handlerFS(fstest.MapFS{"index.html": {Data: []byte("<html>")}})
	if code, _, hd := get(t, h, "GET", "/connect-ai"); code != 200 || hd.Get("X-Frame-Options") != "DENY" || hd.Get("Content-Security-Policy") != "frame-ancestors 'none'" {
		t.Fatalf("page = %d %v", code, hd)
	}
	if code, _, _ := get(t, h, "GET", "/.well-known/openid-configuration"); code != 404 {
		t.Fatalf("a well-known address it does not have = %d", code)
	}
}
