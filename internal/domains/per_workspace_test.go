// #104: a domain is unique in its workspace, not across the installation.
package domains_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// other is a second workspace with its own server and app.
type other struct {
	f       *fixture
	ws, web uuid.UUID
}

func (o other) exec(name string, in any) (map[string]any, error) {
	raw, _ := json.Marshal(in)
	a := admin
	a.Role = tenancy.RoleOwner
	out, err := o.f.reg.Execute(context.Background(), name, actions.Call{Actor: a, WorkspaceID: o.ws, Input: raw})
	m, _ := out.(map[string]any)
	return m, err
}

func (o other) must(t *testing.T, name string, in any) map[string]any {
	t.Helper()
	out, err := o.exec(name, in)
	if err != nil {
		t.Fatalf("%s in the other workspace: %v", name, err)
	}
	return out
}

func otherWorkspace(t *testing.T, f *fixture) other {
	t.Helper()
	ctx := context.Background()
	ws, err := tenancy.NewStore(f.pool).CreateWorkspace(ctx, f.pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	o := other{f: f, ws: ws.ID}
	srv := uuid.Must(uuid.NewV7())
	if _, err := f.pool.Exec(ctx, `insert into servers (id, workspace_id, name, public_ip) values ($1, $2, 'other-01', '198.51.100.20')`, srv, ws.ID); err != nil {
		t.Fatal(err)
	}
	p := o.must(t, "project.create", map[string]any{"name": "Shop"})
	env := o.must(t, "environment.create", map[string]any{"projectId": p["id"], "name": "production", "serverId": srv})["id"].(uuid.UUID)
	o.web = o.must(t, "service.create", map[string]any{"environmentId": env, "name": "web", "image": "nginx", "tag": "1.27", "settings": map[string]any{"port": 80}})["id"].(uuid.UUID)
	return o
}

// Two workspaces may add the same name: neither is refused or told of the
// other, and neither's DNS record is the other's to change or remove.
func TestTheSameDomainInTwoWorkspaces(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
	o := otherWorkspace(t, f)
	// The other workspace has no Cloudflare: it points the name itself.
	out, err := o.exec("domain.add", map[string]any{"serviceId": o.web, "host": "shop.example.com"})
	if err != nil {
		t.Fatalf("another workspace was refused a name this one has: %v", err)
	}
	if raw, _ := json.Marshal(out); strings.Contains(string(raw), "already") || strings.Contains(string(raw), "203.0.113.7") {
		t.Fatalf("the answer tells of the other workspace: %s", raw)
	}
	// In one workspace, a name is still one app's.
	if _, err := o.exec("domain.add", map[string]any{"serviceId": o.web, "host": "shop.example.com"}); err == nil || !strings.Contains(err.Error(), "already on one of your apps") {
		t.Fatalf("the same name twice in one workspace: %v", err)
	}
	record := func(when string) {
		t.Helper()
		if recs := z.find("shop.example.com"); len(recs) != 1 || recs[0]["content"] != "203.0.113.7" {
			t.Fatalf("%s, the first workspace's record: %v", when, recs)
		}
		var ws uuid.UUID
		var ip string
		if err := f.pool.QueryRow(ctx, `select workspace_id, ip from dns_records where host = 'shop.example.com'`).Scan(&ws, &ip); err != nil || ws != f.ws || ip != "203.0.113.7" {
			t.Fatalf("%s, the kept record: workspace %v, ip %q, %v", when, ws, ip, err)
		}
	}
	certs.SyncRecords(ctx)
	record("after the other workspace added the name")
	// The other workspace removes its domain: the first one's record stays.
	var id string
	if err := f.pool.QueryRow(ctx, `select id::text from domains where host = 'shop.example.com' and workspace_id = $1`, o.ws).Scan(&id); err != nil {
		t.Fatal(err)
	}
	o.must(t, "domain.remove", map[string]any{"id": id})
	certs.SweepDomainRecords(ctx)
	record("after the other workspace removed the name")
	// The first workspace removes its own while the other has the name
	// again: its record goes, the other's domain stays.
	o.must(t, "domain.add", map[string]any{"serviceId": o.web, "host": "shop.example.com"})
	if err := f.pool.QueryRow(ctx, `select id::text from domains where host = 'shop.example.com' and workspace_id = $1`, f.ws).Scan(&id); err != nil {
		t.Fatal(err)
	}
	f.must(t, admin, "domain.remove", map[string]any{"id": id})
	certs.SweepDomainRecords(ctx)
	if recs := z.find("shop.example.com"); len(recs) != 0 {
		t.Fatalf("a removed domain kept its record because another workspace has the name: %v", recs)
	}
	var n int
	if err := f.pool.QueryRow(ctx, `select count(*) from domains where host = 'shop.example.com'`).Scan(&n); err != nil || n != 1 {
		t.Fatalf("domains left = %d, %v", n, err)
	}
}

// The dashboard's own address is no app's domain, in any letter case.
func TestTheDashboardAddressIsNoAppsDomain(t *testing.T) {
	f := setup(t)
	if _, err := f.pool.Exec(context.Background(), `update instance set public_hosts = '{Panel.Example.com,203.0.113.7}' where id = 1`); err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(admin, "domain.add", map[string]any{"serviceId": f.web, "host": "panel.example.COM"}); err == nil || !strings.Contains(err.Error(), "address of this Stackstead dashboard") {
		t.Fatalf("the dashboard's address as an app's domain: %v", err)
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "shop.example.com"})
}
