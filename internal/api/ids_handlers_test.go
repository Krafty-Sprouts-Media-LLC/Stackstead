package api_test

import (
	"context"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// idHits are the "By its ID" results: label and address.
func idHits(out map[string]any) map[string]string {
	hits := map[string]string{}
	for _, g := range out["groups"].([]any) {
		if m := g.(map[string]any); m["kind"] == "ids" {
			for _, it := range m["items"].([]any) {
				x := it.(map[string]any)
				hits[x["label"].(string)] = x["to"].(string)
			}
		}
	}
	return hits
}

// #2493: a whole ID, a piece of one, or a name met on a server finds the
// app, the part or the volume; a word of everyday finds none by it.
func TestSearch_ByID(t *testing.T) {
	f := newSearchFixture(t)
	if _, err := f.e.deps.Pool.Exec(context.Background(), `update services set settings = settings || '{"volumes":[{"name":"uploads","path":"/u"}]}' where id = $1`, f.shopSvc); err != nil {
		t.Fatal(err)
	}
	app, part := proto.ShortID(f.shopEnv, 12), proto.ShortID(f.shopSvc, 8)
	vol := "ss-vol-" + app + "-uploads"
	for q, want := range map[string]string{
		app: "Shop", app[3:9]: "Shop", strings.ToUpper(app): "Shop", "ss-env-" + app: "Shop",
		part: "Shop, shop-web", "ss-" + part + "-0123abcd-1": "Shop, shop-web", vol: "Shop, uploads",
	} {
		hits := idHits(f.mustSearch(t, q))
		if _, ok := hits[want]; !ok {
			t.Errorf("%s finds %v, want %s", q, hits, want)
		}
	}
	if to := idHits(f.mustSearch(t, vol))["Shop, uploads"]; !strings.Contains(to, "/apps/shop/settings?") || !strings.Contains(to, "onserver="+vol) {
		t.Errorf("a volume opens %s", to)
	}
	for _, q := range []string{"shop", "uploads", "booking", "zzzz"} {
		if hits := idHits(f.mustSearch(t, q)); len(hits) != 0 {
			t.Errorf("%s finds %v by its ID", q, hits)
		}
	}
}

// Someone who may not see an app learns nothing from its ID, nor of what was
// deleted.
func TestSearch_ByIDIsScoped(t *testing.T) {
	f := newSearchFixture(t)
	ctx := context.Background()
	if _, err := f.e.deps.Pool.Exec(ctx, `insert into gone_apps (environment_id, workspace_id, app) values ('00000000-0000-4000-8000-2f90b1c7d3e4', $1, 'Old Blog')`, f.ws); err != nil {
		t.Fatal(err)
	}
	dev, devID := f.e.join(f.owner, f.ws, "dev@example.com", "developer")
	f.e.do(f.owner, "PUT", f.base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{f.shopID}})
	gone := "ss-vol-2f90b1c7d3e4-wordpress"
	for _, q := range []string{proto.ShortID(f.bookEnv, 12), proto.ShortID(f.bookSvc, 8), gone} {
		if _, out := f.search(dev, q); len(idHits(out)) != 0 {
			t.Errorf("%s tells someone who may not see it: %v", q, idHits(out))
		}
	}
	found := false
	for label := range idHits(f.mustSearch(t, gone)) {
		found = found || strings.HasPrefix(label, "Old Blog, deleted ")
	}
	if !found {
		t.Error("the owner does not find the deleted app by its volume's name")
	}
	if code, _ := f.e.do(dev, "GET", f.base+"/environments/"+f.bookEnv+"/on-server", nil); code != 404 {
		t.Errorf("what Booking has on the server answers %d to someone who may not see it", code)
	}
}

// What a copy has on its server, by the server's own names.
func TestOnServer(t *testing.T) {
	f := newSearchFixture(t)
	if _, err := f.e.deps.Pool.Exec(context.Background(), `update services set settings = settings || '{"volumes":[{"name":"uploads","path":"/u"}]}' where id = $1`, f.shopSvc); err != nil {
		t.Fatal(err)
	}
	code, out := f.e.do(f.owner, "GET", f.base+"/environments/"+f.shopEnv+"/on-server", nil)
	id := proto.ShortID(f.shopEnv, 12)
	if code != 200 || out["id"] != id || out["network"] != "ss-env-"+id {
		t.Fatalf("on server = %d %v", code, out)
	}
	v := out["volumes"].([]any)
	if len(v) != 1 || v[0].(map[string]any)["name"] != "ss-vol-"+id+"-uploads" || v[0].(map[string]any)["part"] != "shop-web" {
		t.Fatalf("volumes = %v", v)
	}
	if p := out["parts"].([]any)[0].(map[string]any); p["code"] != proto.ShortID(f.shopSvc, 8) {
		t.Fatalf("part = %v", p)
	}
}
