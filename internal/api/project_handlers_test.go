// Tests for the projects, environments and services API, including project
// access for members limited to some projects.
package api_test

import (
	"testing"
)

func TestProjectAPI_CreateListAndLimitedMember404(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws

	code, a := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Booking"})
	if code != 201 {
		t.Fatalf("create project = %d %v", code, a)
	}
	_, b := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Shop"})
	code, env := e.do(owner, "POST", base+"/projects/"+a["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	if code != 201 {
		t.Fatalf("create environment = %d %v", code, env)
	}
	code, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services",
		map[string]any{"name": "booking-api", "image": "ghcr.io/org/booking-api", "tag": "v1", "settings": map[string]any{"port": 3000}})
	if code != 201 {
		t.Fatalf("create service = %d %v", code, svc)
	}
	_, shopEnv := e.do(owner, "POST", base+"/projects/"+b["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, shopSvc := e.do(owner, "POST", base+"/environments/"+shopEnv["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx"})

	code, list := e.do(owner, "GET", base+"/projects", nil)
	items, _ := list["projects"].([]any)
	if code != 200 || len(items) != 2 {
		t.Fatalf("list = %d %v", code, list)
	}
	first := items[0].(map[string]any)
	envs := first["environments"].([]any)
	if first["name"] != "Booking" || len(envs) != 1 || envs[0].(map[string]any)["serverName"] != "main-01" {
		t.Fatalf("first project = %v", first)
	}
	if svcs := envs[0].(map[string]any)["services"].([]any); len(svcs) != 1 || svcs[0].(map[string]any)["name"] != "booking-api" {
		t.Fatalf("services = %v", svcs)
	}

	dev, devID := e.join(owner, ws, "dev@example.com", "developer")
	if code, out := e.do(owner, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{a["id"].(string)}}); code != 200 {
		t.Fatalf("limit member = %d %v", code, out)
	}
	_, list = e.do(dev, "GET", base+"/projects", nil)
	if items := list["projects"].([]any); len(items) != 1 || items[0].(map[string]any)["name"] != "Booking" {
		t.Fatalf("limited member list = %v", list)
	}
	if code, _ := e.do(dev, "GET", base+"/services/"+shopSvc["id"].(string), nil); code != 404 {
		t.Fatalf("limited member reading another project's service = %d, want 404", code)
	}
	if code, _ := e.do(dev, "POST", base+"/environments/"+shopEnv["id"].(string)+"/services", map[string]any{"name": "x", "image": "nginx"}); code != 404 {
		t.Fatalf("limited member adding to another project = %d, want 404", code)
	}
	code, got := e.do(dev, "GET", base+"/services/"+svc["id"].(string), nil)
	if code != 200 || got["name"] != "booking-api" || got["settings"].(map[string]any)["port"].(float64) != 3000 {
		t.Fatalf("own project's service = %d %v", code, got)
	}
	if code, out := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "ss-x", "image": "nginx"}); code != 422 {
		t.Fatalf("reserved name = %d %v, want 422", code, out)
	}
}
