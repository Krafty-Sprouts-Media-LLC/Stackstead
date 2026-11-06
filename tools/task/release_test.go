package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A release whose files match SHA256SUMS passes; a changed or missing file
// does not, so deploy never sends a damaged release to a server.
func TestSums(t *testing.T) {
	dir := t.TempDir()
	for _, name := range releaseNames {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("contents of "+name), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := writeSums(dir); err != nil {
		t.Fatal(err)
	}
	if err := checkSums(dir); err != nil {
		t.Fatalf("checkSums on a fresh release: %v", err)
	}

	changed := filepath.Join(dir, "stackstead-brain-linux-amd64")
	if err := os.WriteFile(changed, []byte("tampered"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkSums(dir); err == nil || !strings.Contains(err.Error(), "stackstead-brain-linux-amd64") {
		t.Fatalf("checkSums with a changed file: %v, want an error naming it", err)
	}

	if err := os.WriteFile(filepath.Join(dir, "SHA256SUMS"), []byte(""), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkSums(dir); err == nil {
		t.Fatal("checkSums with an empty SHA256SUMS passed, want an error")
	}
}

// The installer copied into a release never has Windows line endings.
func TestCopyFileUsesUnixLineEndings(t *testing.T) {
	dir := t.TempDir()
	from, to := filepath.Join(dir, "a.sh"), filepath.Join(dir, "b.sh")
	if err := os.WriteFile(from, []byte("#!/bin/sh\r\necho hi\r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := copyFile(from, to); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(to)
	if strings.Contains(string(b), "\r") {
		t.Fatalf("copied script still has CR characters: %q", b)
	}
}
