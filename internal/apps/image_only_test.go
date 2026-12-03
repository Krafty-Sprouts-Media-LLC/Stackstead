package apps

import (
	"context"
	"strings"
	"testing"
)

// #1294: an app whose CI builds its images names an image for every part
// and builds none; Add an app adds no part built here.
func TestImageOnlyComposeAddsNoBuiltPart(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    image: ghcr.io/acme/shop-web:${TAG:-latest}\n    ports: ['3000:3000']\n    depends_on: [db]\n" +
			"  worker:\n    image: ghcr.io/acme/shop-worker:${TAG:-latest}\n    command: node worker.js\n  db:\n    image: postgres:18\n",
		"Dockerfile": "FROM node:22\nEXPOSE 3000\n",
	}))
	for _, x := range p.Parts {
		if x.Kind == KindBuild {
			t.Fatalf("a part built here: %+v", x)
		}
	}
	if len(p.Parts) != 3 {
		t.Fatalf("parts = %+v", p.Parts)
	}
	if !strings.Contains(strings.Join(p.Found, "\n"), "Every part runs an image your CI builds; nothing is built here.") {
		t.Fatalf("found = %q", p.Found)
	}
}

// Added, it has the parts the file names and none built here.
func TestImageOnlyComposeIsAdded(t *testing.T) {
	files := map[string]string{
		"compose.yaml": "services:\n  web:\n    image: ghcr.io/acme/shop-web:1.0\n    ports: ['3000:3000']\n    depends_on: [db]\n  db:\n    image: postgres:18\n",
		"Dockerfile":   "FROM node:22\nEXPOSE 3000\n",
	}
	p := readRepo(t, repoOf(t, files))
	w := newCWorld(t, repoOf(t, files))
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: p.Parts}); err != nil {
		t.Fatal(err)
	}
	var names string
	if err := w.pool.QueryRow(context.Background(), `select string_agg(name || ':' || kind, ',' order by name) from services`).Scan(&names); err != nil {
		t.Fatal(err)
	}
	if names != "db:database,web:app" {
		t.Fatalf("services %s", names)
	}
}

// A file with databases and test tools only (adminer, mailpit) is for local
// work: the app itself is still built from the repository.
func TestComposeWithToolsOnlyStillAddsTheApp(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  db:\n    image: postgres:18\n  adminer:\n    image: adminer\n  mail:\n    image: axllent/mailpit\n",
		"Dockerfile":   "FROM node:22\nEXPOSE 3000\n",
	}))
	if !hasBuild(p.Parts) {
		t.Fatalf("no app part: %+v", p.Parts)
	}
	if strings.Contains(strings.Join(p.Found, "\n"), "nothing is built here") {
		t.Fatalf("found = %q", p.Found)
	}
}
