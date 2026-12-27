// Tests for the projects, environments and services API, including project
// access for members limited to some projects.
package api_test

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"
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
	if v, ok := envs[0].(map[string]any)["liveSince"]; !ok || v != nil {
		t.Fatalf("liveSince of an app never deployed = %v (there: %v), want null", v, ok)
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

func TestVariablesAPI_SecretNeverReturned(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Booking"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	envBase := base + "/environments/" + env["id"].(string)
	_, svc := e.do(owner, "POST", envBase+"/services", map[string]any{"name": "web", "image": "nginx"})

	code, v := e.do(owner, "POST", envBase+"/variables", map[string]any{"name": "STRIPE_KEY", "value": "sk_live_hidden", "secret": true, "serviceId": svc["id"]})
	if code != 200 {
		t.Fatalf("set = %d %v", code, v)
	}
	e.do(owner, "POST", envBase+"/variables", map[string]any{"name": "APP_ENV", "value": "production"})
	// A value made from the secret through a reference is not shown either.
	e.do(owner, "POST", envBase+"/variables", map[string]any{"name": "STRIPE_URL", "value": "https://api.example?key=${STRIPE_KEY}", "expand": true, "serviceId": svc["id"]})
	for _, path := range []string{envBase + "/variables", base + "/services/" + svc["id"].(string) + "/variables"} {
		if raw := e.raw(owner, path); strings.Contains(raw, "sk_live_hidden") || !strings.Contains(raw, "STRIPE_KEY") || !strings.Contains(raw, `"production"`) {
			t.Fatalf("%s = %s", path, raw)
		}
	}
	code, rev := e.do(owner, "POST", base+"/variables/"+v["id"].(string)+"/reveal", nil)
	if code != 200 || rev["value"] != "sk_live_hidden" {
		t.Fatalf("reveal = %d %v", code, rev)
	}
}

func TestStagedAPI_ListAndDiscard(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Booking"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	envBase := base + "/environments/" + env["id"].(string)
	_, svc := e.do(owner, "POST", envBase+"/services", map[string]any{"name": "web", "image": "nginx"})
	e.do(owner, "POST", envBase+"/variables", map[string]any{"name": "TOKEN", "value": "t0ps3cret", "secret": true})
	if code, out := e.do(owner, "PATCH", base+"/services/"+svc["id"].(string)+"/settings", map[string]any{"settings": map[string]any{"port": 8080}}); code != 200 {
		t.Fatalf("update settings = %d %v", code, out)
	}
	raw := e.raw(owner, envBase+"/staged")
	if !strings.Contains(raw, `"TOKEN"`) || !strings.Contains(raw, `"kind":"service"`) || strings.Contains(raw, "t0ps3cret") {
		t.Fatalf("staged = %s", raw)
	}
	if code, out := e.do(owner, "POST", envBase+"/staged/discard", map[string]any{}); code != 200 || out["pending"].(float64) != 1 {
		t.Fatalf("discard = %d %v (the never-deployed service stays)", code, out)
	}
	for _, path := range []string{"/deployments", "/triggers", "/runs"} {
		if code, _ := e.do(owner, "GET", base+"/services/"+svc["id"].(string)+path, nil); code != 200 {
			t.Fatalf("GET %s = %d", path, code)
		}
	}
}

func TestDeployAPI_StartReadAndCheck(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	e.do(owner, "PUT", base+"/services/"+svc+"/required-vars", map[string]any{"names": []string{"APP_KEY"}})
	code, chk := e.do(owner, "GET", base+"/services/"+svc+"/deploy-check", nil)
	if probs, _ := chk["problems"].([]any); code != 200 || len(probs) != 1 {
		t.Fatalf("check = %d %v", code, chk)
	}
	e.do(owner, "POST", base+"/environments/"+e.envOf(t, owner, ws, svc)+"/variables", map[string]any{"name": "APP_KEY", "value": "x"})
	code, out := e.do(owner, "POST", base+"/services/"+svc+"/deploy", map[string]any{"tag": "1.27"})
	if code != 200 || out["deploymentId"] == nil {
		t.Fatalf("deploy = %d %v", code, out)
	}
	// No helper is connected in this test: the deploy fails at its first step and says why.
	var d map[string]any
	for range 100 {
		_, d = e.do(owner, "GET", base+"/deployments/"+out["deploymentId"].(string), nil)
		if d["status"] == "failed" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if d["status"] != "failed" || !strings.Contains(d["reason"].(string), "is not connected") || d["log"] == "" {
		t.Fatalf("deployment = %v", d)
	}
}

// envOf returns the environment id of a service.
func (e *env) envOf(t *testing.T, c *http.Client, ws, svc string) string {
	t.Helper()
	_, s := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc, nil)
	return s["environmentId"].(string)
}

func TestIntegrationsAPI_RegistryLoginAndWatch(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, _, _, group := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	if code, out := e.do(owner, "POST", base+"/integrations/registries", map[string]any{"server": "ghcr.io", "username": "bot", "token": "ghp_hiddentoken"}); code != 200 {
		t.Fatalf("add login = %d %v", code, out)
	}
	if raw := e.raw(owner, base+"/integrations"); strings.Contains(raw, "ghp_hiddentoken") || !strings.Contains(raw, `"server":"ghcr.io"`) {
		t.Fatalf("list = %s", raw)
	}
	if code, out := e.do(owner, "PUT", base+"/groups/"+group+"/watch", map[string]any{"pattern": "v2.*"}); code != 422 {
		t.Fatalf("watch without an image repository = %d %v, want 422", code, out)
	}
}

func TestDatabasesAPI_CreateLinkAndHidePassword(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, env, svc, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws
	code, d := e.do(owner, "POST", base+"/environments/"+env+"/databases", map[string]any{"name": "orders-db", "engine": "postgres", "version": "18"})
	if code != 201 {
		t.Fatalf("create = %d %v", code, d)
	}
	if code, out := e.do(owner, "POST", base+"/databases/"+d["id"].(string)+"/link", map[string]any{"serviceIds": []string{svc}}); code != 200 {
		t.Fatalf("link = %d %v", code, out)
	}
	raw := e.raw(owner, envVariablesPath(base, env))
	if !strings.Contains(raw, `"POSTGRES_PASSWORD"`) || strings.Count(raw, `"value"`) > 3 {
		t.Fatalf("variables = %s", raw)
	}
	if code, _ := e.do(owner, "PUT", base+"/databases/"+d["id"].(string)+"/tunnel-access", map[string]any{"allow": true}); code != 200 {
		t.Fatalf("tunnel access = %d", code)
	}
}

func envVariablesPath(base, env string) string { return base + "/environments/" + env + "/variables" }

func TestAddressesAPI_TemporaryAndOwn(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	_, _ = e.deps.Pool.Exec(context.Background(), `update servers set public_ip = '203.0.113.7' where id = $1`, srv)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Shop"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx", "settings": map[string]any{"port": 80}})
	if code, out := e.do(owner, "POST", base+"/services/"+svc["id"].(string)+"/domains", map[string]any{"host": "shop.invalid"}); code != 201 {
		t.Fatalf("add domain = %d %v", code, out)
	}
	raw := e.raw(owner, base+"/services/"+svc["id"].(string)+"/addresses")
	if !strings.Contains(raw, `"web.203-0-113-7.sslip.io"`) || !strings.Contains(raw, `"shop.invalid"`) || !strings.Contains(raw, `"state":"missing"`) {
		t.Fatalf("addresses = %s", raw)
	}
	// #858 review: the record a new domain needs, and whether Stackstead
	// makes it: an apex takes an A record to the server, any other name a
	// CNAME to the Stackstead address.
	if !strings.Contains(raw, `"record":{"type":"A","value":"203.0.113.7"}`) || !strings.Contains(raw, `"managed":false`) {
		t.Fatalf("an apex's record to add = %s", raw)
	}
	if code, out := e.do(owner, "POST", base+"/services/"+svc["id"].(string)+"/domains", map[string]any{"host": "www.shop.invalid"}); code != 201 {
		t.Fatalf("add domain = %d %v", code, out)
	}
	if raw := e.raw(owner, base+"/services/"+svc["id"].(string)+"/addresses"); !strings.Contains(raw, `"record":{"type":"CNAME","value":"web.203-0-113-7.sslip.io"}`) {
		t.Fatalf("a subdomain's record to add = %s", raw)
	}
	// Another project's web gets its own address (found in the acceptance
	// run: both answered on web.<ip>.sslip.io); the first keeps its own.
	_, p2 := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Orders"})
	_, env2 := e.do(owner, "POST", base+"/projects/"+p2["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc2 := e.do(owner, "POST", base+"/environments/"+env2["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx", "settings": map[string]any{"port": 80}})
	pid := p2["id"].(string)
	want := `"web-` + pid[len(pid)-6:] + `.203-0-113-7.sslip.io"`
	if raw := e.raw(owner, base+"/services/"+svc2["id"].(string)+"/addresses"); !strings.Contains(raw, want) {
		t.Fatalf("second web's addresses = %s, want %s", raw, want)
	}
	if raw := e.raw(owner, base+"/services/"+svc["id"].(string)+"/addresses"); !strings.Contains(raw, `"web.203-0-113-7.sslip.io"`) {
		t.Fatalf("the first web's address changed: %s", raw)
	}
}

// #1089, #1161: every address says its role; the role is changed through
// the API for an own domain and for the Stackstead address, which has no id
// and cannot be removed; a viewer cannot change it.
func TestAddressesAPI_MainAddress(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	_, _ = e.deps.Pool.Exec(context.Background(), `update servers set public_ip = '203.0.113.7' where id = $1`, srv)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Shop"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx", "settings": map[string]any{"port": 80}})
	sid := svc["id"].(string)
	_, a := e.do(owner, "POST", base+"/services/"+sid+"/domains", map[string]any{"host": "shop.invalid"})
	_, b := e.do(owner, "POST", base+"/services/"+sid+"/domains", map[string]any{"host": "www.shop.invalid"})

	type address struct {
		Host, Kind, Role, RedirectsTo, WaitingFor string
		Removable                                 bool
	}
	list := func() map[string]address {
		var out struct{ Addresses []address }
		if err := json.Unmarshal([]byte(e.raw(owner, base+"/services/"+sid+"/addresses")), &out); err != nil {
			t.Fatal(err)
		}
		m := map[string]address{}
		for _, x := range out.Addresses {
			m[x.Host] = x
		}
		return m
	}
	got := list()
	temp := got["web.203-0-113-7.sslip.io"]
	if temp.Role != "redirect" || temp.Removable || temp.WaitingFor != "shop.invalid" || temp.RedirectsTo != "" {
		t.Fatalf("Stackstead address = %+v, want redirect, waiting for shop.invalid's certificate", temp)
	}
	if got["shop.invalid"].Role != "main" || !got["shop.invalid"].Removable || got["www.shop.invalid"].Role != "redirect" {
		t.Fatalf("addresses = %+v", got)
	}

	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "PUT", base+"/domains/"+b["id"].(string)+"/role", map[string]any{"role": "main"}); code != 403 {
		t.Fatalf("viewer changing the main address = %d, want 403", code)
	}
	if code, out := e.do(owner, "PUT", base+"/domains/"+b["id"].(string)+"/role", map[string]any{"role": "main"}); code != 200 {
		t.Fatalf("make www main = %d %v", code, out)
	}
	if got = list(); got["www.shop.invalid"].Role != "main" || got["shop.invalid"].Role != "redirect" {
		t.Fatalf("after the switch = %+v", got)
	}
	if code, out := e.do(owner, "PUT", base+"/services/"+sid+"/stackstead-address/role", map[string]any{"role": "main"}); code != 200 {
		t.Fatalf("make the Stackstead address main = %d %v", code, out)
	}
	got = list()
	if got["web.203-0-113-7.sslip.io"].Role != "main" || got["shop.invalid"].RedirectsTo != "web.203-0-113-7.sslip.io" || got["www.shop.invalid"].Role != "redirect" {
		t.Fatalf("with the Stackstead address main = %+v", got)
	}
	if code, _ := e.do(owner, "PUT", base+"/services/"+sid+"/stackstead-address/role", map[string]any{"role": "redirect"}); code != 422 {
		t.Fatalf("the main Stackstead address set to redirect = %d, want 422", code)
	}
	_ = a
}

// #1181: an address says which password it asks for, the app says whether
// it has one, and admins turn "No password on this address" on and off.
func TestAddressesAPI_NoPasswordSwitch(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Shop"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx", "settings": map[string]any{"port": 80}})
	sid := svc["id"].(string)
	e.do(owner, "POST", base+"/services/"+sid+"/domains", map[string]any{"host": "shop.invalid",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	_, open := e.do(owner, "POST", base+"/services/"+sid+"/domains", map[string]any{"host": "open.invalid", "role": "serves"})
	type address struct {
		Host, Password string
		NoPassword     bool
	}
	list := func() (map[string]address, bool) {
		var out struct {
			Addresses      []address
			AppHasPassword bool
		}
		if err := json.Unmarshal([]byte(e.raw(owner, base+"/services/"+sid+"/addresses")), &out); err != nil {
			t.Fatal(err)
		}
		m := map[string]address{}
		for _, x := range out.Addresses {
			m[x.Host] = x
		}
		return m, out.AppHasPassword
	}
	got, has := list()
	if !has || got["shop.invalid"].Password != "own" || got["open.invalid"].Password != "app" || got["open.invalid"].NoPassword {
		t.Fatalf("addresses = %+v, app has a password = %v", got, has)
	}
	url := base + "/domains/" + open["id"].(string) + "/no-password"
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "PUT", url, map[string]any{"on": true}); code != 403 {
		t.Fatalf("developer = %d, want 403", code)
	}
	if code, out := e.do(owner, "PUT", url, map[string]any{"on": true}); code != 200 {
		t.Fatalf("switch on = %d %v", code, out)
	}
	if got, _ = list(); got["open.invalid"].Password != "none" || !got["open.invalid"].NoPassword {
		t.Fatalf("after the switch = %+v", got["open.invalid"])
	}
}

// #1185: an address that asks for a password says it is HTTPS only, and
// adding one with Force HTTPS off is refused with the reason.
func TestAddressesAPI_PasswordMeansHTTPS(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Shop"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx", "settings": map[string]any{"port": 80}})
	sid := svc["id"].(string)
	if code, out := e.do(owner, "POST", base+"/services/"+sid+"/domains", map[string]any{"host": "plain.invalid", "forceHttps": false}); code != 201 {
		t.Fatalf("add without a password = %d %v", code, out)
	}
	https := func(host string) bool {
		var out struct {
			Addresses []struct {
				Host       string
				ForceHTTPS bool `json:"forceHttps"`
			}
		}
		if err := json.Unmarshal([]byte(e.raw(owner, base+"/services/"+sid+"/addresses")), &out); err != nil {
			t.Fatal(err)
		}
		for _, x := range out.Addresses {
			if x.Host == host {
				return x.ForceHTTPS
			}
		}
		t.Fatalf("%s not listed", host)
		return false
	}
	if https("plain.invalid") {
		t.Fatal("plain.invalid without a password says HTTPS only")
	}
	e.do(owner, "POST", base+"/services/"+sid+"/domains", map[string]any{"host": "team.invalid", "role": "serves",
		"basicAuth": map[string]any{"username": "team", "password": "a long password!"}})
	if !https("plain.invalid") {
		t.Fatal("plain.invalid asks for the app's password but does not say HTTPS only")
	}
	code, out := e.do(owner, "POST", base+"/services/"+sid+"/domains", map[string]any{"host": "side.invalid", "role": "serves", "forceHttps": false})
	if raw, _ := json.Marshal(out); code != 422 || !strings.Contains(string(raw), "only over HTTPS") {
		t.Fatalf("Force HTTPS off with the app's password = %d %s, want 422 with the reason", code, raw)
	}
}

func TestComposeAPI_PlanThenImport(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws + "/environments/" + env + "/compose"
	file := "services:\n  shop:\n    image: ghcr.io/org/shop:v1\n    ports: [\"3000:3000\"]\n    environment:\n      STRIPE_KEY: sk_live_from_file\n  builder:\n    build: .\n"
	code, p := e.do(owner, "POST", base+"/plan", map[string]any{"file": file})
	raw, _ := json.Marshal(p)
	if code != 200 || strings.Contains(string(raw), "sk_live_from_file") || !strings.Contains(string(raw), "builds its image from source") {
		t.Fatalf("plan = %d %s", code, raw)
	}
	if code, out := e.do(owner, "POST", base+"/import", map[string]any{"file": file}); code != 200 || len(out["created"].([]any)) != 1 {
		t.Fatalf("import = %d %v", code, out)
	}
}

// #109: the plan runs the Compose loader on what the caller sends, so it needs
// a developer, like the import. A viewer is refused; a developer is not.
func TestComposeAPI_PlanNeedsDeveloper(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, env, _, _ := e.project(t, owner, ws)
	path := "/api/v1/workspaces/" + ws + "/environments/" + env + "/compose/plan"
	file := map[string]any{"file": "services:\n  web:\n    image: nginx:1.29\n"}
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "POST", path, file); code != 403 {
		t.Fatalf("viewer planning an import = %d, want 403", code)
	}
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	if code, out := e.do(dev, "POST", path, file); code != 200 {
		t.Fatalf("developer planning an import = %d %v", code, out)
	}
}

func TestLogsStream_ViewerForbidden(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	path := "/api/v1/workspaces/" + ws + "/services/" + svc + "/logs/stream"
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "GET", path, nil); code != 403 {
		t.Fatalf("viewer reading output = %d, want 403", code)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, e.srv.URL+path, nil)
	res, err := owner.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != 200 || res.Header.Get("Content-Type") != "text/event-stream" {
		t.Fatalf("owner stream = %d %s", res.StatusCode, res.Header.Get("Content-Type"))
	}
}

// Copying an environment and promoting a service have their own addresses,
// so the dashboard can offer them (Task 24, Task 25).
func TestProjectAPI_CopyEnvironmentAndPromoteRoutes(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws

	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Booking"})
	_, prod := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(owner, "POST", base+"/environments/"+prod["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx", "tag": "1.29"})

	code, out := e.do(owner, "POST", base+"/environments/"+prod["id"].(string)+"/copy", map[string]any{"name": "staging", "serverId": srv})
	if code != 201 {
		t.Fatalf("copy environment = %d %v", code, out)
	}
	// Promoting from an environment to itself is refused by the action, which
	// shows the route reaches it.
	code, out = e.do(owner, "POST", base+"/services/"+svc["id"].(string)+"/promote", map[string]any{"toEnvironmentId": prod["id"]})
	if code != 422 || !strings.Contains(errMessage(out), "another environment") {
		t.Fatalf("promote to itself = %d %v", code, out)
	}
}

// A grouped service's page shows its group's release step and registry
// watching, so saving the form never blanks them.
func TestProjectAPI_ServiceShowsItsGroup(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws

	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Booking"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx", "tag": "1.29"})
	_, g := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/groups", map[string]any{"name": "booking"})
	gid := g["id"].(string)
	if code, out := e.do(owner, "PUT", base+"/services/"+svc["id"].(string)+"/group", map[string]any{"groupId": gid}); code != 200 {
		t.Fatalf("set group = %d %v", code, out)
	}
	if code, out := e.do(owner, "PUT", base+"/groups/"+gid+"/release", map[string]any{"command": []string{"php", "artisan", "migrate", "--force"}}); code != 200 {
		t.Fatalf("set release = %d %v", code, out)
	}
	code, out := e.do(owner, "GET", base+"/services/"+svc["id"].(string), nil)
	grp, _ := out["group"].(map[string]any)
	if code != 200 || grp == nil || grp["id"] != gid || grp["name"] != "booking" {
		t.Fatalf("service = %d %v", code, out)
	}
	if cmd, _ := grp["releaseCommand"].([]any); len(cmd) != 4 || cmd[0] != "php" {
		t.Fatalf("group = %v", grp)
	}
	if _, ok := grp["watchPattern"]; !ok {
		t.Fatalf("group has no watchPattern: %v", grp)
	}
}

func TestProjectAPI_Description(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Bingegy"})
	id := p["id"].(string)

	code, out := e.do(owner, "PUT", base+"/projects/"+id+"/description", map[string]any{"description": "TV and movie tracker"})
	if code != 200 || out["description"] != "TV and movie tracker" {
		t.Fatalf("describe = %d %v", code, out)
	}
	_, list := e.do(owner, "GET", base+"/projects", nil)
	if got := list["projects"].([]any)[0].(map[string]any)["description"]; got != "TV and movie tracker" {
		t.Fatalf("listed description = %v", got)
	}
	if code, out := e.do(owner, "PUT", base+"/projects/"+id+"/description", map[string]any{"description": "two\nlines"}); code != 422 {
		t.Fatalf("two lines = %d %v, want 422", code, out)
	}
	dev, _ := e.join(owner, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "PUT", base+"/projects/"+id+"/description", map[string]any{"description": "x"}); code != 403 {
		t.Fatalf("developer describing = %d, want 403", code)
	}
}

func TestProjectAPI_RestartRoutes(t *testing.T) {
	e := newServerEnv(t)
	owner, ws := e.admin()
	srv := e.addServer(t, ws, "main-01", nil)
	base := "/api/v1/workspaces/" + ws
	_, p := e.do(owner, "POST", base+"/projects", map[string]any{"name": "Booking"})
	_, env := e.do(owner, "POST", base+"/projects/"+p["id"].(string)+"/environments", map[string]any{"name": "production", "serverId": srv})
	_, svc := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/services", map[string]any{"name": "web", "image": "nginx"})

	// Nothing deployed yet: refused with a sentence, nothing restarted.
	if code, out := e.do(owner, "POST", base+"/environments/"+env["id"].(string)+"/restart", nil); code != 422 {
		t.Fatalf("every part, nothing deployed = %d %v, want 422", code, out)
	}
	if code, out := e.do(owner, "POST", base+"/services/"+svc["id"].(string)+"/restart", nil); code != 422 {
		t.Fatalf("one part, nothing deployed = %d %v, want 422", code, out)
	}
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "POST", base+"/environments/"+env["id"].(string)+"/restart", nil); code != 403 {
		t.Fatalf("viewer = %d, want 403", code)
	}
	if code, _ := e.do(owner, "POST", base+"/environments/00000000-0000-0000-0000-000000000001/restart", nil); code != 404 {
		t.Fatalf("unknown environment = %d, want 404", code)
	}
}
