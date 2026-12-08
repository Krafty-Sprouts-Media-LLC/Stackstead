// Tests for Compose files in folders (#1622): offered to choose, never read
// unless chosen, and read with their paths given back from the repository's
// top.
package apps

import (
	"context"
	"slices"
	"strings"
	"testing"
)

const nestedStack = "services:\n  web:\n    build:\n      context: ..\n      dockerfile: stackstead/Dockerfile\n    ports: ['3000:3000']\n  db:\n    image: postgres:18\n"

func nestedRepo(t *testing.T) dirReader {
	return repoOf(t, map[string]string{
		"Dockerfile":                      dockerfileApp,
		"stackstead/compose.yml":          nestedStack,
		"stackstead/Dockerfile":           dockerfileApp,
		"node_modules/x/compose.yml":      nestedStack,
		"a/b/c/compose.yml":               nestedStack, // three folders down: not offered
		"examples/demo/compose.yaml":      nestedStack,
		".github/compose.yml":             nestedStack, // tooling: not offered
		"stackstead/compose.override.yml": "services: {}\n",
	})
}

// With a Dockerfile and a Compose file a folder down, the Dockerfile is used
// as before, the Compose files one or two folders down are offered, and the
// page says which was found and that it can be chosen.
func TestNestedComposeFilesAreOfferedNotRead(t *testing.T) {
	p := readRepo(t, nestedRepo(t))
	if p.ComposeFile != "" || len(p.Parts) != 1 {
		t.Fatalf("read %q with %d parts, want the Dockerfile alone", p.ComposeFile, len(p.Parts))
	}
	if want := []string{"stackstead/compose.yml", "examples/demo/compose.yaml"}; !slices.Equal(p.ComposeFiles, want) {
		t.Fatalf("offered %q, want %q", p.ComposeFiles, want)
	}
	w := strings.Join(p.Warnings, "\n")
	if !strings.Contains(w, "`stackstead/compose.yml` was found but not read: choose it above") {
		t.Fatalf("warnings = %q, want the file named and that it can be chosen", p.Warnings)
	}
}

// Chosen, a file a folder down is read, and its build paths are the
// repository's, not the folder's.
func TestChosenNestedComposeFileIsRead(t *testing.T) {
	p, err := Read(context.Background(), nestedRepo(t), Repo{FullName: "acme/shop", DefaultBranch: "main", ComposeFile: "stackstead/compose.yml"})
	if err != nil {
		t.Fatal(err)
	}
	if p.ComposeFile != "stackstead/compose.yml" {
		t.Fatalf("read %q", p.ComposeFile)
	}
	web := part(t, p, "web")
	if web.Context != "." || web.Dockerfile != "stackstead/Dockerfile" {
		t.Fatalf("web builds %q from %q, want the repository's top and stackstead/Dockerfile", web.Dockerfile, web.Context)
	}
	part(t, p, "db")
	if slices.Contains(p.ComposeFiles, "node_modules/x/compose.yml") {
		t.Fatalf("offered %q", p.ComposeFiles)
	}
}

// A top-level Compose file is still the default; the folder's is offered after it.
func TestTopComposeStaysDefaultWithNestedOffered(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml":           devStack,
		"Dockerfile":             dockerfileApp,
		"stackstead/compose.yml": nestedStack,
	}))
	if p.ComposeFile != "compose.yaml" {
		t.Fatalf("read %q", p.ComposeFile)
	}
	if want := []string{"compose.yaml", "stackstead/compose.yml"}; !slices.Equal(p.ComposeFiles, want) {
		t.Fatalf("offered %q, want %q", p.ComposeFiles, want)
	}
}
