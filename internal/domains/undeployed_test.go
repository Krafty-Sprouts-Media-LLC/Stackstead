package domains_test

import (
	"context"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1763: a schedule set, or a port taken away, and not deployed leaves the
// running app its address: its record, its name and its route all stay until
// the deploy that changes what runs.
func TestSavedAndNotDeployedLeavesTheLiveAddress(t *testing.T) {
	f, certs, z := setupZone(t)
	ctx := context.Background()
	f.must(t, admin, "workspace.set_app_domain", map[string]any{"domain": "apps.example.com"})
	set := func(sql string) {
		t.Helper()
		if _, err := f.pool.Exec(ctx, `update services set `+sql+` where id = $1`, f.web); err != nil {
			t.Fatal(err)
		}
	}
	answers := func() bool {
		t.Helper()
		list, err := domains.Routes(ctx, f.pool, f.srv, []proto.DesiredService{{ID: f.web.String(), Name: "web"}})
		if err != nil {
			t.Fatal(err)
		}
		for _, r := range list {
			for _, h := range r.Hosts {
				if h == "web.apps.example.com" {
					return true
				}
			}
		}
		return false
	}
	set(`live_settings = settings`)
	certs.SyncAppRecords(ctx)
	if len(z.find("web.apps.example.com")) != 1 || !answers() {
		t.Fatalf("before: records %v, answers %v", z.records, answers())
	}
	for _, saved := range []string{`{"schedule":"0 3 * * *"}`, `{"port":0}`} {
		set(`settings = live_settings || '` + saved + `'`)
		certs.SyncAppRecords(ctx)
		if len(z.find("web.apps.example.com")) != 1 {
			t.Errorf("%s saved: the running app lost its record", saved)
		}
		if !answers() {
			t.Errorf("%s saved: the running app lost its route", saved)
		}
	}
	// Deployed, the part has no address any more.
	set(`live_settings = settings`)
	certs.SyncAppRecords(ctx)
	if recs := z.find("web.apps.example.com"); len(recs) != 0 {
		t.Errorf("deployed with no port: its record is left: %v", recs)
	}
}
