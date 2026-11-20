// Tests for publishing a release to the release bucket: the changelog
// section for the tag, a manifest listing every file with its checksum, and
// the channel index.
package main

import (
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
