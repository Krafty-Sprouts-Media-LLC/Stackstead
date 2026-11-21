// Tests for reading a repository into a proposal (design
// 2026-11-21-add-an-app, sections 4 and 5): what Stackstead finds, the parts
// it proposes, and the variables sorted by who fills them.
package apps

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// dirReader serves a folder under testdata as a repository.
type dirReader struct {
	root  string
	extra []string // paths listed but not readable, for a long tree
}

func (d dirReader) Tree(_ context.Context, _ int64, _, _ string) ([]string, bool, error) {
	var out []string
	err := filepath.WalkDir(d.root, func(p string, e fs.DirEntry, err error) error {
		if err != nil || e.IsDir() {
			return err
		}
		rel, _ := filepath.Rel(d.root, p)
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	return append(out, d.extra...), false, err
}

func (d dirReader) File(_ context.Context, _ int64, _, _, path string) ([]byte, error) {
	b, err := os.ReadFile(filepath.Join(d.root, filepath.FromSlash(path)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, ErrNoFile
	}
	return b, err
}

func read(t *testing.T, dir string, extra ...string) Proposal {
	t.Helper()
	p, err := Read(context.Background(), dirReader{root: filepath.Join("testdata", dir), extra: extra},
		Repo{InstallationID: 1, ID: 2, FullName: "iamkingsleyf/" + dir, DefaultBranch: "main"})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func found(p Proposal) string { return strings.Join(p.Found, "\n") }

func part(t *testing.T, p Proposal, name string) Part {
	t.Helper()
	for _, x := range p.Parts {
		if x.Name == name {
			return x
		}
	}
	t.Fatalf("no part %s in %+v", name, p.Parts)
	return Part{}
}

func TestReadDockerfileOnly(t *testing.T) {
	p := read(t, "plain")
	if len(p.Parts) != 1 {
		t.Fatalf("parts = %+v, want one", p.Parts)
	}
	x := p.Parts[0]
	if x.Kind != KindBuild || x.Dockerfile != "Dockerfile" || x.Context != "." || x.Port != 8080 || !x.Public || x.MemoryMB != 256 {
		t.Fatalf("part = %+v", x)
	}
	if x.Health == nil || x.Health.Kind != "http" || x.Health.Path != "/health" || x.Health.Port != 8080 {
		t.Fatalf("health = %+v", x.Health)
	}
	if !strings.Contains(found(p), "answering on port 8080") {
		t.Fatalf("found %q", found(p))
	}
}

func TestProposalWithoutDockerfile(t *testing.T) {
	p := read(t, "bare")
	if len(p.Parts) != 1 || p.Parts[0].Builder != "railpack" || p.Parts[0].Port != 0 {
		t.Fatalf("parts = %+v", p.Parts)
	}
	if !strings.Contains(found(p), "No Dockerfile: Stackstead builds it with Railpack. Say which port it answers on.") {
		t.Fatalf("found %q", found(p))
	}
}

func TestParseDockerfile(t *testing.T) {
	for _, c := range []struct {
		file string
		port int
	}{
		{"FROM a AS b\nEXPOSE 9999\nFROM c\nEXPOSE 3000/tcp\n", 3000},
		{"FROM node:20\nEXPOSE 5000 5001\n", 5000},
		{"FROM node:20\nCMD node x\n", 0},
		{"from node:20\nexpose 4000\n", 4000},
	} {
		if port, _, _ := parseDockerfile([]byte(c.file)); port != c.port {
			t.Errorf("parseDockerfile(%q) port = %d, want %d", c.file, port, c.port)
		}
	}
	_, h, base := parseDockerfile([]byte("FROM node:20 AS deps\nFROM node:24-slim\nHEALTHCHECK CMD wget -qO- http://127.0.0.1:3000/api/health\n"))
	if h == nil || h.Kind != "http" || h.Path != "/api/health" || h.Port != 3000 || base != "node:24-slim" {
		t.Fatalf("health %+v base %q", h, base)
	}
	if _, h, _ := parseDockerfile([]byte("FROM x\nHEALTHCHECK CMD pg_isready\n")); h == nil || h.Kind != "exec" || strings.Join(h.Command, " ") != "pg_isready" {
		t.Fatalf("exec health %+v", h)
	}
}

func TestParseEnvExample(t *testing.T) {
	got := parseEnvExample([]byte("# comment\nexport A=1\nB=\n\nC = \"x\"\nnot a line\nB=again\n"))
	if strings.Join(names(got), ",") != "A,B,C" || got[0].Value != "1" || got[1].Value != "" || got[2].Value != "x" {
		t.Fatalf("got %+v", got)
	}
}

func names(vs []envLine) []string {
	var out []string
	for _, v := range vs {
		out = append(out, v.Name)
	}
	return out
}

func TestTreeBounded(t *testing.T) {
	extra := make([]string, 3000)
	for i := range extra {
		extra[i] = fmt.Sprintf("vendor/x%04d.go", i)
	}
	p := read(t, "plain", extra...)
	if !strings.Contains(found(p), "Read the first 2,000 files only") {
		t.Fatalf("found %q", found(p))
	}
}
