// Tests for reading a repository's files (Add an app, plan Task 1): the
// file list of a branch, and one file, capped in size.
package github_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

func TestTreeAndFile(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/iamkingsleyf/Happy/git/trees/main", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("recursive") != "1" || r.Header.Get("Authorization") != "token tok" {
			http.Error(w, "bad", 400)
			return
		}
		_, _ = w.Write([]byte(`{"truncated":false,"tree":[{"path":"app","type":"tree"},{"path":"app/Dockerfile","type":"blob"},{"path":"docker-compose.yml","type":"blob"},{"path":"lib","type":"commit"}]}`))
	})
	mux.HandleFunc("GET /repos/iamkingsleyf/Happy/contents/app/Dockerfile", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("ref") != "main" {
			http.Error(w, "bad", 400)
			return
		}
		_, _ = w.Write([]byte(`{"type":"file","encoding":"base64","size":20,"content":"` + base64.StdEncoding.EncodeToString([]byte("FROM node:20\nEXPOSE 3000\n")) + `"}`))
	})
	mux.HandleFunc("GET /repos/iamkingsleyf/Happy/contents/big", func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"type":"file","encoding":"base64","size":100000,"content":""}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := &github.Client{API: srv.URL, HTTP: srv.Client()}
	ctx := context.Background()
	paths, truncated, err := c.Tree(ctx, "tok", "iamkingsleyf/Happy", "main")
	if err != nil || truncated || strings.Join(paths, ",") != "app/Dockerfile,docker-compose.yml" {
		t.Fatalf("tree = %v %v %v", paths, truncated, err)
	}
	b, err := c.File(ctx, "tok", "iamkingsleyf/Happy", "main", "app/Dockerfile", 1000)
	if err != nil || string(b) != "FROM node:20\nEXPOSE 3000\n" {
		t.Fatalf("file = %q %v", b, err)
	}
	if _, err := c.File(ctx, "tok", "iamkingsleyf/Happy", "main", "big", 1000); err == nil || !strings.Contains(err.Error(), "too big") {
		t.Fatalf("big file err = %v", err)
	}
	if _, err := c.File(ctx, "tok", "iamkingsleyf/Happy", "main", "../etc/passwd", 1000); err == nil {
		t.Fatal("a path leaving the repository was asked about")
	}
}

// #2011: GitHub cuts a very long list short; what sits at the top is asked for by itself.
func TestACutTreeKeepsTheTop(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/a/b/git/trees/main", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("recursive") == "1" {
			_, _ = w.Write([]byte(`{"truncated":true,"tree":[{"path":"Dockerfile","type":"blob"},{"path":"apps/x.go","type":"blob"}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"tree":[{"path":"Dockerfile","type":"blob"},{"path":"apps","type":"tree"},{"path":"docker-compose.yml","type":"blob"}]}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	c := &github.Client{API: srv.URL, HTTP: srv.Client()}
	paths, truncated, err := c.Tree(context.Background(), "tok", "a/b", "main")
	if err != nil || !truncated || strings.Join(paths, ",") != "Dockerfile,apps/x.go,docker-compose.yml" {
		t.Fatalf("tree = %v %v %v", paths, truncated, err)
	}
}
