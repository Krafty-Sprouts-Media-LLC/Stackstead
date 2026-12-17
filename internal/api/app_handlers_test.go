// Tests for Add an app's routes (plan Task 4): who may use them, and a
// repository GitHub does not share.
package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
)

func TestAppsAPI_RolesAndUnsharedRepository(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	base := "/api/v1/workspaces/" + ws
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "POST", base+"/apps", map[string]any{}); code != 403 {
		t.Fatalf("viewer making an app = %d, want 403", code)
	}
	if code, _ := e.do(viewer, "GET", base+"/apps/proposal?installationId=1&repoId=2", nil); code != 403 {
		t.Fatalf("viewer reading a proposal = %d, want 403", code)
	}
	code, out := e.do(owner, "GET", base+"/apps/proposal?installationId=1&repoId=2", nil)
	msg, _ := out["error"].(map[string]any)
	if code != 422 || msg["message"] != "GitHub does not share that repository with Stackstead. Share it with the Stack-Stead app on GitHub, then try again." {
		t.Fatalf("unshared repository = %d %v", code, out)
	}
}

// An app's To do and exceptions (the app standard): listed, and ticked off
// by a developer, not a viewer.
func TestAppsAPI_Notes(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	proj, _, _, _ := e.project(t, owner, ws)
	ctx := context.Background()
	note := uuid.Must(uuid.NewV7())
	if _, err := e.deps.Pool.Exec(ctx, `insert into project_notes (id, project_id, kind, text) values ($1, $2, 'todo', 'Set cache headers in the app'), ($3, $2, 'exception', 'Runs its own nginx')`,
		note, proj, uuid.Must(uuid.NewV7())); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + ws
	code, out := e.do(owner, "GET", base+"/projects/"+proj+"/notes", nil)
	if notes, _ := out["notes"].([]any); code != 200 || len(notes) != 2 {
		t.Fatalf("notes = %d %v", code, out)
	}
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "PUT", base+"/notes/"+note.String(), map[string]any{"done": true}); code != 403 {
		t.Fatalf("viewer ticking = %d, want 403", code)
	}
	if code, out := e.do(owner, "PUT", base+"/notes/"+note.String(), map[string]any{"done": true}); code != 200 {
		t.Fatalf("ticking = %d %v", code, out)
	}
	var done bool
	_ = e.deps.Pool.QueryRow(ctx, `select done_at is not null from project_notes where id = $1`, note).Scan(&done)
	if !done {
		t.Fatal("not ticked off")
	}
}

// Image port lookup is for developers and up: a viewer must not make the
// control server talk to a registry (issue 501).
func TestImagePort_DevelopersOnly(t *testing.T) {
	e := newEnvWith(t, func(d *api.Deps) {
		d.ImagePorts = func(_ context.Context, _ uuid.UUID, _ string, _ string) ([]int, error) {
			return []int{80}, nil
		}
	})
	owner, ws := e.admin()
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	path := "/api/v1/workspaces/" + ws + "/images/port?image=nginx&tag=latest"
	if code, _ := e.do(viewer, "GET", path, nil); code != 403 {
		t.Fatalf("viewer = %d, want 403", code)
	}
	code, out := e.do(dev, "GET", path, nil)
	if code != 200 || out["port"] != float64(80) || out["found"] != true {
		t.Fatalf("developer = %d %v", code, out)
	}
}

// Add an app proposes the image's own port, and 3000 only when the image
// says nothing (issue 454).
func TestImagePort_FromTheImage(t *testing.T) {
	asked := ""
	e := newEnvWith(t, func(d *api.Deps) {
		d.ImagePorts = func(_ context.Context, _ uuid.UUID, image string, _ string) ([]int, error) {
			asked = image
			switch image {
			case "nginx:latest":
				return []int{80}, nil
			case "ghcr.io/acme/multi:1":
				return []int{80, 443, 8080}, nil
			case "ghcr.io/acme/api:1":
				return []int{8080, 9090}, nil
			case "ghcr.io/acme/private:1":
				return nil, errors.New("refused")
			}
			return nil, nil
		}
	})
	c, ws := e.admin()
	for _, tc := range []struct {
		q     string
		port  float64
		found bool
	}{
		{"image=nginx&tag=latest", 80, true},
		{"image=ghcr.io/acme/multi&tag=1", 80, true},
		{"image=ghcr.io/acme/api&tag=1", 8080, true},
		{"image=ghcr.io/acme/silent&tag=1", 3000, false},
		{"image=ghcr.io/acme/private&tag=1", 3000, false},
	} {
		code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/images/port?"+tc.q, nil)
		if code != 200 || out["port"] != tc.port || out["found"] != tc.found || out["note"] == "" {
			t.Errorf("%s: %d %v", tc.q, code, out)
		}
	}
	if asked != "ghcr.io/acme/private:1" {
		t.Fatalf("asked for %q", asked)
	}
	if code, _ := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/images/port", nil); code != 422 {
		t.Fatalf("no image: %d", code)
	}
}

// The images a part's workflows push are read from GitHub with the
// installation's calls: developers and up only (#887 review).
func TestPushedImages_DevelopersOnly(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "GET", "/api/v1/workspaces/"+ws+"/services/"+uuid.NewString()+"/pushed-images", nil); code != 403 {
		t.Fatalf("viewer = %d, want 403", code)
	}
}

// Cancel on Add an app's first deploy takes back only an app made there by
// the same person that never ran (#1005): a project made otherwise stays,
// and a viewer cannot ask.
func TestAppsAPI_CancelNew(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	proj, _, _, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "POST", base+"/apps/"+proj+"/cancel", map[string]any{}); code != 403 {
		t.Fatalf("viewer cancelling = %d, want 403", code)
	}
	code, out := e.do(owner, "POST", base+"/apps/"+proj+"/cancel", map[string]any{})
	if code != 200 || out["removed"] != false {
		t.Fatalf("cancel = %d %v", code, out)
	}
	var n int
	_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from projects where id = $1`, proj).Scan(&n)
	if n != 1 {
		t.Fatal("a project not made on Add an app was removed")
	}
}

// The port lookup reads the image for the platform of the server it is
// asked for (#1924), and for any platform when none is given.
func TestImagePort_ReadForTheServersPlatform(t *testing.T) {
	var got []string
	e := newEnvWith(t, func(d *api.Deps) {
		d.ImagePorts = func(_ context.Context, _ uuid.UUID, _ string, platform string) ([]int, error) {
			got = append(got, platform)
			return []int{80}, nil
		}
	})
	c, ws := e.admin()
	srv := e.addServer(t, ws, "arm-01", nil)
	if _, err := e.deps.Pool.Exec(context.Background(), `update servers set arch = 'arm64' where id = $1`, srv); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + ws + "/images/port?image=nginx&tag=1"
	for _, q := range []string{"", "&server=" + srv.String(), "&server=not-an-id"} {
		if code, _ := e.do(c, "GET", base+q, nil); code != 200 {
			t.Fatalf("%q: %d", q, code)
		}
	}
	if len(got) != 3 || got[0] != "" || got[1] != "linux/arm64" || got[2] != "" {
		t.Fatalf("platforms %q", got)
	}
}
