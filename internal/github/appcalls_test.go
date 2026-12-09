package github_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

func fakeAPI(t *testing.T, h http.HandlerFunc) *github.Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	return &github.Client{API: srv.URL, HTTP: srv.Client()}
}

// #1657: the app's webhook is read and changed with its JWT; an empty
// secret is never sent, so GitHub keeps the one it has.
func TestHookConfigReadsAndPatches(t *testing.T) {
	var patched map[string]any
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/app/hook/config" || r.Header.Get("Authorization") != "Bearer jwt" {
			http.Error(w, "no", http.StatusNotFound)
			return
		}
		if r.Method == http.MethodPatch {
			_ = json.NewDecoder(r.Body).Decode(&patched)
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write([]byte(`{"url":"https://old.example/hooks/github","content_type":"json","secret":"********"}`))
	})
	h, err := c.HookConfig(context.Background(), "jwt")
	if err != nil || h.URL != "https://old.example/hooks/github" {
		t.Fatalf("read = %+v, %v", h, err)
	}
	if err := c.SetHookConfig(context.Background(), "jwt", github.HookConfig{URL: "https://new.example/hooks/github", ContentType: "json"}); err != nil {
		t.Fatal(err)
	}
	if patched["url"] != "https://new.example/hooks/github" || patched["content_type"] != "json" {
		t.Fatalf("patched %v", patched)
	}
	if _, sent := patched["secret"]; sent {
		t.Fatal("an empty secret was sent")
	}
}

// The token check tells a good client secret (404) from a bad one (401);
// anything else is an error, never a yes.
func TestClientSecretOK(t *testing.T) {
	for status, want := range map[int]bool{http.StatusNotFound: true, http.StatusUnauthorized: false} {
		c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
			if user, pass, ok := r.BasicAuth(); !ok || user != "Iv1.abc" || pass != "s3cret" || r.URL.Path != "/applications/Iv1.abc/token" {
				t.Errorf("asked %s with %v", r.URL.Path, r.Header.Get("Authorization"))
			}
			w.WriteHeader(status)
		})
		if ok, err := c.ClientSecretOK(context.Background(), "Iv1.abc", "s3cret"); err != nil || ok != want {
			t.Fatalf("%d: ok = %v, err = %v", status, ok, err)
		}
	}
	c := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) })
	if ok, err := c.ClientSecretOK(context.Background(), "Iv1.abc", "s3cret"); err == nil || ok {
		t.Fatalf("a 500 = %v, %v", ok, err)
	}
}

// Every installation is read, past the first page of 100.
func TestAppInstallationsPages(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, r *http.Request) {
		n := 100
		if r.URL.Query().Get("page") == "2" {
			n = 3
		}
		items := make([]string, n)
		for i := range items {
			items[i] = fmt.Sprintf(`{"id":%s%d,"account":{"login":"krafty"}}`, r.URL.Query().Get("page"), i)
		}
		_, _ = w.Write([]byte("[" + strings.Join(items, ",") + "]"))
	})
	list, err := c.AppInstallations(context.Background(), "jwt")
	if err != nil || len(list) != 103 {
		t.Fatalf("installations = %d, %v", len(list), err)
	}
}

// GitHub's status is read from the error, so 401, 403 and 404 can be told
// from a failure worth trying again.
func TestStatusOf(t *testing.T) {
	c := fakeAPI(t, func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusNotFound) })
	_, err := c.AppInfo(context.Background(), "jwt")
	if github.StatusOf(err) != http.StatusNotFound {
		t.Fatalf("status of %v = %d", err, github.StatusOf(err))
	}
	if github.StatusOf(nil) != 0 {
		t.Fatal("no error has a status")
	}
}
