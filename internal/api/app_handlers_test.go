// Tests for Add an app's routes (plan Task 4): who may use them, and a
// repository GitHub does not share.
package api_test

import (
	"testing"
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
