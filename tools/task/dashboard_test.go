// Tests for the task runner's dashboard build and Docker test steps.
package main

import (
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// A dashboard build starts from a clean web/dist: old hashed files go (a local
// build was 30 MB against 19 MB from CI), and .keep stays for the Go embed.
func TestCleanDistRemovesOldBuildsAndKeepsKeep(t *testing.T) {
	dist := t.TempDir()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.MkdirAll(filepath.Join(dist, "assets"), 0o755))
	must(os.WriteFile(filepath.Join(dist, "assets", "index-old.js"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(dist, "index.html"), []byte("x"), 0o644))
	must(os.WriteFile(filepath.Join(dist, ".keep"), nil, 0o644))

	must(cleanDist(dist))
	for _, gone := range []string{"assets", "index.html"} {
		if _, err := os.Stat(filepath.Join(dist, gone)); !os.IsNotExist(err) {
			t.Errorf("%s still there after cleaning (err %v)", gone, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dist, ".keep")); err != nil {
		t.Errorf(".keep was removed: %v", err)
	}
	// Cleaning a dist with nothing built yet is fine.
	must(cleanDist(t.TempDir()))
}

// Both the build and the release clear the old dashboard files before Vite runs.
func TestDashboardBuildsCleanFirst(t *testing.T) {
	for name, steps := range map[string][]step{
		"build":   targets["build"](),
		"release": releaseBuild(t.TempDir()),
	} {
		if len(steps) == 0 || steps[0].fn == nil {
			t.Errorf("%s: first step is not the dashboard clean-up", name)
		}
	}
}

// The Docker tests keep the fetched Railpack in a volume, so a slow GitHub
// does not fail them (#187).
func TestTestDockerKeepsRailpackInAVolume(t *testing.T) {
	args := testDocker()[0].args
	if !slices.Contains(args, "stackstead-tools:/tools") || !slices.Contains(args, "STACKSTEAD_TEST_TOOLS_DIR=/tools") {
		t.Fatalf("test-docker args do not cache Railpack: %v", args)
	}
}

// Every npm install folder is ignored by git, wherever it is, so `npm ci` in
// docs/prototype/demo-v4 leaves nothing untracked (#37).
func TestGitignoreCoversEveryNodeModules(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".gitignore"))
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(strings.Split(string(b), "\n"), "node_modules/") {
		t.Fatal(".gitignore has no general node_modules/ line")
	}
}

// The helper shard of CI has its own, shorter go test timeout, so a hang fails
// with a goroutine dump instead of holding the job for most of an hour (#972).
func TestCIHelperShardHasAShortTimeout(t *testing.T) {
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatal(err)
	}
	ci := string(b)
	if !strings.Contains(ci, "-timeout ${{ matrix.shard.timeout }}") {
		t.Fatal("go test does not take its timeout from the shard")
	}
	shards := regexp.MustCompile(`- name: (helper[^\n]*)\n((?:\s+[a-z#][^\n]*\n)*?)\s+timeout: (\d+)m`).FindAllStringSubmatch(ci, -1)
	if len(shards) == 0 || len(shards) != strings.Count(ci, "- name: helper") {
		t.Fatalf("%d helper shards have a timeout, want every one of %d", len(shards), strings.Count(ci, "- name: helper"))
	}
	for _, m := range shards {
		if n, _ := strconv.Atoi(m[3]); n > 20 {
			t.Errorf("%s shard timeout is %d minutes, want 20 or less", m[1], n)
		}
		if !strings.Contains(m[2], "p: 1\n") {
			t.Errorf("%s shard must run one package at a time: its tests share one Docker", m[1])
		}
	}
}
