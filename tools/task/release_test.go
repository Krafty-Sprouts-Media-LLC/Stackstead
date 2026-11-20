package main

import (
	"os"
	"path/filepath"
	"slices"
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

// Extra installer options reach upgrades too (for example --enable-apps).
func TestInstallCommand_PassesArgsOnUpgrade(t *testing.T) {
	if got := installCommand("/tmp/x", true, "--enable-apps"); got != "sh /tmp/x/install-control.sh --from /tmp/x --upgrade --enable-apps" {
		t.Fatalf("upgrade = %q", got)
	}
	if got := installCommand("/tmp/x", false, "--domain p.example.com"); got != "sh /tmp/x/install-control.sh --from /tmp/x --domain p.example.com" {
		t.Fatalf("install = %q", got)
	}
	if got := installCommand("/tmp/x", true, ""); got != "sh /tmp/x/install-control.sh --from /tmp/x --upgrade" {
		t.Fatalf("plain upgrade = %q", got)
	}
}

// Releases carry the command-line tool for Linux, macOS and Windows on
// x86_64 and ARM, listed in SHA256SUMS like every other file.
func TestRelease_IncludesCommandLineTool(t *testing.T) {
	built := map[string]bool{}
	for _, s := range releaseBuild("out") {
		if i := slices.Index(s.args, "-o"); i >= 0 {
			built[filepath.Base(s.args[i+1])] = true
		}
	}
	for _, name := range []string{"stackstead-cli-linux-amd64", "stackstead-cli-linux-arm64", "stackstead-cli-darwin-amd64",
		"stackstead-cli-darwin-arm64", "stackstead-cli-windows-amd64.exe", "stackstead-cli-windows-arm64.exe"} {
		if !built[name] || !slices.Contains(releaseNames, name) {
			t.Errorf("%s: built %v, in SHA256SUMS %v", name, built[name], slices.Contains(releaseNames, name))
		}
	}
}

// Without SSH_KEY the deploy may ask for the server's password (the owner
// signs in with one); with a key it never asks.
func TestSSHOptionsPasswordWithoutKey(t *testing.T) {
	if got := strings.Join(sshOptions(""), " "); strings.Contains(got, "BatchMode=yes") {
		t.Fatalf("without a key the password prompt is blocked: %s", got)
	}
	got := strings.Join(sshOptions("k"), " ")
	if !strings.Contains(got, "BatchMode=yes") || !strings.Contains(got, "-i k") {
		t.Fatalf("with a key = %s", got)
	}
}

// One connection learns the processor, whether Stackstead is installed, and
// prepares the folder, so a password is typed once for all three.
func TestProbeOneConnection(t *testing.T) {
	cmd := probeCommand("/root/stackstead-local")
	if !strings.Contains(cmd, "uname -m") || !strings.Contains(cmd, "brain.env") || !strings.Contains(cmd, "mkdir -m 700 /root/stackstead-local") {
		t.Fatalf("probe = %s", cmd)
	}
	arch, installed, err := parseProbe("aarch64\nno\n")
	if err != nil || arch != "arm64" || installed {
		t.Fatalf("parse = %q %v %v", arch, installed, err)
	}
	if _, _, err := parseProbe("riscv64\nno\n"); err == nil {
		t.Fatal("an unsupported processor was accepted")
	}
}
