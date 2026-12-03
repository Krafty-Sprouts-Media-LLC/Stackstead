// The control server's own machine (#827): what it is, how busy it is now and
// its charts, for instance admins, read the way a server's helper reports
// them (package machine) and kept as rows of kind "control" (package metrics).
package api

import (
	"net/http"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/machine"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
)

// ControlMachine is the control server's own machine: its facts, read again
// on each request (a disk grown while it runs shows at once), and the samples
// it keeps of itself.
type ControlMachine struct {
	Facts   func() machine.Facts
	Samples *metrics.Control
}

func (s *server) mountControlMachine(h func(string, http.HandlerFunc)) {
	admin := func(f http.HandlerFunc) http.HandlerFunc { return s.requireSession(false, s.requireInstanceAdmin(f)) }
	h("GET /api/v1/admin/control/machine", admin(s.controlMachine))
	h("GET /api/v1/admin/control/metrics", admin(s.controlMetrics))
}

// controlMachine answers what the machine is and its last sample; latest is
// null while there is no fresh one, never zeros.
func (s *server) controlMachine(w http.ResponseWriter, _ *http.Request) {
	f := s.ControlMachine.Facts()
	writeJSON(w, 200, map[string]any{
		"hostname": f.Hostname, "os": f.OS, "osVersion": f.OSVersion, "arch": f.Arch,
		"cpuCount": f.CPUCount, "memTotalBytes": f.MemTotalBytes, "diskTotalBytes": f.DiskTotalBytes,
		"latest": s.ControlMachine.Samples.Latest(s.Now()),
	})
}

// controlMetrics answers the control server's charts in the shape of a server's.
func (s *server) controlMetrics(w http.ResponseWriter, r *http.Request) {
	rng, err := metrics.ParseRange(r.URL.Query().Get("range"))
	if err != nil {
		WriteError(w, invalid("Choose a time range: 1h, 6h, 24h, 7d or 30d."), s.Logf)
		return
	}
	c, err := metrics.Points(r.Context(), s.Pool, metrics.KindControl, metrics.ControlSubject, metrics.Names[metrics.KindControl], rng, s.Now())
	if err != nil {
		WriteError(w, err, s.Logf)
		return
	}
	f := s.ControlMachine.Facts()
	out := map[string]any{
		"range": rng.Name, "stepSeconds": int(rng.Step.Seconds()), "times": c.Times,
		"memTotalBytes": f.MemTotalBytes, "diskTotalBytes": f.DiskTotalBytes, "fullInDays": nil,
	}
	peak := map[string]any{}
	for name, key := range metricKeys {
		out[key] = c.Avg[name]
		peak[key] = c.Peak[name]
	}
	out["peak"] = peak
	if l := s.ControlMachine.Samples.Latest(s.Now()); l != nil {
		if days, growing, err := alerts.ControlDiskFullIn(r.Context(), s.Pool, f.DiskTotalBytes, l.DiskUsedBytes, s.Now()); err == nil && growing {
			out["fullInDays"] = days
		}
	}
	writeJSON(w, 200, out)
}
