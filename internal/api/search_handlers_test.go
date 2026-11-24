// Tests for searching a workspace: grouped, capped, kept to what the caller
// may see, and never a variable's value.
package api_test

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

type searchFixture struct {
	e                *env
	owner            *http.Client
	ws, base         string
	shopEnv, shopSvc string
	bookEnv, bookSvc string
	shopID           string
}

func newSearchFixture(t *testing.T) searchFixture {
	t.Helper()
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws
	mk := func(project, svc string) (projectID, envID, svcID string) {
		_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": project})
		_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv.String()})
		_, s := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": svc, "image": "nginx", "tag": "1", "settings": map[string]any{"port": 80}})
		return p["id"].(string), env["id"].(string), s["id"].(string)
	}
	f := searchFixture{e: e, owner: owner, ws: ws, base: base}
	f.shopID, f.shopEnv, f.shopSvc = mk("Shop", "shop-web")
	_, f.bookEnv, f.bookSvc = mk("Booking", "booking-api")
	return f
}

func (f searchFixture) search(c *http.Client, q string) (int, map[string]any) {
	return f.e.do(c, "GET", f.base+"/search?q="+url.QueryEscape(q), nil)
}

func group(out map[string]any, kind string) (total int, labels []string) {
	gs, _ := out["groups"].([]any)
	for _, g := range gs {
		m := g.(map[string]any)
		if m["kind"] != kind {
			continue
		}
		for _, it := range m["items"].([]any) {
			labels = append(labels, it.(map[string]any)["label"].(string))
		}
		return int(m["total"].(float64)), labels
	}
	return 0, nil
}

func TestSearch_GroupsAndCaps(t *testing.T) {
	f := newSearchFixture(t)
	for i := 1; i <= 7; i++ {
		f.e.do(f.owner, "POST", f.base+"/environments/"+f.shopEnv+"/services", map[string]any{"name": fmt.Sprintf("api-%d", i), "image": "nginx"})
	}
	code, out := f.search(f.owner, "api")
	total, labels := group(out, "services")
	if code != 200 || total != 8 || len(labels) != 5 {
		t.Fatalf("services group = %d, %d total, %v", code, total, labels)
	}
	if labels[0] != "booking-api" && !strings.HasPrefix(labels[0], "api-") {
		t.Fatalf("first label %q", labels[0])
	}
	if total, labels := group(out, "projects"); total != 0 || len(labels) != 0 {
		t.Fatalf("projects matched %v", labels)
	}
	if _, labels := group(f.mustSearch(t, "shop"), "projects"); len(labels) != 1 || labels[0] != "Shop" {
		t.Fatalf("projects for shop = %v", labels)
	}
}

func (f searchFixture) mustSearch(t *testing.T, q string) map[string]any {
	t.Helper()
	code, out := f.search(f.owner, q)
	if code != 200 {
		t.Fatalf("search %q = %d %v", q, code, out)
	}
	return out
}

func TestSearch_ScopedToTheCallersProjects(t *testing.T) {
	f := newSearchFixture(t)
	f.e.do(f.owner, "POST", f.base+"/environments/"+f.bookEnv+"/variables", map[string]any{"name": "BOOKING_KEY", "value": "x"})
	dev, devID := f.e.join(f.owner, f.ws, "dev@example.com", "developer")
	f.e.do(f.owner, "PUT", f.base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{f.shopID}})
	_, out := f.search(dev, "booking")
	for _, kind := range []string{"services", "projects", "variables", "deployments"} {
		if total, labels := group(out, kind); total != 0 {
			t.Fatalf("a member limited to Shop found %s: %v", kind, labels)
		}
	}
	if _, labels := group(out, "people"); len(labels) != 0 {
		t.Fatalf("people for booking = %v", labels)
	}
	if _, labels := group(f.mustSearch(t, "booking"), "services"); len(labels) != 1 {
		t.Fatalf("the owner should find booking-api: %v", labels)
	}
}

func TestSearch_VariableValuesNeverReturned(t *testing.T) {
	f := newSearchFixture(t)
	f.e.do(f.owner, "POST", f.base+"/environments/"+f.shopEnv+"/variables", map[string]any{"name": "APP_KEY", "value": "zebra-secret", "secret": true})
	if total, _ := group(f.mustSearch(t, "zebra"), "variables"); total != 0 {
		t.Fatal("a variable was found by its value")
	}
	out := f.mustSearch(t, "app_k")
	total, labels := group(out, "variables")
	if total != 1 || labels[0] != "APP_KEY" {
		t.Fatalf("variables = %d %v", total, labels)
	}
	if body := fmt.Sprint(out); strings.Contains(body, "zebra") {
		t.Fatalf("the value leaked: %s", body)
	}
}

func TestSearch_ExactCommitAndAddress(t *testing.T) {
	f := newSearchFixture(t)
	_, out := f.e.do(f.owner, "POST", f.base+"/services/"+f.shopSvc+"/deploy", map[string]any{"tag": "1.27"})
	dep := out["deploymentId"].(string)
	if _, err := f.e.deps.Pool.Exec(context.Background(), `update deployments set commit_sha = $2, commit_message = 'Add loyalty points' where id = $1`,
		dep, "e5d9a40c1b2a3f4e5d6c7b8a9f0e1d2c3b4a5f6e"); err != nil {
		t.Fatal(err)
	}
	got := f.mustSearch(t, "e5d9a40")
	if ex, _ := got["exact"].(map[string]any); ex == nil || ex["kind"] != "deployment" || ex["id"] != dep {
		t.Fatalf("exact for a commit = %v", got["exact"])
	}
	if _, labels := group(f.mustSearch(t, "loyalty"), "deployments"); len(labels) != 1 || labels[0] != "Add loyalty points" {
		t.Fatalf("deployments by message = %v", labels)
	}
	if code, out := f.e.do(f.owner, "POST", f.base+"/services/"+f.shopSvc+"/domains", map[string]any{"host": "shop.example.com"}); code != 201 {
		t.Fatalf("add domain = %d %v", code, out)
	}
	got = f.mustSearch(t, "shop.example.com")
	if ex, _ := got["exact"].(map[string]any); ex == nil || ex["kind"] != "address" || ex["id"] != f.shopSvc {
		t.Fatalf("exact for an address = %v", got["exact"])
	}
}

func TestSearch_ShortQueryRefused(t *testing.T) {
	f := newSearchFixture(t)
	if code, _ := f.search(f.owner, "a"); code != 422 {
		t.Fatalf("one letter = %d, want 422", code)
	}
}

// A viewer is never led to a page they may not open: no variables (Setup is
// for developers), and an address opens its service's overview.
func TestSearch_ViewerNeverLedToARefusal(t *testing.T) {
	f := newSearchFixture(t)
	f.e.do(f.owner, "POST", f.base+"/environments/"+f.shopEnv+"/variables", map[string]any{"name": "SHOP_KEY", "value": "x"})
	if code, out := f.e.do(f.owner, "POST", f.base+"/services/"+f.shopSvc+"/domains", map[string]any{"host": "shop.example.com"}); code != 201 {
		t.Fatalf("add domain = %d %v", code, out)
	}
	viewer, _ := f.e.join(f.owner, f.ws, "viewer@example.com", "viewer")
	_, out := f.search(viewer, "shop")
	if total, labels := group(out, "variables"); total != 0 {
		t.Fatalf("a viewer found variables: %v", labels)
	}
	_, out = f.search(viewer, "shop.example.com")
	ex, _ := out["exact"].(map[string]any)
	// A part opens as a tab of its app, with the part chosen; a viewer gets its Deployments.
	// With names (issue 453): /<workspace>/apps/<app>/deployments?...&part=<its name>.
	if to, _ := ex["to"].(string); ex == nil || strings.HasPrefix(to, "/w/") || !strings.Contains(to, "/apps/") ||
		!strings.Contains(to, "/deployments?") || !strings.Contains(to, "part=shop-web") {
		t.Fatalf("a viewer's exact address = %v", out["exact"])
	}
	if strings.Contains(fmt.Sprint(out), "/domains") {
		t.Fatalf("a viewer was sent to Domains: %v", out)
	}
}

// A database is a part of its app (ruling 2026-11-24): search opens it on its
// app's Settings tab with the part chosen, or Metrics for a viewer, never a
// Databases page.
func TestSearch_DatabaseOpensOnItsApp(t *testing.T) {
	f := newSearchFixture(t)
	if code, out := f.e.do(f.owner, "POST", f.base+"/environments/"+f.shopEnv+"/databases", map[string]any{"name": "shop-db", "engine": "postgres", "version": "18"}); code != 201 && code != 200 {
		t.Fatalf("create database = %d %v", code, out)
	}
	toOf := func(c *http.Client) string {
		_, out := f.search(c, "shop-db")
		for _, g := range out["groups"].([]any) {
			m := g.(map[string]any)
			if m["kind"] != "databases" {
				continue
			}
			for _, it := range m["items"].([]any) {
				return it.(map[string]any)["to"].(string)
			}
		}
		return ""
	}
	if to := toOf(f.owner); !strings.Contains(to, "/apps/shop/settings?") || !strings.Contains(to, "part=shop-db") || strings.Contains(to, "/databases") {
		t.Fatalf("owner's database link = %q", to)
	}
	viewer, _ := f.e.join(f.owner, f.ws, "viewer@example.com", "viewer")
	if to := toOf(viewer); !strings.Contains(to, "/apps/shop/metrics?") || !strings.Contains(to, "part=shop-db") {
		t.Fatalf("viewer's database link = %q", to)
	}
}
