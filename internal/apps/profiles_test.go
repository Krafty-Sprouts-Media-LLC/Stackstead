// Profiles on Add an app (#1278 review): a service only in a profile is
// offered left out, to keep with its checkbox; COMPOSE_PROFILES in the
// repository's .env starts them as docker compose does. Fixtures are the
// owner's own Compose files (Telema, biobele), local passwords replaced.
package apps

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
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
	if x := part(t, p, "worker-video"); x.Dockerfile != "apps/workers/Dockerfile" || x.Planned == nil || x.Planned.Build == nil {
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

// Review of #1278: a profiled part kept is made as it was read. A worker
// with no port of its own has no address and no web health check; a
// database is run by Stackstead; neither is an exception (#1278).
func TestProfiledPartKeptAsRead(t *testing.T) {
	files := map[string]string{
		"docker-compose.yml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker:\n    build: .\n    command: [node, worker.js]\n    profiles: [prod]\n  cache:\n    image: redis:8\n    profiles: [prod]\n",
		"Dockerfile":         dockerfileApp,
	}
	p := readRepo(t, repoOf(t, files))
	wk := part(t, p, "worker")
	if wk.Kind != KindLeftOut || wk.KeepAs != KindBuild || wk.Port != 0 || wk.Health != nil || !strings.Contains(wk.KeepWhat, "with no address") {
		t.Fatalf("worker = %+v, want left out, kept as a build with no address", wk)
	}
	if c := part(t, p, "cache"); c.KeepAs != KindDatabase {
		t.Fatalf("cache = %+v, want kept as a database", c)
	}
	parts := p.Parts
	for i := range parts {
		if parts[i].KeepAs != "" {
			parts[i].Kind = parts[i].KeepAs
		}
	}
	w := newCWorld(t, repoOf(t, files))
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: parts}); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	var port, dbs, exceptions int
	if err := w.pool.QueryRow(ctx, `select coalesce((settings->>'port')::int, 0) from services where name = 'worker'`).Scan(&port); err != nil {
		t.Fatal(err)
	}
	_ = w.pool.QueryRow(ctx, `select count(*) from services where name = 'cache' and kind = 'database'`).Scan(&dbs)
	_ = w.pool.QueryRow(ctx, `select count(*) from project_notes where kind = 'exception'`).Scan(&exceptions)
	if port != 0 || dbs != 1 || exceptions != 0 {
		t.Fatalf("worker port %d, cache databases %d, exceptions %d; want 0, 1, 0", port, dbs, exceptions)
	}
}

// A profiled part's variables are offered, and its required ones are
// required once it is kept; what it needs is kept with it (#1278).
func TestProfiledPartVariablesAndNeeds(t *testing.T) {
	files := map[string]string{
		"docker-compose.yml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker:\n    build: .\n    command: [node, worker.js]\n    profiles: [prod]\n    depends_on: [queue]\n    environment:\n      FOO: ${FOO:?set it}\n  queue:\n    image: rabbitmq:4\n    profiles: [prod]\n",
		"Dockerfile":         dockerfileApp,
	}
	p := readRepo(t, repoOf(t, files))
	var foo *Var
	for i := range p.Vars {
		if p.Vars[i].Name == "FOO" {
			foo = &p.Vars[i]
		}
	}
	if foo == nil || foo.Required || strings.Join(foo.RequiredFor, ",") != "worker" {
		t.Fatalf("vars = %+v, want FOO offered, required for worker", p.Vars)
	}
	if wk := part(t, p, "worker"); strings.Join(wk.Needs, ",") != "queue" {
		t.Fatalf("worker needs %q, want queue", wk.Needs)
	}
	keep := func(names ...string) []Part {
		parts := append([]Part{}, p.Parts...)
		for i := range parts {
			for _, n := range names {
				if parts[i].Name == n {
					parts[i].Kind = parts[i].KeepAs
				}
			}
		}
		return parts
	}
	w := newCWorld(t, repoOf(t, files))
	in := CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: keep("worker"), Values: map[string]string{"FOO": "x"}}
	if _, err := w.create(in); err == nil || !strings.Contains(err.Error(), "Keep queue as well") {
		t.Fatalf("err = %v, want queue asked for", err)
	}
	in.Parts, in.Values = keep("worker", "queue"), nil
	if _, err := w.create(in); err == nil || !strings.Contains(err.Error(), "FOO is required") {
		t.Fatalf("err = %v, want FOO asked for", err)
	}
	// Not kept, FOO can be left empty.
	in.Parts, in.Empty = p.Parts, []string{"FOO"}
	if _, err := w.create(in); err != nil {
		t.Fatal(err)
	}
}

// A value left empty, required only by a profiled part, is asked for and
// marked to stay empty while that part is not kept (#1278 review).
func TestProfiledRequiredValueEmptyUnlessKept(t *testing.T) {
	ps := &compose.PlannedService{Name: "worker"}
	ps.Settings.RequiredVars = []string{"FOO"}
	parts := []Part{{Name: "worker", Kind: KindLeftOut, KeepAs: KindBuild, Planned: ps}}
	vars := []Var{{Name: "FOO", State: VarEmpty, Note: "Left empty"}}
	markRequired(vars, parts)
	if v := vars[0]; v.State != VarNeed || v.Required || !v.emptyUnlessKept || strings.Join(v.RequiredFor, ",") != "worker" {
		t.Fatalf("FOO = %+v", v)
	}
}

// docker compose reads .env beside the Compose file (#1270 review). Add an
// app reads Compose files at the top of a repository today, so that is the
// top too; a file elsewhere reads its own folder's.
func TestComposeProfilesFromTheEnvFileBesideIt(t *testing.T) {
	compose := []byte("services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  worker:\n    build: .\n    command: [node, worker.js]\n    profiles: [prod]\n")
	files := map[string]string{"deploy/docker-compose.yml": string(compose), "deploy/.env": "COMPOSE_PROFILES=prod\n", ".env": "COMPOSE_PROFILES=other\n"}
	f := scan([]string{"deploy/docker-compose.yml", "deploy/.env", ".env"})
	var p Proposal
	if ok, why := fromCompose(context.Background(), &p, f, "deploy/docker-compose.yml", compose, func(n string) []byte { return []byte(files[n]) }); !ok {
		t.Fatal(why)
	}
	if x := part(t, p, "worker"); x.Kind != KindBuild {
		t.Fatalf("worker = %+v, want made: its profile is in deploy/.env", x)
	}
}

// A profiled database kept on the page, whose version Stackstead does not
// run, says so as any other database does (#1270 review).
func TestProfiledDatabaseVersionNotOffered(t *testing.T) {
	compose := "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  db:\n    image: postgres:9.6\n    profiles: [full]\n"
	p := readRepo(t, repoOf(t, map[string]string{"docker-compose.yml": compose, "Dockerfile": dockerfileApp}))
	if w := strings.Join(p.Warnings, "\n"); !strings.Contains(w, "If db is kept: PostgreSQL 9 is not one Stackstead runs") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
}
