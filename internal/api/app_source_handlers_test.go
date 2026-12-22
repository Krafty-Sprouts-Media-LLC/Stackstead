// Tests for Add an app's proposal from an image or a pasted Compose file
// (#192): who may ask, that no GitHub is needed, and what it answers.
package api_test

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
)

func plausible(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("../apps/testdata/plausible/compose.yml")
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// A pasted Compose file is read with no GitHub installation anywhere: its
// parts, the servers it fits and the files it asks for.
func TestSourceProposalCompose(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	seen := time.Now()
	e.addServer(t, ws, "apps-01", &seen)
	var n int
	if err := e.deps.Pool.QueryRow(context.Background(), `select count(*) from github_installations`).Scan(&n); err != nil || n != 0 {
		t.Fatalf("installations = %d, %v", n, err)
	}
	path := "/api/v1/workspaces/" + ws + "/apps/proposal/source"
	// The design's flat body, and the plan's nested one, are the same read.
	for name, body := range map[string]map[string]any{
		"flat":   {"kind": "compose", "file": plausible(t)},
		"nested": {"source": map[string]any{"kind": "compose", "file": plausible(t)}},
	} {
		code, out := e.do(owner, "POST", path, body)
		if code != 200 {
			t.Fatalf("%s: %d %v", name, code, out)
		}
		p, _ := out["proposal"].(map[string]any)
		if parts, _ := p["parts"].([]any); len(parts) != 3 {
			t.Fatalf("%s: parts = %v", name, p["parts"])
		}
		// Its ClickHouse is one Stackstead runs, which uses none of the
		// files its service mounts: none is asked for (#2074).
		if need, _ := p["needFiles"].([]any); len(need) != 0 {
			t.Fatalf("%s: needFiles = %v", name, p["needFiles"])
		}
		if servers, _ := out["servers"].([]any); len(servers) != 1 {
			t.Fatalf("%s: servers = %v", name, out["servers"])
		}
		if _, ok := out["takenNames"]; !ok || p["name"] != "Plausible" {
			t.Fatalf("%s: %v", name, out)
		}
	}
	// The name a person typed is kept; a taken one is made free by the
	// server's own rule, as for a repository.
	code, out := e.do(owner, "POST", path, map[string]any{"kind": "compose", "file": plausible(t), "name": "Stats"})
	if p, _ := out["proposal"].(map[string]any); code != 200 || p["name"] != "Stats" {
		t.Fatalf("typed name: %d %v", code, out)
	}
}

// An image is read through the registry reader with the workspace's id; one
// the registry cannot answer asks for the port.
func TestSourceProposalImage(t *testing.T) {
	var asked uuid.UUID
	fail := false
	e := newEnvWith(t, func(d *api.Deps) {
		d.ImageConfig = func(_ context.Context, ws uuid.UUID, _ string, _ string) (registry.ImageConfig, error) {
			asked = ws
			if fail {
				return registry.ImageConfig{}, registry.ErrRateLimited
			}
			return registry.ImageConfig{Ports: []int{3001}, Volumes: []string{"/app/data"}}, nil
		}
	})
	owner, ws := e.admin()
	path := "/api/v1/workspaces/" + ws + "/apps/proposal/source"
	code, out := e.do(owner, "POST", path, map[string]any{"kind": "image", "image": "louislam/uptime-kuma:1"})
	p, _ := out["proposal"].(map[string]any)
	if code != 200 || asked.String() != ws || p["name"] != "Uptime Kuma" || p["needPort"] != nil {
		t.Fatalf("image: %d %v (asked %s)", code, out, asked)
	}
	if w, _ := p["watch"].(map[string]any); w["pattern"] != "1.*" || w["line"] != "1.x" {
		t.Fatalf("watch = %v", p["watch"])
	}
	fail = true
	code, out = e.do(owner, "POST", path, map[string]any{"kind": "image", "image": "louislam/uptime-kuma:1"})
	p, _ = out["proposal"].(map[string]any)
	if ws, _ := p["warnings"].([]any); code != 200 || p["needPort"] != nil || len(ws) == 0 {
		t.Fatalf("rate limited: %d %v", code, out)
	}
	// No registry reader on this control server: the same, never a guess.
	e2 := newEnvWith(t, nil)
	owner2, ws2 := e2.admin()
	code, out = e2.do(owner2, "POST", "/api/v1/workspaces/"+ws2+"/apps/proposal/source", map[string]any{"kind": "image", "image": "nginx:1"})
	if p, _ := out["proposal"].(map[string]any); code != 200 || p["needPort"] != nil || p["warnings"] == nil {
		t.Fatalf("no reader: %d %v", code, out)
	}
}

// Owners and admins only, as for GitHub: a developer or a viewer is refused
// before anything is read.
func TestSourceProposalRole(t *testing.T) {
	read := false
	e := newEnvWith(t, func(d *api.Deps) {
		d.ImageConfig = func(context.Context, uuid.UUID, string, string) (registry.ImageConfig, error) {
			read = true
			return registry.ImageConfig{}, errors.New("read")
		}
	})
	owner, ws := e.admin()
	path := "/api/v1/workspaces/" + ws + "/apps/proposal/source"
	for _, role := range []string{"developer", "viewer"} {
		c, _ := e.join(owner, ws, role+"@example.com", role)
		for _, body := range []map[string]any{{"kind": "compose", "file": plausible(t)}, {"kind": "image", "image": "nginx:1"}} {
			if code, _ := e.do(c, "POST", path, body); code != 403 {
				t.Fatalf("%s = %d, want 403", role, code)
			}
		}
	}
	if read {
		t.Fatal("a refused person made the control server read a registry")
	}
	if code, _ := e.do(owner, "POST", path, map[string]any{"kind": "image", "image": "nginx:1"}); code != 200 {
		t.Fatalf("owner = %d", code)
	}
}

// Review Focus 2: a body that cannot be read says so in plain words.
func TestSourceProposalBadBody(t *testing.T) {
	e := newEnvWith(t, nil)
	owner, ws := e.admin()
	path := "/api/v1/workspaces/" + ws + "/apps/proposal/source"
	for name, body := range map[string]map[string]any{
		"unknown kind":  {"kind": "zip", "file": "x"},
		"no kind":       {"file": plausible(t)},
		"empty file":    {"kind": "compose", "file": ""},
		"blank file":    {"kind": "compose", "file": " \n "},
		"not yaml":      {"kind": "compose", "file": "not: [yaml"},
		"no services":   {"kind": "compose", "file": "version: '3'\n"},
		"empty image":   {"kind": "image", "image": ""},
		"image is yaml": {"kind": "image", "image": "x\n    privileged: true"},
		"file escapes":  {"kind": "compose", "file": plausible(t), "files": map[string]string{"../../etc/passwd": "x"}},
	} {
		code, out := e.do(owner, "POST", path, body)
		msg, _ := out["error"].(map[string]any)
		if code != 422 || msg["message"] == nil || msg["message"] == "" {
			t.Errorf("%s: %d %v", name, code, out)
		}
	}
}
