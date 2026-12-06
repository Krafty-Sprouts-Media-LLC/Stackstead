// Tests for the control server's own figures (#827): instance admins read
// what its machine is, how busy it is now, and its charts, like any server's.
package api_test

import (
	"context"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/machine"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestControlMachine_FiguresForInstanceAdmins(t *testing.T) {
	samples := &metrics.Control{}
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.ControlMachine = &api.ControlMachine{
			Facts: func() machine.Facts {
				return machine.Facts{OS: "linux", OSVersion: "ubuntu 24.04", Arch: "amd64", CPUCount: 2, MemTotalBytes: 4 << 30, DiskTotalBytes: 40 << 30}
			},
			Samples: samples,
		}
	})
	c, ws := e.admin()
	now := time.Now().UTC()
	if err := samples.Record(context.Background(), e.deps.Pool, proto.Metrics{At: now, CPUPct: 12, MemUsedBytes: 1 << 30, DiskUsedBytes: 10 << 30}); err != nil {
		t.Fatal(err)
	}

	code, out := e.do(c, "GET", "/api/v1/admin/control/machine", nil)
	if code != 200 || out["cpuCount"] != float64(2) || out["memTotalBytes"] != float64(4<<30) || out["arch"] != "amd64" {
		t.Fatalf("machine = %d %v", code, out)
	}
	latest, _ := out["latest"].(map[string]any)
	if latest == nil || latest["cpuPct"] != float64(12) || latest["diskUsedBytes"] != float64(10<<30) {
		t.Fatalf("latest = %v", out["latest"])
	}

	code, out = e.do(c, "GET", "/api/v1/admin/control/metrics?range=1h", nil)
	cpu, _ := out["cpuPct"].([]any)
	if code != 200 || len(cpu) != 60 || cpu[len(cpu)-1] != float64(12) || out["diskTotalBytes"] != float64(40<<30) {
		t.Fatalf("metrics = %d %v", code, out)
	}
	if _, ok := out["peak"].(map[string]any); !ok {
		t.Fatalf("no peaks: %v", out)
	}
	if code, _ := e.do(c, "GET", "/api/v1/admin/control/metrics?range=2y", nil); code != 422 {
		t.Fatalf("unknown range = %d", code)
	}

	// Someone who is not an instance admin, even a workspace owner, is refused.
	owner, _ := e.join(c, ws, "owner2@example.com", "owner")
	for _, p := range []string{"/api/v1/admin/control/machine", "/api/v1/admin/control/metrics"} {
		if code, _ := e.do(owner, "GET", p, nil); code != 403 {
			t.Fatalf("workspace owner read %s: %d", p, code)
		}
	}
}

// With no sample yet (the control server just started), now is null, never zeros.
func TestControlMachine_NoSampleYet(t *testing.T) {
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.ControlMachine = &api.ControlMachine{Facts: func() machine.Facts { return machine.Facts{CPUCount: 1} }, Samples: &metrics.Control{}}
	})
	c, _ := e.admin()
	code, out := e.do(c, "GET", "/api/v1/admin/control/machine", nil)
	if v, ok := out["latest"]; code != 200 || !ok || v != nil {
		t.Fatalf("machine = %d %v", code, out)
	}
}
