// Tests for the workspace's list of deployments.
package api_test

import (
	"testing"
	"time"
)

// The workspace's deployments: newest first, kept to the projects the
// caller is in, and filtered by status.
func TestDeploymentsAPI_WorkspaceListIsScoped(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws

	deployIn := func(project string) (projectID, svcID, depID string) {
		_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": project})
		_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
		_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": project + "-web", "image": "nginx", "tag": "1"})
		code, out := e.do(owner, "POST", base+"/services/"+svc["id"].(string)+"/deploy", map[string]any{"tag": "1.27"})
		if code != 200 {
			t.Fatalf("deploy in %s = %d %v", project, code, out)
		}
		return p["id"].(string), svc["id"].(string), out["deploymentId"].(string)
	}
	booking, _, first := deployIn("booking")
	_, _, second := deployIn("shop")

	code, list := e.do(owner, "GET", base+"/deployments", nil)
	items, _ := list["deployments"].([]any)
	if code != 200 || len(items) != 2 {
		t.Fatalf("owner's list = %d %v", code, list)
	}
	newest := items[0].(map[string]any)
	if newest["id"] != second || newest["projectName"] != "shop" || newest["environmentName"] != "production" {
		t.Fatalf("newest = %v", newest)
	}
	if names, _ := newest["serviceNames"].([]any); len(names) != 1 || names[0] != "shop-web" {
		t.Fatalf("service names = %v", newest["serviceNames"])
	}

	dev, devID := e.join(owner, ws, "dev@example.com", "developer")
	e.do(owner, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{booking}})
	_, list = e.do(dev, "GET", base+"/deployments", nil)
	if items, _ := list["deployments"].([]any); len(items) != 1 || items[0].(map[string]any)["id"] != first {
		t.Fatalf("limited member's list = %v", list)
	}

	// No helper is connected: both deploys fail at their first step.
	for range 100 {
		_, list = e.do(owner, "GET", base+"/deployments?status=failed", nil)
		if items, _ := list["deployments"].([]any); len(items) == 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if items, _ := list["deployments"].([]any); len(items) != 2 {
		t.Fatalf("failed = %v", list)
	}
	if _, list = e.do(owner, "GET", base+"/deployments?status=running", nil); len(list["deployments"].([]any)) != 0 {
		t.Fatalf("running = %v", list)
	}
	if code, _ := e.do(owner, "GET", base+"/deployments?status=sideways", nil); code != 422 {
		t.Fatalf("unknown status = %d, want 422", code)
	}
}
