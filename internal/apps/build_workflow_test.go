// Tests for the workflow Build on GitHub writes (#1800): golden files for a
// biobele-like app (five built parts, four of them targets of one
// Dockerfile, read from its Compose file as Add an app reads it) and for a
// small one; the image names; and what the generator refuses rather than
// write into a file GitHub would run.
package apps

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
)

// biobeleLike is biobele's Compose in shape: a web part and four workers,
// each worker its own target of one Dockerfile, plus the PostgreSQL that is
// a ready-made image.
const biobeleLike = `services:
  web:
    build:
      context: .
      dockerfile: apps/web/Dockerfile
      args:
        NEXT_PUBLIC_SITE: https://biobele.example.com
    ports: ['3000:3000']
    depends_on: [postgres]
  worker-light:
    build: {context: ., dockerfile: apps/workers/Dockerfile, target: light}
    command: [node, light.js]
  worker-graphics:
    build: {context: ., dockerfile: apps/workers/Dockerfile, target: graphics}
    command: [node, graphics.js]
  worker-video:
    build: {context: ., dockerfile: apps/workers/Dockerfile, target: video}
    command: [node, video.js]
  worker-audio:
    build: {context: ., dockerfile: apps/workers/Dockerfile, target: audio}
    command: [node, audio.js]
  postgres:
    image: postgres:18-alpine
`

const workersDockerfile = "FROM node:24-slim AS base\nWORKDIR /app\nFROM base AS light\nCMD [\"node\"]\nFROM base AS graphics\nFROM base AS video\nFROM base AS audio\nFROM base AS tools\n"

// golden compares got with testdata/workflow/name; UPDATE_GOLDEN=1 writes it.
func golden(t *testing.T, name, got string) {
	t.Helper()
	path := "testdata/workflow/" + name
	if os.Getenv("UPDATE_GOLDEN") != "" {
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Fatalf("%s differs from its golden file.\n--- got ---\n%s\n--- want ---\n%s", name, got, want)
	}
}

func TestBuildWorkflowForABiobeleLikeApp(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"docker-compose.yml":      biobeleLike,
		"apps/web/Dockerfile":     dockerfileApp,
		"apps/workers/Dockerfile": workersDockerfile,
		"package.json":            "{}",
	}))
	var parts []BuildPart
	for _, x := range p.Parts {
		if x.Kind != KindBuild {
			continue
		}
		img, err := ImageName("Acme-Org", "Biobele V3", x.Name)
		if err != nil {
			t.Fatal(err)
		}
		bp := BuildPart{Name: x.Name, Image: img, Dockerfile: x.Dockerfile, Context: x.Context, Target: x.Target}
		if x.Name == "web" {
			bp.Args = map[string]string{"NEXT_PUBLIC_SITE": "https://biobele.example.com", "NODE_ENV": "production"}
		}
		parts = append(parts, bp)
	}
	if len(parts) != 5 {
		t.Fatalf("built parts = %d (%+v), want 5: the compose import must record each one's Dockerfile and target", len(parts), parts)
	}
	targets := map[string]string{}
	for _, bp := range parts {
		targets[bp.Name] = bp.Target
		if bp.Dockerfile == "" || bp.Context == "" {
			t.Fatalf("%s lost its Dockerfile or context: %+v", bp.Name, bp)
		}
	}
	if targets["worker-video"] != "video" || targets["worker-audio"] != "audio" || targets["web"] != "" {
		t.Fatalf("targets = %v", targets)
	}
	got, err := BuildWorkflow(WorkflowInput{App: "biobele-v3", Branch: "main", ControlURL: "https://panel.example.com/", Parts: parts})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "biobele.yml", got)
	// It is YAML GitHub reads: five matrix entries, the deploy after the builds.
	var doc struct {
		On   map[string]any `yaml:"on"`
		Jobs map[string]struct {
			Needs    string `yaml:"needs"`
			Strategy struct {
				Matrix struct {
					Include []map[string]string `yaml:"include"`
				} `yaml:"matrix"`
			} `yaml:"strategy"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatalf("not YAML: %v", err)
	}
	if n := len(doc.Jobs["build"].Strategy.Matrix.Include); n != 5 || doc.Jobs["deploy"].Needs != "build" || doc.On["push"] == nil || !hasKey(doc.On, "workflow_dispatch") {
		t.Fatalf("parsed workflow = %+v", doc)
	}
	if doc.Jobs["build"].Strategy.Matrix.Include[0]["args"] != "NEXT_PUBLIC_SITE=https://biobele.example.com\nNODE_ENV=production" {
		t.Fatalf("args = %q", doc.Jobs["build"].Strategy.Matrix.Include[0]["args"])
	}
	for _, want := range []string{
		"ghcr.io/acme-org/biobele-v3/worker-video", "target: ${{ matrix.target }}", "type=gha,mode=max,scope=${{ matrix.cache }}",
		"packages: write", "needs: build", "id-token: write", "ACTIONS_ID_TOKEN_REQUEST_URL", `audience="https://panel.example.com"`, `"https://panel.example.com/api/v1/deploy"`,
		"id: build", "steps.build.outputs.digest", "actions/upload-artifact@", "actions/download-artifact@", "type=gha,scope", "digest-${{ strategy.job-index }}", "digests: $digests", "sleep 60", "seq 1 20",
		"STACKSTEAD_TAG: ${{ github.sha }}", "actions/runs/${{ github.run_id }}",
		"group: stackstead-biobele-v3-${{ github.ref }}", "cancel-in-progress: true", "group: stackstead-biobele-v3\n",
		"STACKSTEAD_COMMIT=${{ github.sha }}", "deploy_running", `!= "succeeded"`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("workflow lacks %q", want)
		}
	}
	// No repository secret is read: the run proves itself with GitHub's token.
	if strings.Contains(got, "secrets.STACKSTEAD") || strings.Contains(got, "STACKSTEAD_TOKEN") {
		t.Fatal("the workflow reads a repository secret")
	}
	if strings.Count(got, "secrets.") != 1 || !strings.Contains(got, "secrets.GITHUB_TOKEN") {
		t.Fatal("the workflow reads a secret other than the run's own token")
	}
	// Called once, after every build: a single deploy step, none in the matrix.
	if n := strings.Count(got, "/api/v1/deploy"); n != 1 {
		t.Fatalf("the workflow calls Stackstead %d times, want once", n)
	}
}

func TestBuildWorkflowSmallAppOnAnotherBranchAndProcessor(t *testing.T) {
	got, err := BuildWorkflow(WorkflowInput{App: "shop", Branch: "release/2.x", ControlURL: "https://10.0.0.5:8080", Platform: "linux/arm64",
		Parts: []BuildPart{{Name: "api", Image: "ghcr.io/acme/shop/api", Dockerfile: "docker/Dockerfile.api", Context: "services/api"}}})
	if err != nil {
		t.Fatal(err)
	}
	golden(t, "small-arm64.yml", got)
	// A deploy branch that is not the default one still builds from its cache
	// (#1975): GitHub keeps each branch's cache to that branch and the default one.
	if !strings.Contains(got, "cache-from: type=gha,scope=${{ matrix.cache }}") || !strings.Contains(got, "cache-to: type=gha,mode=max,scope=${{ matrix.cache }}") {
		t.Fatalf("a deploy branch that is not the default builds with no cache:\n%s", got)
	}
	if !strings.Contains(got, "docker/setup-qemu-action") || !strings.Contains(got, `platforms: "linux/arm64"`) {
		t.Fatal("an arm64 server's images are built for arm64")
	}
}

func TestImageNameIsLowercaseAndValid(t *testing.T) {
	for _, c := range []struct{ owner, app, part, want string }{
		{"Acme", "Biobele V3", "Worker_Light", "ghcr.io/acme/biobele-v3/worker-light"},
		{"krafty-sprouts", "shop", "web", "ghcr.io/krafty-sprouts/shop/web"},
		{"acme", "  My  App!! ", "api.v2", "ghcr.io/acme/my-app/api-v2"},
	} {
		got, err := ImageName(c.owner, c.app, c.part)
		if err != nil || got != c.want {
			t.Errorf("ImageName(%q, %q, %q) = %q, %v; want %q", c.owner, c.app, c.part, got, err, c.want)
		}
	}
	// foo with bar-baz and foo-bar with baz never share an image.
	a, _ := ImageName("acme", "foo", "bar-baz")
	b, _ := ImageName("acme", "foo-bar", "baz")
	if a == "" || a == b {
		t.Errorf("foo/bar-baz = %q and foo-bar/baz = %q collide", a, b)
	}
	for _, c := range [][3]string{{"", "a", "b"}, {"acme", "", "b"}, {"acme", "a", "!!!"}, {"-bad-", "a", "b"}} {
		if got, err := ImageName(c[0], c[1], c[2]); err == nil {
			t.Errorf("ImageName(%q) = %q, want a refusal", c, got)
		}
	}
}

func TestBuildWorkflowRefusesWhatCouldBreakTheFile(t *testing.T) {
	ok := BuildPart{Name: "web", Image: "ghcr.io/a/b-web", Dockerfile: "Dockerfile", Context: "."}
	base := WorkflowInput{App: "shop", Branch: "main", ControlURL: "https://panel.example.com", Parts: []BuildPart{ok}}
	if _, err := BuildWorkflow(base); err != nil {
		t.Fatal(err)
	}
	for name, mutate := range map[string]func(*WorkflowInput){
		"no parts":             func(in *WorkflowInput) { in.Parts = nil },
		"branch with a quote":  func(in *WorkflowInput) { in.Branch = `main"; rm -rf /` },
		"branch with dots":     func(in *WorkflowInput) { in.Branch = "a/../b" },
		"address with a quote": func(in *WorkflowInput) { in.ControlURL = `https://x.example.com"; curl evil` },
		"address not http":     func(in *WorkflowInput) { in.ControlURL = "ftp://x.example.com" },
		"plain http address":   func(in *WorkflowInput) { in.ControlURL = "http://panel.example.com" },
		"plain http by ip":     func(in *WorkflowInput) { in.ControlURL = "http://10.0.0.5:8080" },
		"no app":               func(in *WorkflowInput) { in.App = "" },
		"odd platform":         func(in *WorkflowInput) { in.Platform = "linux/amd64, windows" },
		"expression in an arg": func(in *WorkflowInput) {
			in.Parts = []BuildPart{{Name: "web", Image: ok.Image, Dockerfile: "Dockerfile", Args: map[string]string{"X": "${{ secrets.GITHUB_TOKEN }}"}}}
		},
		"newline in an arg": func(in *WorkflowInput) {
			in.Parts = []BuildPart{{Name: "web", Image: ok.Image, Dockerfile: "Dockerfile", Args: map[string]string{"X": "a\nb"}}}
		},
		"same part twice": func(in *WorkflowInput) { in.Parts = []BuildPart{ok, ok} },
	} {
		in := base
		mutate(&in)
		if got, err := BuildWorkflow(in); err == nil {
			t.Errorf("%s: wrote a workflow:\n%s", name, got)
		}
	}
}

func TestBuildWorkflowAllowsPlainHTTPOnlyOnLoopback(t *testing.T) {
	part := BuildPart{Name: "web", Image: "ghcr.io/a/b/web", Dockerfile: "Dockerfile"}
	for _, u := range []string{"http://localhost:8080", "http://127.0.0.1:3000", "http://[::1]:3000", "https://panel.example.com"} {
		if _, err := BuildWorkflow(WorkflowInput{App: "shop", Branch: "main", ControlURL: u, Parts: []BuildPart{part}}); err != nil {
			t.Errorf("%s: %v", u, err)
		}
	}
}

// Two apps in one repository each get their own file, secret, branch and
// concurrency group, so neither writes over the other.
func TestTwoAppsInOneRepositoryShareNothing(t *testing.T) {
	a, b := "shop", "Blog Engine"
	if WorkflowFile(a) == WorkflowFile(b) || github.BuildBranchFor(a) == github.BuildBranchFor(b) {
		t.Fatalf("shared names: %s %s", WorkflowFile(b), github.BuildBranchFor(b))
	}
	if WorkflowFile(b) != ".github/workflows/stackstead-blog-engine.yml" || github.BuildBranchFor(b) != "stackstead/build-on-github-blog-engine" {
		t.Fatalf("names = %s %s", WorkflowFile(b), github.BuildBranchFor(b))
	}
	part := BuildPart{Name: "web", Image: "ghcr.io/a/b/web", Dockerfile: "Dockerfile"}
	wa, err := BuildWorkflow(WorkflowInput{App: a, Branch: "main", ControlURL: "https://p.example.com", Parts: []BuildPart{part}})
	if err != nil {
		t.Fatal(err)
	}
	wb, err := BuildWorkflow(WorkflowInput{App: b, Branch: "main", ControlURL: "https://p.example.com", Parts: []BuildPart{part}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(wa, "blog") || strings.Contains(wb, "stackstead-shop") || !strings.Contains(wb, "group: stackstead-blog-engine") {
		t.Fatalf("one workflow names the other app:\n%s\n%s", wa, wb)
	}
}

// Every action is pinned to a commit, with its version in a comment.
func TestBuildWorkflowPinsEveryActionToACommit(t *testing.T) {
	got, err := BuildWorkflow(WorkflowInput{App: "shop", Branch: "main", ControlURL: "https://panel.example.com", Platform: "linux/arm64",
		Parts: []BuildPart{{Name: "api", Image: "ghcr.io/acme/shop/api", Dockerfile: "Dockerfile", Context: "."}}})
	if err != nil {
		t.Fatal(err)
	}
	pinned := regexp.MustCompile(`^\s*(- )?uses: [\w./-]+@[0-9a-f]{40} # v\d+$`)
	n := 0
	for _, l := range strings.Split(got, "\n") {
		if strings.Contains(l, "uses:") {
			n++
			if !pinned.MatchString(l) {
				t.Errorf("not pinned to a commit: %q", l)
			}
		}
	}
	if n != 7 {
		t.Fatalf("%d actions, want 7", n)
	}
	if !strings.Contains(got, "cache-from") {
		t.Fatal("the default branch does not use the build cache")
	}
}

// hasKey is true for a key written with no value, like workflow_dispatch:.
func hasKey(m map[string]any, k string) bool { _, ok := m[k]; return ok }

// #1975: a public repository's arm64 images build on GitHub's own ARM
// machines, not emulated on an Intel one; a private one keeps emulation,
// as ARM machines may not be offered to it.
func TestBuildWorkflowBuildsArmNativelyForAPublicRepository(t *testing.T) {
	part := []BuildPart{{Name: "api", Image: "ghcr.io/acme/shop/api", Dockerfile: "Dockerfile", Context: "."}}
	public, err := BuildWorkflow(WorkflowInput{App: "shop", Branch: "main", ControlURL: "https://panel.example.com", Platform: "linux/arm64", Public: true, Parts: part})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(public, "runs-on: ubuntu-24.04-arm") || strings.Contains(public, "setup-qemu-action") {
		t.Fatalf("a public repository's arm64 build is emulated:\n%s", public)
	}
	private, err := BuildWorkflow(WorkflowInput{App: "shop", Branch: "main", ControlURL: "https://panel.example.com", Platform: "linux/arm64", Parts: part})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(private, "ubuntu-24.04-arm") || !strings.Contains(private, "setup-qemu-action") {
		t.Fatalf("a private repository's arm64 build is not emulated:\n%s", private)
	}
}

// #1975: parts built from the same Dockerfile, folder, stage and arguments
// share one build cache, so what one built the other reuses.
func TestBuildWorkflowPartsOfOneDockerfileShareACache(t *testing.T) {
	same := BuildPart{Image: "ghcr.io/acme/shop/web", Dockerfile: "Dockerfile", Context: ".", Args: map[string]string{"APP": "x"}}
	web, worker, other := same, same, same
	web.Name, worker.Name, worker.Image = "web", "worker", "ghcr.io/acme/shop/worker"
	other.Name, other.Image, other.Target = "admin", "ghcr.io/acme/shop/admin", "admin"
	got, err := BuildWorkflow(WorkflowInput{App: "shop", Branch: "main", ControlURL: "https://panel.example.com", Parts: []BuildPart{web, worker, other}})
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Jobs map[string]struct {
			Strategy struct {
				Matrix struct {
					Include []map[string]string `yaml:"include"`
				} `yaml:"matrix"`
			} `yaml:"strategy"`
		} `yaml:"jobs"`
	}
	if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatal(err)
	}
	cache := map[string]string{}
	for _, e := range doc.Jobs["build"].Strategy.Matrix.Include {
		cache[e["part"]] = e["cache"]
	}
	if cache["web"] == "" || cache["worker"] != cache["web"] || cache["admin"] == cache["web"] {
		t.Fatalf("caches %v: web and worker build the same and share one; admin builds another stage", cache)
	}
}

// #1975: a part whose folder, Dockerfile and workflow did not change since the
// last push reuses that push's image instead of building, and still deploys
// with the others; a part built from the whole repository always builds.
func TestBuildWorkflowReusesTheImageOfAnUnchangedPart(t *testing.T) {
	got, err := BuildWorkflow(WorkflowInput{App: "shop", Branch: "main", ControlURL: "https://panel.example.com",
		Parts: []BuildPart{{Name: "api", Image: "ghcr.io/acme/shop/api", Dockerfile: "services/api/Dockerfile", Context: "services/api"}}})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"id: reuse",
		`BEFORE: ${{ github.event.before }}`,
		`git -c core.quotePath=false diff --no-renames --name-only "$BEFORE" "$GITHUB_SHA"`,
		`docker buildx imagetools create -t "$IMAGE:$GITHUB_SHA" "$IMAGE:$BEFORE"`,
		`if: steps.reuse.outputs.digest == ''`,
		`DIGEST: ${{ steps.reuse.outputs.digest || steps.build.outputs.digest }}`,
		`[ -z "$ctx" ] || [ "$ctx" = "." ] && exit 0`,
		`ctx=${CONTEXT#./}; ctx=${ctx%/}; file=${FILE#./}`,
		`.github/workflows/*|\"*) exit 0`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("workflow lacks %q", want)
		}
	}
	// The file stays valid YAML.
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(got), &doc); err != nil {
		t.Fatal(err)
	}
}

// #1843: an app that deploys on tags has a workflow the tag starts, and its
// build cache kept where the next version's run can read it.
func TestBuildWorkflowForTags(t *testing.T) {
	in := WorkflowInput{App: "shop", Branch: "main", Tags: "v*", ControlURL: "https://panel.example.com",
		Parts: []BuildPart{{Name: "web", Image: "ghcr.io/acme/shop/web", Dockerfile: "Dockerfile"}}}
	got, err := BuildWorkflow(in)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got, "  push:\n    tags:\n      - \"v*\"\n") || strings.Contains(got, "branches:") ||
		!strings.Contains(got, "ref=${{ matrix.image }}:build-cache") || strings.Contains(got, "type=gha") {
		t.Fatalf("workflow:\n%s", got)
	}
	in.Tags = "v*\"\n  schedule:"
	if _, err := BuildWorkflow(in); err == nil {
		t.Fatal("a pattern that breaks out of the file was written")
	}
}
