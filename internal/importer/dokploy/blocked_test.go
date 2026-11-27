// #755: only Dokploy's own JSON refusal is about the key.
package dokploy_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
)

func TestRefusalFromInFrontIsNotTheKey(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Server", "cloudflare")
		w.Header().Set("Content-Type", "text/html")
		w.WriteHeader(http.StatusForbidden)
		_, _ = w.Write([]byte("<html>Access denied</html>"))
	}))
	defer srv.Close()
	_, err := (&dokploy.Client{BaseURL: srv.URL, APIKey: "k"}).Projects(context.Background())
	var blocked *dokploy.BlockedError
	if errors.Is(err, dokploy.ErrKey) || !errors.As(err, &blocked) || blocked.Server != "cloudflare" {
		t.Fatalf("err = %v", err)
	}
	key := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"Unauthorized"}`))
	}))
	defer key.Close()
	if _, err := (&dokploy.Client{BaseURL: key.URL, APIKey: "k"}).Projects(context.Background()); !errors.Is(err, dokploy.ErrKey) {
		t.Fatalf("Dokploy's own 401 = %v, want ErrKey", err)
	}
}
