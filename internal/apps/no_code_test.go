package apps

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// readAs reads a repository under the given name.
func readAs(t *testing.T, r Reader, name, composeFile string) Proposal {
	t.Helper()
	p, err := Read(context.Background(), r, Repo{FullName: name, DefaultBranch: "main", ComposeFile: composeFile})
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func partNamesOf(p Proposal) []string {
	var n []string
	for _, x := range p.Parts {
		n = append(n, x.Name)
	}
	return n
}

// A repository of a Compose file running another owner's images, a README
// and some scripts holds no app to build: only the Compose parts (#1686).
func TestImagesAndScriptsBuildNothing(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yml":      "services:\n  app:\n    image: ghcr.io/other-owner/app:1.0\n    ports: ['8080:8080']\n  worker:\n    image: ghcr.io/other-owner/worker:1.0\n",
		"README.md":        "# Installer\n",
		"scripts/setup.py": "print('hi')\n",
		"scripts/check.py": "print('ok')\n",
	})
	p := readAs(t, r, "acme/installer", "")
	if got := partNamesOf(p); !slices.Equal(got, []string{"app", "worker"}) {
		t.Fatalf("parts = %v, want the Compose parts alone", got)
	}
	for _, x := range p.Parts {
		if x.Builder == "railpack" || x.Kind == KindBuild {
			t.Fatalf("a part is built from a repository with no app code: %+v", x)
		}
	}
	if !strings.Contains(found(p), "Every part runs an image; nothing is built here.") {
		t.Fatalf("found %q", found(p))
	}
}

// With app code beside such a Compose file, the app is still built.
func TestImagesBesideCodeStillBuild(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yml":  "services:\n  cache:\n    image: ghcr.io/other-owner/cache:1.0\n",
		"package.json": `{"name":"shop"}`,
		"index.js":     "require('http')\n",
	})
	p := readAs(t, r, "acme/shop", "")
	if !slices.ContainsFunc(p.Parts, func(x Part) bool { return x.Builder == "railpack" }) {
		t.Fatalf("parts = %+v, want the app built by Railpack too", p.Parts)
	}
}

// A YAML file with another name whose top level has services is offered
// as a Compose file; a repository with no code is never a Railpack part,
// and the page says what it found (#1686).
func TestComposeFileWithAnotherName(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose/teme.yml": "services:\n  app:\n    image: ghcr.io/other-owner/app:1.0\n",
		"docs/mkdocs.yml":  "site_name: Docs\nnav: []\n",
		"README.md":        "# Teme\n",
		"scripts/a.py":     "print(1)\n",
	})
	p := readAs(t, r, "acme/installer", "")
	if len(p.Parts) != 0 {
		t.Fatalf("parts = %+v, want none: nothing here can be built", p.Parts)
	}
	if !slices.Contains(p.ComposeFiles, "compose/teme.yml") {
		t.Fatalf("compose files = %v, want compose/teme.yml offered", p.ComposeFiles)
	}
	if slices.Contains(p.ComposeFiles, "docs/mkdocs.yml") {
		t.Fatalf("compose files = %v: mkdocs.yml has no services", p.ComposeFiles)
	}
	w := strings.Join(p.Warnings, "\n")
	if !strings.Contains(w, "No app code here. `compose/teme.yml` looks like a Compose file: choose it above to read it, or use Import a Compose file.") {
		t.Fatalf("warnings %q", w)
	}

	// Chosen, it is read.
	p = readAs(t, r, "acme/installer", "compose/teme.yml")
	if p.ComposeFile != "compose/teme.yml" || !slices.Equal(partNamesOf(p), []string{"app"}) {
		t.Fatalf("chosen: compose %q, parts %v", p.ComposeFile, partNamesOf(p))
	}
}

// An x-stackstead block marks a Compose file too, whatever its name.
func TestStacksteadBlockMarksComposeFile(t *testing.T) {
	r := repoOf(t, map[string]string{
		"deploy/stack.yaml": "x-stackstead:\n  name: shop\nservices:\n  app:\n    image: ghcr.io/other-owner/app:1.0\n",
	})
	p := readAs(t, r, "acme/shop", "")
	if !slices.Contains(p.ComposeFiles, "deploy/stack.yaml") {
		t.Fatalf("compose files = %v", p.ComposeFiles)
	}
}

// Nothing to make: Add app refuses rather than making an empty app.
func TestCreateRefusesNothingToMake(t *testing.T) {
	r := repoOf(t, map[string]string{"README.md": "# Notes\n"})
	w := newCWorld(t, r)
	out, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server})
	if err == nil {
		raw, _ := json.Marshal(out)
		t.Fatalf("made an app with nothing in it: %s", raw)
	}
	if !strings.Contains(err.Error(), "nothing to make") {
		t.Fatalf("err = %v", err)
	}
}

// The files Railpack builds from beyond the common ones still make a
// Railpack part (#1686 review).
func TestMoreRailpackMarkers(t *testing.T) {
	for _, f := range []string{"go.work", "gleam.toml", "CMakeLists.txt", "meson.build", "uv.lock"} {
		p := readAs(t, repoOf(t, map[string]string{f: "x\n", "README.md": "# x\n"}), "acme/shop", "")
		if len(p.Parts) != 1 || p.Parts[0].Builder != "railpack" {
			t.Errorf("%s: parts = %+v, want a Railpack part", f, p.Parts)
		}
	}
}

// The note on an address variable says what it holds, not a place on the
// page, which had no address below it (#1711).
func TestOwnAddressNoteSaysWhatItIs(t *testing.T) {
	r := repoOf(t, map[string]string{"package.json": "{}", ".env.example": "PUBLIC_URL=\nAPP_URL=http://localhost:3000\n"})
	p := readAs(t, r, "acme/shop", "")
	seen := 0
	defer func() {
		if seen == 0 {
			t.Error("no address variable was read")
		}
	}()
	for _, v := range p.Vars {
		if v.Name == "PUBLIC_URL" || v.Name == "APP_URL" {
			seen++
			if v.Note != "This app's address: its Stackstead address, or the domain you give it" {
				t.Errorf("%s note = %q", v.Name, v.Note)
			}
		}
	}
}

// A repository whose code marker is not on the list is not refused: its
// Railpack part is offered left out, to keep (#1707).
func TestNoCodeOffersRailpackLeftOut(t *testing.T) {
	r := repoOf(t, map[string]string{"README.md": "# Odd\n", "build.zig": "const std = @import(\"std\");\n"})
	p := readAs(t, r, "acme/odd", "")
	if len(p.Parts) != 1 {
		t.Fatalf("parts = %+v, want the Railpack part, left out", p.Parts)
	}
	x := p.Parts[0]
	if x.Kind != KindLeftOut || x.KeepAs != KindBuild || x.Builder != "railpack" || x.Context != "." {
		t.Fatalf("part = %+v, want a Railpack build left out, to keep", x)
	}
	w := strings.Join(p.Warnings, "\n")
	if !strings.Contains(w, "No app code found") || !strings.Contains(w, "Keep "+x.Name+" if Railpack can build") {
		t.Fatalf("warnings %q, want them to say no code was found and that it can be kept", w)
	}
}

// Kept, it is made as a Railpack build; left out, nothing is made (#1707).
func TestCreateKeepsTheRailpackPartLeftOut(t *testing.T) {
	r := repoOf(t, map[string]string{"README.md": "# Odd\n", "build.zig": "x\n"})
	name := readAs(t, r, "iamkingsleyf/happy", "").Parts[0].Name
	w := newCWorld(t, r)
	_, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server})
	if err == nil || !strings.Contains(err.Error(), "nothing to make") {
		t.Fatalf("left out: err = %v, want nothing to make", err)
	}
	// The refusal names the way to go on: keep the Railpack part (#1716).
	if !strings.Contains(err.Error(), "keep "+name+" to try a Railpack build") {
		t.Fatalf("left out: err = %v, want it to say keep %s", err, name)
	}
	if _, err := w.create(CreateInput{Repo: Repo{InstallationID: 1, ID: 2}, ServerID: w.server,
		Parts: []Part{{Name: name, Kind: KindBuild, Public: true, Port: 3000, MemoryMB: 256}}}); err != nil {
		t.Fatal(err)
	}
	var source []byte
	if err := w.pool.QueryRow(context.Background(), `select source from services where name = $1`, name).Scan(&source); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(source), `"railpack"`) {
		t.Fatalf("source %s, want a Railpack build", source)
	}
}

// A top-level Compose file for development does not hide a production one
// with another name further down (#1708).
func TestSniffBesideATopLevelComposeFile(t *testing.T) {
	r := repoOf(t, map[string]string{
		"compose.yml":      "services:\n  app:\n    build: .\n",
		"Dockerfile":       "FROM nginx\n",
		"deploy/stack.yml": "services:\n  app:\n    image: ghcr.io/acme/shop:1\n",
		"mkdocs.yml":       "site_name: Docs\n",
	})
	p := readAs(t, r, "acme/shop", "")
	if p.ComposeFile != "compose.yml" || !slices.Contains(p.ComposeFiles, "deploy/stack.yml") || slices.Contains(p.ComposeFiles, "mkdocs.yml") {
		t.Fatalf("compose %q, files %v, want compose.yml read and deploy/stack.yml offered", p.ComposeFile, p.ComposeFiles)
	}
}

// Many YAML files that are clearly not Compose files (a Rails app's config
// and locales) do not use up the files read before the Compose file (#1713).
func TestSniffCapReachesTheComposeFile(t *testing.T) {
	files := map[string]string{
		"Gemfile":          "source 'https://rubygems.org'\n",
		"docker/stack.yml": "services:\n  app:\n    image: ghcr.io/acme/shop:1\n",
		"pnpm-lock.yaml":   "lockfileVersion: '9.0'\n",
	}
	for i := range 2 * maxSniffed {
		files[fmt.Sprintf("config/a%02d.yml", i)] = "x: 1\n"
		files[fmt.Sprintf("config/locales/l%02d.yml", i)] = "en:\n  hi: Hi\n"
	}
	p := readAs(t, repoOf(t, files), "acme/shop", "")
	if !slices.Contains(p.ComposeFiles, "docker/stack.yml") {
		t.Fatalf("compose files = %v, want docker/stack.yml offered", p.ComposeFiles)
	}
}
