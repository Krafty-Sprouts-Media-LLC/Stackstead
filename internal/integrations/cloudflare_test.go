// Tests for the Cloudflare connector against a fake Cloudflare API.
package integrations_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
)

// fakeCF is a tiny Cloudflare API: one zone, some records, and switches
// for what the token may do.
type fakeCF struct {
	mu       sync.Mutex
	canEdit  bool
	records  []map[string]any
	requests []string
}

func (f *fakeCF) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r.Method+" "+r.URL.Path)
	ok := func(result any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": result}) }
	deny := func() {
		w.WriteHeader(403)
		_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`))
	}
	switch {
	case r.URL.Path == "/user/tokens/verify":
		ok(map[string]any{"status": "active"})
	case r.URL.Path == "/zones":
		ok([]map[string]any{{"id": "z1", "name": "example.com"}})
	case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodGet:
		var out []map[string]any
		for _, rec := range f.records {
			if rec["name"] == r.URL.Query().Get("name") {
				out = append(out, rec)
			}
		}
		ok(out)
	case r.URL.Path == "/zones/z1/dns_records" && r.Method == http.MethodPost:
		if !f.canEdit {
			deny()
			return
		}
		var rec map[string]any
		_ = json.NewDecoder(r.Body).Decode(&rec)
		rec["id"] = "r" + string(rune('0'+len(f.records)))
		f.records = append(f.records, rec)
		ok(rec)
	case strings.HasPrefix(r.URL.Path, "/zones/z1/dns_records/"):
		if !f.canEdit {
			deny()
			return
		}
		id := strings.TrimPrefix(r.URL.Path, "/zones/z1/dns_records/")
		for i, rec := range f.records {
			if rec["id"] == id {
				if r.Method == http.MethodDelete {
					f.records = append(f.records[:i], f.records[i+1:]...)
				} else {
					var patch map[string]any
					_ = json.NewDecoder(r.Body).Decode(&patch)
					for k, v := range patch {
						rec[k] = v
					}
				}
				ok(rec)
				return
			}
		}
		w.WriteHeader(404)
	default:
		w.WriteHeader(404)
	}
}

func TestCloudflare_TokenScopeMessage(t *testing.T) {
	f := &fakeCF{canEdit: false}
	srv := httptest.NewServer(f)
	defer srv.Close()
	cf := integrations.Cloudflare{BaseURL: srv.URL, Token: "t"}
	_, err := cf.Test(context.Background())
	if err == nil || err.Error() != "This token cannot edit DNS for example.com. Create one with Zone, DNS, Edit." {
		t.Fatalf("Test = %v", err)
	}
	f.canEdit = true
	zones, err := cf.Test(context.Background())
	if err != nil || len(zones) != 1 || zones[0].Name != "example.com" {
		t.Fatalf("Test with an editing token = %v %v", zones, err)
	}
	if len(f.records) != 0 {
		t.Fatalf("the check record was left behind: %v", f.records)
	}
}

// #604: every page of zones is read, and every zone's edit rights are tried;
// the zones the token may edit are kept.
func TestCloudflare_ReadsEveryZoneAndKeepsTheEditable(t *testing.T) {
	var zones []map[string]any
	for i := range 60 {
		zones = append(zones, map[string]any{"id": fmt.Sprintf("z%d", i), "name": fmt.Sprintf("site%d.example", i)})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ok := func(result any) { _ = json.NewEncoder(w).Encode(map[string]any{"success": true, "result": result}) }
		switch {
		case r.URL.Path == "/user/tokens/verify":
			ok(map[string]any{"status": "active"})
		case r.URL.Path == "/zones":
			switch r.URL.Query().Get("page") {
			case "1":
				ok(zones[:50])
			case "2":
				ok(zones[50:])
			default:
				ok([]any{})
			}
		case strings.HasSuffix(r.URL.Path, "/dns_records") && r.Method == http.MethodPost:
			// Only zones 0 and 55 may be edited.
			if strings.HasPrefix(r.URL.Path, "/zones/z0/") || strings.HasPrefix(r.URL.Path, "/zones/z55/") {
				ok(map[string]any{"id": "rec"})
				return
			}
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"success":false,"errors":[{"code":10000,"message":"Authentication error"}]}`))
		default:
			ok(nil)
		}
	}))
	defer srv.Close()
	got, err := integrations.Cloudflare{BaseURL: srv.URL, Token: "t"}.Test(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, z := range got {
		names = append(names, z.Name)
	}
	if strings.Join(names, ",") != "site0.example,site55.example" {
		t.Fatalf("editable zones = %v", names)
	}
}

// #559: only Stackstead's record still pointing at its IP is removed.
func TestCloudflare_RemoveOwnOnlyItsOwnAtItsIP(t *testing.T) {
	f := &fakeCF{canEdit: true, records: []map[string]any{
		{"id": "a", "type": "A", "name": "old.example.com", "content": "198.51.100.1", "comment": integrations.ManagedComment},
		{"id": "b", "type": "A", "name": "moved.example.com", "content": "198.51.100.7", "comment": integrations.ManagedComment},
		{"id": "c", "type": "A", "name": "theirs.example.com", "content": "198.51.100.1", "comment": ""},
	}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	cf := integrations.Cloudflare{BaseURL: srv.URL, Token: "t"}
	z := integrations.Zone{ID: "z1", Name: "example.com"}
	for host, want := range map[string]bool{"old.example.com": true, "moved.example.com": false, "theirs.example.com": false} {
		got, err := cf.RemoveOwn(context.Background(), z, host, "198.51.100.1")
		if err != nil || got != want {
			t.Fatalf("%s: removed = %v, %v; want %v", host, got, err, want)
		}
	}
	if len(f.records) != 2 {
		t.Fatalf("records left = %v", f.records)
	}
}

func TestCloudflare_NeverTouchesUnmanagedRecords(t *testing.T) {
	f := &fakeCF{canEdit: true, records: []map[string]any{
		{"id": "own", "type": "A", "name": "shop.example.com", "content": "198.51.100.9", "comment": ""},
		{"id": "ours", "type": "A", "name": "app.example.com", "content": "198.51.100.1", "comment": integrations.ManagedComment},
	}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	cf := integrations.Cloudflare{BaseURL: srv.URL, Token: "t"}
	zone := integrations.Zone{ID: "z1", Name: "example.com"}
	ctx := context.Background()
	if _, err := cf.Ensure(ctx, zone, "shop.example.com", "203.0.113.7", false); !errors.Is(err, integrations.ErrNotOurs) {
		t.Fatalf("Ensure over someone else's record = %v", err)
	}
	for _, r := range f.requests {
		if strings.HasPrefix(r, "PATCH") || strings.HasPrefix(r, "DELETE") {
			t.Fatalf("a record Stackstead did not make was changed: %v", f.requests)
		}
	}
	if what, err := cf.Ensure(ctx, zone, "app.example.com", "203.0.113.7", false); err != nil || what != "updated" || f.records[1]["content"] != "203.0.113.7" {
		t.Fatalf("Ensure over our own record = %q %v %v", what, err, f.records[1])
	}
	if what, err := cf.Ensure(ctx, zone, "new.example.com", "203.0.113.7", false); err != nil || what != "created" || f.records[2]["comment"] != integrations.ManagedComment {
		t.Fatalf("Ensure of a new record = %q %v %v", what, err, f.records)
	}
	if z, ok := integrations.ZoneFor([]integrations.Zone{zone}, "a.b.example.com"); !ok || z.ID != "z1" {
		t.Fatal("ZoneFor did not find the parent zone")
	}
	if _, ok := integrations.ZoneFor([]integrations.Zone{zone}, "notexample.com"); ok {
		t.Fatal("ZoneFor matched a different domain")
	}
}

// #558: updating a record keeps the proxy setting the owner chose.
func TestCloudflare_UpdateKeepsProxied(t *testing.T) {
	f := &fakeCF{canEdit: true, records: []map[string]any{
		{"id": "ours", "type": "A", "name": "app.example.com", "content": "198.51.100.1", "proxied": true, "comment": integrations.ManagedComment},
	}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	cf := integrations.Cloudflare{BaseURL: srv.URL, Token: "t"}
	zone := integrations.Zone{ID: "z1", Name: "example.com"}
	ctx := context.Background()
	if what, err := cf.Ensure(ctx, zone, "app.example.com", "198.51.100.1", false); err != nil || what != "unchanged" {
		t.Fatalf("a proxied record already pointing right = %q %v", what, err)
	}
	if what, err := cf.Ensure(ctx, zone, "app.example.com", "203.0.113.7", false); err != nil || what != "updated" {
		t.Fatalf("moving the record = %q %v", what, err)
	}
	if f.records[0]["proxied"] != true || f.records[0]["content"] != "203.0.113.7" {
		t.Fatalf("record = %v, want proxied kept and the new address", f.records[0])
	}
}

// #562: a record of another type that Stackstead didn't make keeps the name
// someone else's; its own record of the other type is removed.
func TestCloudflare_OtherTypes(t *testing.T) {
	f := &fakeCF{canEdit: true, records: []map[string]any{
		{"id": "v6", "type": "AAAA", "name": "shop.example.com", "content": "2001:db8::1", "comment": ""},
		{"id": "old", "type": "A", "name": "app.example.com", "content": "198.51.100.1", "comment": integrations.ManagedComment},
	}}
	srv := httptest.NewServer(f)
	defer srv.Close()
	cf := integrations.Cloudflare{BaseURL: srv.URL, Token: "t"}
	zone := integrations.Zone{ID: "z1", Name: "example.com"}
	ctx := context.Background()
	if _, err := cf.Ensure(ctx, zone, "shop.example.com", "203.0.113.7", false); !errors.Is(err, integrations.ErrNotOurs) {
		t.Fatalf("an A beside someone else's AAAA = %v", err)
	}
	if _, err := cf.Ensure(ctx, zone, "app.example.com", "2001:db8::7", false); err != nil {
		t.Fatal(err)
	}
	var types []string
	for _, r := range f.records {
		if r["name"] == "app.example.com" {
			types = append(types, r["type"].(string))
		}
	}
	if len(types) != 1 || types[0] != "AAAA" {
		t.Fatalf("app.example.com records = %v, want only the new AAAA", types)
	}
}
