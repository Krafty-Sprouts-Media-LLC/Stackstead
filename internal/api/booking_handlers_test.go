// #1619: a part's page and the servers' overview say what each part books
// of its server's memory, beside its ceiling.
package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/booking"
)

func TestServiceSaysWhatItBooks(t *testing.T) {
	e := newServerEnv(t)
	c, ws := e.admin()
	base, svc, server := overviewSetup(t, e, c, ws)
	ctx := context.Background()
	if _, err := e.deps.Pool.Exec(ctx, `update services set settings = settings || '{"memoryBytes": 1073741824, "replicas": 2}', live_settings = coalesce(live_settings, settings) || '{"memoryBytes": 1073741824, "replicas": 2}' where id = $1`, svc); err != nil {
		t.Fatal(err)
	}
	// New: half its ceiling.
	_, out := e.do(c, "GET", base+"/services/"+svc, nil)
	if out["bookedBytes"] != float64(512<<20) || out["bookedWhy"] != "half" || out["bookedPeakBytes"] != nil {
		t.Fatalf("new part: %v %v %v", out["bookedBytes"], out["bookedWhy"], out["bookedPeakBytes"])
	}
	now := time.Now().UTC().Truncate(time.Hour)
	for h := 1; h <= 48; h++ {
		if _, err := e.deps.Pool.Exec(ctx, `insert into copy_memory (service_id, server_id, container, started_at, step, at, avg_bytes, peak_bytes, samples) values ($1, $2, 'c1', $3, 3600, $4, $5, $5, 60)`,
			svc, server, now.Add(-72*time.Hour), now.Add(-time.Duration(h)*time.Hour), int64(336)<<20); err != nil {
			t.Fatal(err)
		}
	}
	if err := booking.Refresh(ctx, e.deps.Pool, now); err != nil {
		t.Fatal(err)
	}
	_, out = e.do(c, "GET", base+"/services/"+svc, nil)
	if out["bookedBytes"] != float64(448<<20) || out["bookedWhy"] != "measured" || out["bookedPeakBytes"] != float64(336<<20) {
		t.Fatalf("measured: %v %v %v", out["bookedBytes"], out["bookedWhy"], out["bookedPeakBytes"])
	}
	// The overview books both copies on the server.
	_, ov := e.do(c, "GET", base+"/overview?range=1h", nil)
	if p := part(t, ov); p["bookedBytes"] != float64(2*448<<20) {
		t.Fatalf("overview part = %v", p)
	}
	// The server says its own booked total, whatever the viewer can see (#1731).
	_, one := e.do(c, "GET", base+"/servers/"+server, nil)
	if one["bookedBytes"] != float64(2*448<<20) {
		t.Fatalf("server booked = %v", one["bookedBytes"])
	}
	_, list := e.do(c, "GET", base+"/servers", nil)
	if got := list["servers"].([]any)[0].(map[string]any)["bookedBytes"]; got != float64(2*448<<20) {
		t.Fatalf("servers list booked = %v", got)
	}
	// A member limited to another project sees the same whole figure (#1767).
	_, other := e.do(c, "POST", base+"/projects", map[string]any{"name": "Other"})
	dev, devID := e.join(c, ws, "dev@example.com", "developer")
	if code, out := e.do(c, "PUT", base+"/members/"+devID+"/projects", map[string]any{"projectIds": []string{other["id"].(string)}}); code != 200 {
		t.Fatalf("limit member = %d %v", code, out)
	}
	if code, one := e.do(dev, "GET", base+"/servers/"+server, nil); code != 200 || one["bookedBytes"] != float64(2*448<<20) {
		t.Fatalf("member's server = %d booked %v", code, one["bookedBytes"])
	}
	_, list = e.do(dev, "GET", base+"/servers", nil)
	if got := list["servers"].([]any)[0].(map[string]any)["bookedBytes"]; got != float64(2*448<<20) {
		t.Fatalf("member's servers list booked = %v", got)
	}
}
