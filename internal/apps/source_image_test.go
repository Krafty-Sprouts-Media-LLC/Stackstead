package apps

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
)

// look answers every image with cfg, and remembers what it was asked.
func look(cfg registry.ImageConfig, err error, asked *[]string) ImageLook {
	return func(_ context.Context, image string) (registry.ImageConfig, error) {
		if asked != nil {
			*asked = append(*asked, image)
		}
		return cfg, err
	}
}

var kumaConfig = registry.ImageConfig{Ports: []int{3001}, Volumes: []string{"/app/data"}, Platforms: []string{"linux/amd64", "linux/arm64"}, Version: "1.23.16"}

func readImg(t *testing.T, image string, l ImageLook) Proposal {
	t.Helper()
	p, err := ReadSource(context.Background(), Source{Kind: "image", Image: image}, l)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// An image is one part, on the port its registry says, with the folders it
// keeps data in as volumes, and watching its tag's line.
func TestReadImageUptimeKuma(t *testing.T) {
	var asked []string
	p := readImg(t, "louislam/uptime-kuma:1", look(kumaConfig, nil, &asked))
	if !slices.Equal(asked, []string{"louislam/uptime-kuma:1"}) {
		t.Fatalf("asked %v", asked)
	}
	if len(p.Parts) != 1 || p.NeedPort {
		t.Fatalf("parts = %+v, needPort %v", p.Parts, p.NeedPort)
	}
	x := p.Parts[0]
	if x.Name != "uptime-kuma" || x.Kind != KindImage || !x.Public || x.Port != 3001 || x.Image != "louislam/uptime-kuma" || x.Tag != "1" {
		t.Fatalf("part = %+v", x)
	}
	vols := x.Planned.Settings.Volumes
	if len(vols) != 1 || vols[0].Path != "/app/data" || vols[0].Name != "uptime-kuma-data" {
		t.Fatalf("volumes = %+v", vols)
	}
	if p.Name != "Uptime Kuma" {
		t.Fatalf("name = %q", p.Name)
	}
	if p.Watch == nil || p.Watch.Pattern != "1.*" || p.Watch.Line != "1.x" {
		t.Fatalf("watch = %+v", p.Watch)
	}
	if p.Source == nil || p.Source.Kind != "image" || p.Source.Image != "louislam/uptime-kuma:1" {
		t.Fatalf("source = %+v", p.Source)
	}
	said := found(p)
	for _, want := range []string{"The image `louislam/uptime-kuma:1` on Docker Hub", "Version `1.23.16` today; `:1` follows new 1.x versions", "port `3001`", "`/app/data`", "Built for amd64 and arm64"} {
		if !strings.Contains(said, want) {
			t.Errorf("found lacks %q:\n%s", want, said)
		}
	}
}

// Review Focus 5: no tag is :latest, said so, and watching is off.
func TestReadImageNoTag(t *testing.T) {
	p := readImg(t, "louislam/uptime-kuma", look(kumaConfig, nil, nil))
	if x := p.Parts[0]; x.Tag != "latest" {
		t.Fatalf("tag = %q", x.Tag)
	}
	if !strings.Contains(strings.Join(p.Warnings, "\n"), "changes under you. Name a version, such as `louislam/uptime-kuma:1`") {
		t.Fatalf("warnings = %q", p.Warnings)
	}
	if p.Watch != nil {
		t.Fatalf("watching %+v", p.Watch)
	}
	// A tag that names no version follows none either.
	for _, ref := range []string{"louislam/uptime-kuma:latest", "louislam/uptime-kuma:1-alpine", "louislam/uptime-kuma:1@sha256:" + strings.Repeat("a", 64)} {
		if p := readImg(t, ref, look(kumaConfig, nil, nil)); p.Watch != nil {
			t.Fatalf("%s: watching %+v", ref, p.Watch)
		}
	}
	for ref, line := range map[string]string{"x/y:v2": "v2.*", "x/y:1.2": "1.2.*", "x/y:1.2.3": "1.2.*"} {
		if p := readImg(t, ref, look(kumaConfig, nil, nil)); p.Watch == nil || p.Watch.Pattern != line {
			t.Fatalf("%s: watch %+v, want %s", ref, p.Watch, line)
		}
	}
}

// Review Focus 1: a registry that is down, limiting reads, asking for a
// login or without the image never gives a guessed port: the page is asked
// for it, and says which it was.
func TestReadImageRegistryFails(t *testing.T) {
	for name, c := range map[string]struct {
		err  error
		says string
	}{
		"not found":    {registry.ErrNotFound, "cannot be found on Docker Hub"},
		"login":        {registry.ErrAuth, "asked for a login"},
		"rate limited": {registry.ErrRateLimited, "limiting how often Stackstead may read it"},
		"down":         {errors.New("dial tcp: connection refused"), "could not read Docker Hub just now"},
	} {
		p := readImg(t, "louislam/uptime-kuma:1", look(registry.ImageConfig{}, c.err, nil))
		if p.Parts[0].Port != 0 || p.Parts[0].Public {
			t.Fatalf("%s: a port was guessed: %+v", name, p.Parts[0])
		}
		w := strings.Join(p.Warnings, "\n")
		if !strings.Contains(w, c.says) || strings.Contains(w, "Say which port") || p.NeedPort {
			t.Fatalf("%s: a port box is offered that cannot work: needPort %v, warnings = %q", name, p.NeedPort, p.Warnings)
		}
		if len(p.Parts[0].Planned.Settings.Volumes) != 0 {
			t.Fatalf("%s: volumes were made up: %+v", name, p.Parts[0].Planned.Settings.Volumes)
		}
		if strings.Contains(w, "connection refused") {
			t.Fatalf("%s: the technical error is shown: %q", name, w)
		}
	}
	// A registry that answers but says no port: also asked for, never 3000.
	p := readImg(t, "lib/silent:1", look(registry.ImageConfig{}, nil, nil))
	if !p.NeedPort || p.Parts[0].Port != 0 {
		t.Fatalf("silent image: %+v", p.Parts[0])
	}
	// No registry reader at all: the same.
	p = readImg(t, "lib/silent:1", nil)
	if p.NeedPort || p.Parts[0].Port != 0 || p.unread == nil {
		t.Fatalf("no reader: %+v", p.Parts[0])
	}
}

// A port among several is the web one (80 first), said.
func TestReadImageManyPorts(t *testing.T) {
	p := readImg(t, "lib/web:1", look(registry.ImageConfig{Ports: []int{8080, 80}}, nil, nil))
	if p.Parts[0].Port != 80 || p.NeedPort || !strings.Contains(strings.Join(p.Warnings, "\n"), "listens on 8080, 80; port 80 is used") {
		t.Fatalf("part = %+v, warnings %q", p.Parts[0], p.Warnings)
	}
}

// What is typed is an image name and nothing else: it can never write
// another line of the file it is read as.
func TestReadImageIsOnlyAName(t *testing.T) {
	for _, typed := range []string{"", "  ", "x\n    privileged: true", "a b", "nginx:1\n  evil: {image: x}", "https://x.io/a", "UPPER/Case:1", "a@b", strings.Repeat("a", 300), "x:1 # c"} {
		_, err := ReadSource(context.Background(), Source{Kind: "image", Image: typed}, look(kumaConfig, nil, nil))
		var inv *actions.InvalidError
		if !errors.As(err, &inv) {
			t.Errorf("%q: err = %v", typed, err)
		}
	}
	// An image config with a folder that is no plain path is not mounted.
	// A folder that only needs tidying (/b/, /a/../b) is kept as /b; one that
	// cannot be kept is said, never silently dropped.
	cfg := registry.ImageConfig{Ports: []int{80}, Volumes: []string{"/ok", "relative", "/a:/etc", "/", "/with space", "/a/../b", "/dup/ok", "/b/"}}
	p := readImg(t, "lib/x:1", look(cfg, nil, nil))
	var got []string
	for _, v := range p.Parts[0].Planned.Settings.Volumes {
		got = append(got, fmt.Sprintf("%s=%s", v.Name, v.Path))
	}
	if !slices.Equal(got, []string{"x-ok=/ok", "x-b=/b", "x-ok-2=/dup/ok"}) {
		t.Fatalf("volumes = %v", got)
	}
	if f := found(p); !strings.Contains(f, "`/ok`") || !strings.Contains(f, "`/b`") || strings.Contains(f, "/with space") || strings.Contains(f, "relative") {
		t.Fatalf("found lists what is not kept: %q", f)
	}
	if w := strings.Join(p.Warnings, "\n"); !strings.Contains(w, "cannot keep") || !strings.Contains(w, "/with space") || !strings.Contains(w, "relative") {
		t.Fatalf("warnings = %q", w)
	}
}

// A private registry image on a host other than Docker Hub is named so.
func TestReadImageOnAnotherRegistry(t *testing.T) {
	p := readImg(t, "ghcr.io/plausible/community-edition:v3.0.1", look(registry.ImageConfig{Ports: []int{8000}}, nil, nil))
	if x := p.Parts[0]; x.Image != "ghcr.io/plausible/community-edition" || x.Tag != "v3.0.1" || x.Name != "community-edition" {
		t.Fatalf("part = %+v", x)
	}
	if !strings.Contains(found(p), "on ghcr.io") {
		t.Fatalf("found = %q", p.Found)
	}
}
