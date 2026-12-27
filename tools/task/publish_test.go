// Tests for publishing a release to the release bucket: the changelog
// section for the tag, a manifest listing every file with its checksum, and
// the channel index.
package main

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

const sampleChangelog = `# Changelog

## [Unreleased]

## [0.3.0-rc.2] - 2026-11-22

### Fixed
- One thing.

## [0.3.0-rc.1] - 2026-11-20

### Added
- Another.
`

func TestChangelogFor(t *testing.T) {
	got, err := changelogFor([]byte(sampleChangelog), "v0.3.0-rc.2")
	if err != nil || !strings.Contains(got, "One thing.") || strings.Contains(got, "Another.") || strings.Contains(got, "## [") {
		t.Fatalf("section = %q, %v", got, err)
	}
	if _, err := changelogFor([]byte(sampleChangelog), "v0.4.0"); err == nil || !strings.Contains(err.Error(), "0.4.0") {
		t.Fatalf("a missing section = %v", err)
	}
}

func TestBuildManifestListsEveryFile(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{"SHA256SUMS": "sums\n", "install-control.sh": "#!/bin/sh\n", "stackstead-brain-linux-arm64": "binary"}
	for n, body := range files {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	m, err := buildManifest(dir, "v0.3.0-rc.2", "2026-11-22", "notes")
	if err != nil {
		t.Fatal(err)
	}
	if m.Version != "v0.3.0-rc.2" || m.Channel != "rc" || m.Changelog != "notes" || len(m.Files) != 3 {
		t.Fatalf("manifest = %+v", m)
	}
	for _, f := range m.Files {
		sum := sha256.Sum256([]byte(files[f.Name]))
		if f.SHA256 != hex.EncodeToString(sum[:]) || f.Size != int64(len(files[f.Name])) {
			t.Errorf("%s = %+v", f.Name, f)
		}
	}
	if m, _ := buildManifest(dir, "v0.3.0", "2026-11-25", ""); m.Channel != "final" {
		t.Fatalf("a final's channel = %q", m.Channel)
	}
}

func TestMergeIndex(t *testing.T) {
	idx := update.Index{Versions: []update.Entry{{Version: "v0.3.0-rc.1"}}}
	idx = mergeIndex(idx, update.Entry{Version: "v0.3.0-rc.2"})
	idx = mergeIndex(idx, update.Entry{Version: "v0.3.0-rc.2", Date: "again"})
	if len(idx.Versions) != 2 || idx.Versions[0].Version != "v0.3.0-rc.1" || idx.Versions[1].Version != "v0.3.0-rc.2" || idx.Versions[1].Date != "again" {
		t.Fatalf("index = %+v", idx.Versions)
	}
}

// The index already in the bucket is used only if our key signed it, so a
// changed index is never signed again (security review of publish).
func TestExistingIndexMustBeSigned(t *testing.T) {
	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	body := []byte(`{"versions":[{"version":"v0.3.0-rc.1"}]}`)
	idx, err := existingIndex(body, ed25519.Sign(priv, body), true, pub)
	if err != nil || len(idx.Versions) != 1 {
		t.Fatalf("a signed index = %+v, %v", idx, err)
	}
	if _, err := existingIndex([]byte(`{"versions":[{"version":"v9.9.9"}]}`), ed25519.Sign(priv, body), true, pub); err == nil {
		t.Fatal("a changed index was accepted")
	}
	if idx, err := existingIndex(nil, nil, false, pub); err != nil || len(idx.Versions) != 0 {
		t.Fatalf("no index yet = %+v, %v", idx, err)
	}
}

// A release that needs an earlier version first says so in its changelog
// section, and the manifest and index carry it (final review 3).
func TestMinFromInChangelog(t *testing.T) {
	if v, err := minFromIn("### Changed\n- Big.\n\nUpdate from v0.4.0 or newer.\n"); err != nil || v != "v0.4.0" {
		t.Fatalf("minFrom = %q, %v", v, err)
	}
	if v, err := minFromIn("### Fixed\n- Small.\n"); err != nil || v != "" {
		t.Fatalf("no line = %q, %v", v, err)
	}
	if _, err := minFromIn("Update from v0.4 or newer.\n"); err == nil {
		t.Fatal("a bad version was accepted")
	}
}

// #2496: the GitHub release carries the signed lists of versions, as
// installations read them from there; the manifest does not list them.
func TestWriteChannelForGitHub(t *testing.T) {
	dir := t.TempDir()
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	list := []byte(`{"versions":[{"version":"v3.3.3"}]}`)
	if err := writeChannel(dir, "final", list, priv); err != nil {
		t.Fatal(err)
	}
	body, err1 := os.ReadFile(filepath.Join(dir, "channel-final.json"))
	sig, err2 := os.ReadFile(filepath.Join(dir, "channel-final.sig"))
	if err1 != nil || err2 != nil || update.Verify(body, sig, []ed25519.PublicKey{pub}) != nil {
		t.Fatalf("the list is not there, or not signed: %v %v", err1, err2)
	}
	m, err := buildManifest(dir, "v3.3.3", "2026-12-27", "x")
	if err != nil || len(m.Files) != 0 {
		t.Fatalf("the manifest lists %+v (%v)", m.Files, err)
	}
}
