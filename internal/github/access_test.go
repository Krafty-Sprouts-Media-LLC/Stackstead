// Tests for reading a repository as the connected app: one question, "is
// this there?", asked with an installation token that is reused.
package github_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db/dbtest"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

func TestAccess_ExistsAsksGitHubAsTheInstallation(t *testing.T) {
	ctx := context.Background()
	pool, box := dbtest.New(t), newBox(t)
	var mu sync.Mutex
	var asked []string
	minted, revoked := 0, false
	mux := http.NewServeMux()
	mux.HandleFunc("POST /app/installations/{id}/access_tokens", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		if r.PathValue("id") != "42" {
			w.WriteHeader(404)
			return
		}
		minted++
		_, _ = w.Write([]byte(`{"token":"ghs_one","expires_at":"2099-01-01T00:00:00Z"}`))
	})
	mux.HandleFunc("GET /repos/harbourpine/booking", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.Header.Get("Authorization")+" "+r.URL.RequestURI())
		if revoked {
			w.WriteHeader(401)
			return
		}
		_, _ = w.Write([]byte(`{"id":7}`))
	})
	mux.HandleFunc("GET /repos/harbourpine/booking/branches/{branch...}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.RequestURI())
		if b := r.PathValue("branch"); b != "main" && b != "release/2026" {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write([]byte(`{"name":"x"}`))
	})
	mux.HandleFunc("GET /repos/harbourpine/booking/contents/{path...}", func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		defer mu.Unlock()
		asked = append(asked, r.URL.RequestURI())
		switch r.PathValue("path") {
		case "docker/Dockerfile.api", "my app/Dockerfile":
			_, _ = w.Write([]byte(`{"type":"file","name":"Dockerfile"}`))
		case "docker":
			_, _ = w.Write([]byte(`[{"type":"file","name":"Dockerfile.api"}]`))
		default:
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"message":"Not Found"}`))
		}
	})
	api := httptest.NewServer(mux)
	t.Cleanup(api.Close)
	acc := &github.Access{Pool: pool, Box: box, Client: &github.Client{API: api.URL, Web: api.URL, HTTP: api.Client()}}

	// Nothing is connected yet.
	if _, err := acc.Exists(ctx, 42, "harbourpine/booking", "main", "Dockerfile"); !errors.Is(err, github.ErrNoApp) {
		t.Fatalf("with no app = %v, want ErrNoApp", err)
	}
	gh := newFakeGitHub(t, "")
	conv, _ := (&github.Client{API: gh.srv.URL, Web: gh.srv.URL, HTTP: gh.srv.Client()}).ConvertManifest(ctx, "code")
	tx, _ := pool.Begin(ctx)
	if _, err := github.SaveApp(ctx, tx, box, conv, "https://github.com"); err != nil {
		t.Fatal(err)
	}
	_ = tx.Commit(ctx)

	for _, c := range []struct {
		ref, path string
		want      bool
	}{
		{"main", "docker/Dockerfile.api", true},
		{"main", "/docker/Dockerfile.api", true},
		{"main", "my app/Dockerfile", true},
		{"main", "docker/Dockerfile.web", false},
		{"main", "docker", false},             // a folder is not a Dockerfile
		{"main", "../booking-secrets", false}, // never leaves the repository
		{"main", "", true},                    // the branch is there
		{"release/2026", "", true},
		{"gone", "", false},
		{"", "", true}, // the repository can be read
	} {
		got, err := acc.Exists(ctx, 42, "harbourpine/booking", c.ref, c.path)
		if err != nil || got != c.want {
			t.Fatalf("Exists(%q, %q) = %v %v, want %v", c.ref, c.path, got, err, c.want)
		}
	}
	mu.Lock()
	if minted != 1 {
		t.Fatalf("%d tokens were made for ten questions, want 1", minted)
	}
	want := []string{
		"/repos/harbourpine/booking/contents/docker/Dockerfile.api?ref=main",
		"/repos/harbourpine/booking/contents/docker/Dockerfile.api?ref=main",
		"/repos/harbourpine/booking/contents/my%20app/Dockerfile?ref=main",
		"/repos/harbourpine/booking/contents/docker/Dockerfile.web?ref=main",
		"/repos/harbourpine/booking/contents/docker?ref=main",
		"/repos/harbourpine/booking/branches/main",
		"/repos/harbourpine/booking/branches/release/2026",
		"/repos/harbourpine/booking/branches/gone",
		"token ghs_one /repos/harbourpine/booking",
	}
	if len(asked) != len(want) {
		t.Fatalf("asked %q", asked)
	}
	for i := range want {
		if asked[i] != want[i] {
			t.Fatalf("question %d = %q, want %q", i, asked[i], want[i])
		}
	}
	mu.Unlock()
	// A token is asked for through the same cache.
	if tok, err := acc.Token(ctx, 42); err != nil || tok != "ghs_one" {
		t.Fatalf("Token = %q %v", tok, err)
	}
	mu.Lock()
	if minted != 1 {
		t.Fatalf("Token made another token: %d", minted)
	}
	revoked = true
	mu.Unlock()

	// A repository the installation does not cover reads as not there.
	if got, err := acc.Exists(ctx, 42, "harbourpine/payroll", "", ""); err != nil || got {
		t.Fatalf("a repository out of reach = %v %v", got, err)
	}
	// GitHub refusing the token, or not knowing the installation, is access removed.
	if _, err := acc.Exists(ctx, 42, "harbourpine/booking", "", ""); !errors.Is(err, github.ErrAccessRemoved) {
		t.Fatalf("a refused token = %v, want ErrAccessRemoved", err)
	}
	if _, err := acc.Exists(ctx, 99, "harbourpine/booking", "", ""); !errors.Is(err, github.ErrAccessRemoved) {
		t.Fatalf("an unknown installation = %v, want ErrAccessRemoved", err)
	}
	// A refused token is not kept: once GitHub lets the app in again, the
	// next question makes a new one.
	mu.Lock()
	revoked = false
	mu.Unlock()
	if got, err := acc.Exists(ctx, 42, "harbourpine/booking", "", ""); err != nil || !got {
		t.Fatalf("after access came back = %v %v", got, err)
	}
	mu.Lock()
	defer mu.Unlock()
	if minted != 2 {
		t.Fatalf("%d tokens after a refused one, want 2", minted)
	}
}

// #1610: a repository is read by its id, as the installation, with what
// GitHub has now.
func TestClient_RepositoryReadsOneByItsID(t *testing.T) {
	var got, auth string
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, auth = r.URL.Path, r.Header.Get("Authorization")
		_, _ = w.Write([]byte(`{"id":7,"full_name":"harbourpine/booking","default_branch":"trunk","private":false}`))
	}))
	defer api.Close()
	c := &github.Client{API: api.URL, Web: api.URL, HTTP: api.Client()}
	r, err := c.Repository(context.Background(), "ghs_tok", 7)
	if err != nil || got != "/repositories/7" || auth != "token ghs_tok" {
		t.Fatalf("asked %q with %q: %v", got, auth, err)
	}
	if r.ID != 7 || r.FullName != "harbourpine/booking" || r.DefaultBranch != "trunk" || r.Private {
		t.Fatalf("repository = %+v", r)
	}
}
