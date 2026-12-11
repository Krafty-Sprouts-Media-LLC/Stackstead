package apps

import (
	"context"
	"encoding/base64"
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
			name: "shared by two parts",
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
