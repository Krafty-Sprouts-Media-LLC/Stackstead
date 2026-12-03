// Profiles on Add an app (#1278 review): a service only in a profile is
// offered left out, to keep with its checkbox; COMPOSE_PROFILES in the
// repository's .env starts them as docker compose does. Fixtures are the
// owner's own Compose files (Telema, biobele), local passwords replaced.
package apps

import (
	"context"
	"strings"
	"testing"
)

func TestProfiledServicesAreOfferedLeftOut(t *testing.T) {
	p, err := Read(context.Background(), reader("biobele-local"), Repo{FullName: "acme/biobele", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"worker-light", "worker-graphics", "worker-video", "worker-audio", "worker-a", "worker-b"} {
		x := part(t, p, n)
		if x.Kind != KindLeftOut || !strings.Contains(x.What, "profile") {
			t.Fatalf("%s = %+v, want offered left out, its profile said", n, x)
		}
	}
	if x := part(t, p, "worker-video"); x.Dockerfile != "apps/workers/Dockerfile" && (x.Planned == nil || x.Planned.Build == nil) {
		t.Fatalf("worker-video cannot be kept: %+v", x)
	}
	var notes []string
	for _, n := range p.Notes {
		notes = append(notes, n.Text)
	}
	if all := strings.Join(notes, "\n"); !strings.Contains(all, "worker-video (workers)") {
		t.Fatalf("notes = %s, want the profiled services named", all)
	}
	// The local PostgreSQL's published port is said.
	if w := strings.Join(p.Warnings, "\n"); !strings.Contains(w, "`postgres` publishes port 5432") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
}

// COMPOSE_PROFILES in the repository's .env starts those profiles.
func TestComposeProfilesFromTheEnvFile(t *testing.T) {
	compose := "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker:\n    build: .\n    command: [node, worker.js]\n    profiles: [prod]\n  seed:\n    build: .\n    command: [node, seed.js]\n    profiles: [dev]\n"
	p := readRepo(t, repoOf(t, map[string]string{"docker-compose.yml": compose, ".env": "COMPOSE_PROFILES=prod\n", "Dockerfile": dockerfileApp}))
	if x := part(t, p, "worker"); x.Kind != KindBuild {
		t.Fatalf("worker = %+v, want made: its profile is in COMPOSE_PROFILES", x)
	}
	if x := part(t, p, "seed"); x.Kind != KindLeftOut {
		t.Fatalf("seed = %+v, want left out", x)
	}
	if !strings.Contains(found(p), "COMPOSE_PROFILES") {
		t.Fatalf("found = %s", found(p))
	}
}

// A profiled part kept on the page is made.
func TestProfiledPartKeptIsMade(t *testing.T) {
	files := map[string]string{
		"docker-compose.yml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker:\n    build: .\n    command: [node, worker.js]\n    profiles: [prod]\n",
		"Dockerfile":         dockerfileApp,
	}
	parts := readRepo(t, repoOf(t, files)).Parts
	for i := range parts {
		if parts[i].Name == "worker" {
			parts[i].Kind = KindBuild
		}
	}
	w := newCWorld(t, repoOf(t, files))
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: parts}); err != nil {
		t.Fatal(err)
	}
	var n int
	_ = w.pool.QueryRow(context.Background(), `select count(*) from services where name = 'worker'`).Scan(&n)
	if n != 1 {
		t.Fatalf("worker made %d times", n)
	}
}

// Telema's own file: web and worker built here, PostgreSQL and Redis run
// by Stackstead, and the local setup said.
func TestTelemaLocalFile(t *testing.T) {
	p, err := Read(context.Background(), reader("telema-local"), Repo{FullName: "acme/telema", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	if part(t, p, "web").Kind != KindBuild || part(t, p, "worker").Kind != KindBuild || part(t, p, "postgres").Kind != KindDatabase || part(t, p, "redis").Kind != KindDatabase {
		t.Fatalf("parts = %+v", p.Parts)
	}
	w := strings.Join(p.Warnings, "\n")
	if !strings.Contains(w, "looks like a local development setup") || !strings.Contains(w, "`redis` publishes port 6379") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
}

// A long-syntax port with no target publishes a port all the same, said
// without a number (#1278).
func TestPublishedPortWithNoTarget(t *testing.T) {
	for _, c := range []struct {
		in   any
		want string
		ok   bool
	}{
		{[]any{map[string]any{"published": 5432}}, "", true},
		{[]any{map[string]any{"target": 5432}}, "5432", true},
		{[]any{"5433:5432"}, "5432", true},
		{nil, "", false},
	} {
		if got, ok := publishedPort(c.in); got != c.want || ok != c.ok {
			t.Fatalf("publishedPort(%v) = %q, %v; want %q, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}
