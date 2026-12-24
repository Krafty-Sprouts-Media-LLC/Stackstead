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

// #1296 review: a stage built FROM an earlier one keeps what it exposes; a
// target that is the last stage builds what no target builds.
func TestParseStageInheritsAndKnowsTheLast(t *testing.T) {
	df := []byte("FROM node:22 AS base\nEXPOSE 3000\nFROM base AS api\nRUN npm ci\nFROM base AS prod\n")
	port, _, base, ok, last := parseStage(df, "api")
	if port != 3000 || base != "node:22" || !ok || last {
		t.Fatalf("api: %d %q %v %v", port, base, ok, last)
	}
	if _, _, _, ok, last := parseStage(df, "PROD"); !ok || !last {
		t.Fatalf("prod: %v %v", ok, last)
	}
	if _, _, _, ok, _ := parseStage(df, "nope"); ok {
		t.Fatal("a missing stage was found")
	}
}

// The release step's folder is read from the stage it runs in.
func TestRunsInReadsTheTargetStage(t *testing.T) {
	df := "FROM node:22 AS runtime\nWORKDIR /app/api\nFROM node:22 AS dev\nWORKDIR /src\n"
	if !runsIn(df, "runtime", "api") {
		t.Fatal("runtime works in api")
	}
	if runsIn(df, "", "api") {
		t.Fatal("the last stage (dev) does not")
	}
}

// A stage built FROM another works where that one left it: its WORKDIR and
// what it copied carry down, as Docker carries them (#1296 review).
func TestRunsInFollowsTheStageItIsBuiltFrom(t *testing.T) {
	df := "FROM node:22 AS base\nWORKDIR /app\nCOPY web/ .\nRUN npm ci\nEXPOSE 3000\nFROM base AS migrate\nCMD [\"npx\",\"prisma\",\"migrate\",\"deploy\"]\nFROM base AS app\nCMD [\"node\",\"server.js\"]\n"
	for _, target := range []string{"migrate", "app", ""} {
		if !runsIn(df, target, "web") {
			t.Errorf("%q: base put web's contents in /app", target)
		}
	}
	if runsIn("FROM node:22 AS base\nWORKDIR /app\nCOPY web/ .\nFROM base AS app\nCOPY . .\n", "app", "web") {
		t.Error("app copies the whole context over it")
	}
}

// Web names the last stage, migrate none: the same image, so the release
// step runs in web, and no warning says otherwise.
func TestTargetThatIsTheLastStageIsTheSameImage(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build:\n      context: .\n      target: prod\n    ports: ['3000:3000']\n" +
			"  migrate:\n    build: .\n    command: npm run migrate\n",
		"Dockerfile":   "FROM node:22 AS deps\nRUN npm ci\nFROM deps AS prod\nEXPOSE 3000\n",
		"package.json": `{"scripts":{"migrate":"node migrate.js"}}`,
	}))
	if web := part(t, p, "web"); web.Target != "prod" { // its name stays (#1974)
		t.Fatalf("web target %q", web.Target)
	}
	if p.ReleaseIn != "" && p.ReleaseIn != "web" {
		t.Fatalf("release runs in %q", p.ReleaseIn)
	}
	if w := strings.Join(p.Warnings, "\n"); strings.Contains(w, "which no part that runs is") {
		t.Fatalf("warnings %q", w)
	}
}

// #1974: the last stage keeps its name, so a stage added after it does not
// change what the part builds; it is still one image with a part that names none.
func TestTheLastStageKeepsItsName(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml": "services:\n  web:\n    build: .\n    ports: ['3000:3000']\n  audio:\n    build:\n      context: .\n      target: audio\n    command: node audio.js\n",
		"Dockerfile":   "FROM node:22 AS base\nEXPOSE 3000\nFROM base AS audio\nCMD [\"node\"]\n",
	}))
	web, audio := part(t, p, "web"), part(t, p, "audio")
	if audio.Target != "audio" || audio.Planned.Build.Target != "audio" || web.Target != "" {
		t.Fatalf("web %q, audio %q", web.Target, audio.Target)
	}
	if builtFrom(web) != builtFrom(audio) {
		t.Fatal("two parts of one image read as two")
	}
}
