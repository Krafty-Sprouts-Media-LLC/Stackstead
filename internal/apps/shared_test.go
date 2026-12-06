// Tests for variables every app part sets the same, made one value (#1088).
package apps

import (
	"context"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// #1088 (owner, Telema): a Compose file lists the environment under each
// service, so web and worker each had their own BETTER_AUTH_URL, and fixing
// one left the other broken. Add an app offers to make a variable every
// app part sets the same one shared value.
var twoParts = map[string]string{
	"compose.yaml": "services:\n" +
		"  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      BETTER_AUTH_URL: https://telema.example.com\n      LOG_LEVEL: info\n      ROLE: web\n" +
		"  worker:\n    build: .\n    command: node worker.js\n    environment:\n      BETTER_AUTH_URL: https://telema.example.com\n      LOG_LEVEL: info\n      ROLE: worker\n" +
		"  db:\n    image: postgres:18\n",
	"Dockerfile": "FROM node:22\nEXPOSE 3000\n",
}

func TestSharedVarsAreOffered(t *testing.T) {
	p := readRepo(t, repoOf(t, twoParts))
	var names []string
	for _, s := range p.Shared {
		names = append(names, s.Name)
		if len(s.Parts) != 2 || s.Parts[0] != "web" || s.Parts[1] != "worker" {
			t.Fatalf("%s parts %v", s.Name, s.Parts)
		}
	}
	if len(names) != 2 || names[0] != "BETTER_AUTH_URL" || names[1] != "LOG_LEVEL" {
		t.Fatalf("shared %v", names)
	}
}

func TestSharedVarIsOneValue(t *testing.T) {
	p, err := Read(context.Background(), repoOf(t, twoParts), Repo{FullName: "iamkingsleyf/telema", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	w := newCWorld(t, repoOf(t, twoParts))
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: p.Parts, Share: []string{"BETTER_AUTH_URL"}}); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := w.pool.QueryRow(context.Background(), `select string_agg(coalesce(s.name, 'env') || ':' || v.name, ',' order by v.name, s.name)
		from variables v left join services s on s.id = v.service_id where v.name in ('BETTER_AUTH_URL', 'LOG_LEVEL')`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	// Shared: one for the environment. Not chosen: each part keeps its own.
	if got != "env:BETTER_AUTH_URL,web:LOG_LEVEL,worker:LOG_LEVEL" {
		t.Fatalf("variables %s", got)
	}
}

// #1088 review: a value that reads its own name is never offered; shared,
// nothing would be below it to read.
func TestSelfReferenceIsNotShared(t *testing.T) {
	files := map[string]string{
		"compose.yaml": "services:\n" +
			"  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      BETTER_AUTH_URL: ${BETTER_AUTH_URL:?set it}\n" +
			"  worker:\n    build: .\n    command: node worker.js\n    environment:\n      BETTER_AUTH_URL: ${BETTER_AUTH_URL:?set it}\n",
		"Dockerfile": "FROM node:22\nEXPOSE 3000\n",
	}
	if p := readRepo(t, repoOf(t, files)); len(p.Shared) != 0 {
		t.Fatalf("shared %+v", p.Shared)
	}
}

// #1088 review: a shared value that reads a per-part value (${PORT}) is
// one value for the app, filled in for each part with that part's own.
func TestSharedValueReadsEachPartsOwn(t *testing.T) {
	files := map[string]string{
		"compose.yaml": "services:\n" +
			"  web:\n    build: .\n    ports: ['3000:3000']\n    environment:\n      PORT: '3000'\n      SELF_URL: http://localhost:${PORT}\n" +
			"  worker:\n    build: .\n    command: node worker.js\n    environment:\n      PORT: '4000'\n      SELF_URL: http://localhost:${PORT}\n",
		"Dockerfile": "FROM node:22\nEXPOSE 3000\n",
	}
	p := readRepo(t, repoOf(t, files))
	if !slices.ContainsFunc(p.Shared, func(v SharedVar) bool { return v.Name == "SELF_URL" }) {
		t.Fatalf("shared %+v, want SELF_URL offered", p.Shared)
	}
	w := newCWorld(t, repoOf(t, files))
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: p.Parts, Share: []string{"SELF_URL"}}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for part, want := range map[string]string{"web": "http://localhost:3000", "worker": "http://localhost:4000"} {
		var id uuid.UUID
		if err := w.pool.QueryRow(ctx, `select id from services where name = $1`, part).Scan(&id); err != nil {
			t.Fatal(err)
		}
		r, err := variables.Resolve(ctx, w.pool, w.box, w.ws, id, nil, variables.Next)
		if err != nil {
			t.Fatal(err)
		}
		if r.Env["SELF_URL"] != want || r.Sources["SELF_URL"] != variables.FromEnvironment {
			t.Errorf("%s: SELF_URL = %q from %v, want %q, the app's one value", part, r.Env["SELF_URL"], r.Sources["SELF_URL"], want)
		}
	}
}
