// Tests that AGENTS.md keeps its architecture map complete (#168): every
// package directory under internal/ is named there, so a person or a coding
// agent reading it first is never left to find a package by guessing.
package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestAgentsNamesEveryInternalPackage(t *testing.T) {
	root := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	entries, err := os.ReadDir(filepath.Join(root, "internal"))
	if err != nil {
		t.Fatal(err)
	}
	var missing []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		// Each package is named as `internal/<name>` in code formatting.
		if !strings.Contains(doc, "`internal/"+e.Name()+"`") {
			missing = append(missing, e.Name())
		}
	}
	if len(missing) > 0 {
		t.Fatalf("AGENTS.md does not name these packages under internal/ (add a line for each in \"Architecture in one minute\"): %s", strings.Join(missing, ", "))
	}
}

func TestAgentsNamesEveryCommand(t *testing.T) {
	root := filepath.Join("..", "..")
	raw, err := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	if err != nil {
		t.Fatal(err)
	}
	doc := string(raw)
	entries, err := os.ReadDir(filepath.Join(root, "cmd"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if !strings.Contains(doc, "`cmd/"+e.Name()+"`") {
			t.Errorf("AGENTS.md does not name the command cmd/%s", e.Name())
		}
	}
}
