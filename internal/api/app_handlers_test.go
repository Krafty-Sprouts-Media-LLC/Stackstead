// Tests for Add an app's routes (plan Task 4): who may use them, and a
// repository GitHub does not share.
package api_test

import (
	"context"
	"testing"

	"github.com/google/uuid"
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
