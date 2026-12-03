package apps

import (
	"context"
	"strings"
	"testing"
)

// #1296: a Compose service that builds a stage (build: target:) is built to
// that stage, not the Dockerfile's last one. Web and worker of one
// Dockerfile become two parts, each with its own stage.
var twoStages = map[string]string{
	"compose.yaml": "services:\n" +
		"  web:\n    build:\n      context: .\n      target: Production\n    ports: ['3000:3000']\n" +
		"  worker:\n    build:\n      context: .\n      target: worker\n    command: node worker.js\n",
	"Dockerfile": "FROM node:22 AS base\nRUN npm ci\n" +
		"FROM base AS production\nEXPOSE 3000\nHEALTHCHECK CMD wget -qO- http://127.0.0.1:3000/health\n" +
		"FROM base AS worker\nCMD [\"node\", \"worker.js\"]\n" +
		"FROM nginx:1.27 AS docs\nEXPOSE 8080\n",
}

func TestComposeTargetIsBuilt(t *testing.T) {
	p := readRepo(t, repoOf(t, twoStages))
	web, worker := part(t, p, "web"), part(t, p, "worker")
	if web.Kind != KindBuild || web.Target != "production" || worker.Kind != KindBuild || worker.Target != "worker" {
		t.Fatalf("web %+v\nworker %+v", web, worker)
	}
	if !strings.Contains(web.What, "the `production` stage of `Dockerfile`") {
		t.Fatalf("web what = %q", web.What)
	}
	// What the stage itself says, not the last stage (nginx, port 8080).
	if web.Port != 3000 || web.Health == nil || web.Health.Path != "/health" {
		t.Fatalf("web port %d health %+v", web.Port, web.Health)
	}
	for _, n := range p.Notes {
		if strings.Contains(n.Text, "builds the last stage") {
			t.Fatalf("still warned: %q", n.Text)
		}
	}
}

// A stage the Dockerfile does not have is said: the build would fail.
func TestComposeTargetMissingIsSaid(t *testing.T) {
	files := map[string]string{
		"compose.yaml": "services:\n  web:\n    build:\n      context: .\n      target: prod\n    ports: ['3000:3000']\n",
		"Dockerfile":   "FROM node:22 AS production\nEXPOSE 3000\n",
	}
	p := readRepo(t, repoOf(t, files))
	if !strings.Contains(strings.Join(p.Warnings, "\n"), "web builds the prod stage, which its Dockerfile (Dockerfile) does not have") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
}

// Added, each part keeps its stage, and the build is given it.
func TestComposeTargetIsKeptOnThePart(t *testing.T) {
	p, err := Read(context.Background(), repoOf(t, twoStages), Repo{FullName: "iamkingsleyf/happy", DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	w := newCWorld(t, repoOf(t, twoStages))
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server, Parts: p.Parts}); err != nil {
		t.Fatal(err)
	}
	var got string
	if err := w.pool.QueryRow(context.Background(), `select string_agg(name || ':' || coalesce(source->'git'->>'target', ''), ',' order by name) from services`).Scan(&got); err != nil {
		t.Fatal(err)
	}
	if got != "web:production,worker:worker" {
		t.Fatalf("targets %s", got)
	}
}
