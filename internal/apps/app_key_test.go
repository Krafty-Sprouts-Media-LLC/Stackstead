package apps

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// #1821: Add an app makes APP_KEY as Laravel reads it, "base64:" and 32 random
// bytes, as Import a Compose file does; plain letters stopped Teme's release
// step ("APP_KEY isn't a key for AES-256-CBC").
func TestAddAppMakesALaravelAppKey(t *testing.T) {
	for _, tc := range []struct {
		name  string
		file  string
		share []string
	}{
		{name: "one part", file: "services:\n  web:\n    build: .\n    ports: ['8080:8080']\n    environment:\n      APP_KEY: ${APP_KEY}\n"},
		{
			// A self-reference is never a shared value (sharedVars), so Share
			// changes nothing: each part's ${APP_KEY} reads the one made key.
			name: "read by two parts",
			file: "services:\n  web:\n    build: .\n    ports: ['8080:8080']\n    environment:\n      APP_KEY: ${APP_KEY}\n" +
				"  worker:\n    build: .\n    command: ['php', 'artisan', 'queue:work']\n    environment:\n      APP_KEY: ${APP_KEY}\n",
			share: []string{"APP_KEY"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := newCWorld(t, repoOf(t, map[string]string{
				"compose.yaml": tc.file,
				"Dockerfile":   "FROM php:8.4\nEXPOSE 8080\n",
			}))
			ctx := context.Background()
			if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Share: tc.share}); err != nil {
				t.Fatal(err)
			}
			var web uuid.UUID
			if err := w.pool.QueryRow(ctx, `select id from services where name = 'web'`).Scan(&web); err != nil {
				t.Fatal(err)
			}
			r, err := variables.Resolve(ctx, w.pool, w.box, w.ws, web, nil, variables.Next)
			if err != nil {
				t.Fatal(err)
			}
			key, ok := strings.CutPrefix(r.Env["APP_KEY"], "base64:")
			if !ok {
				t.Fatalf("APP_KEY = %d characters without base64:, want Laravel's key", len(r.Env["APP_KEY"]))
			}
			if b, err := base64.StdEncoding.DecodeString(key); err != nil || len(b) != 32 {
				t.Fatalf("APP_KEY decodes to %d bytes (%v), want 32", len(b), err)
			}
			if !r.Secret["APP_KEY"] {
				t.Error("APP_KEY is not kept as a secret")
			}
		})
	}
}

// #1821: the review says how APP_KEY is made, not "48 random characters".
func TestReviewSaysHowAppKeyIsMade(t *testing.T) {
	root := t.TempDir()
	for name, body := range map[string]string{
		"Dockerfile":   "FROM php:8.4\nEXPOSE 8080\n",
		".env.example": "APP_KEY=\nJWT_SECRET=\n",
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	p, err := Read(context.Background(), dirReader{root: root}, Repo{InstallationID: 1, ID: 2, FullName: "o/laravel", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	v := vars(p)
	if got := v["APP_KEY"]; got.State != VarSet || !strings.Contains(got.Note, "base64:") {
		t.Errorf("APP_KEY = %s, %q; want made, saying base64:", got.State, got.Note)
	}
	if got := v["JWT_SECRET"]; got.State != VarSet || !strings.Contains(got.Note, "48 random characters") {
		t.Errorf("JWT_SECRET = %s, %q; want made, 48 random characters", got.State, got.Note)
	}
}
