// Profiles (#1270): a service in a profile is not started by `docker compose
// up`, so it is not imported; the report says what was left out.
package compose

import (
	"context"
	"strings"
	"testing"
)

func TestProfiledServicesAreLeftOut(t *testing.T) {
	file := []byte("services:\n  web:\n    image: nginx:1.27\n  db:\n    image: postgres:18\n  db-test:\n    image: postgres:18\n    profiles: [test]\n  tools:\n    image: busybox\n    profiles: [debug, dev]\n")
	p, err := Plan(context.Background(), file, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, s := range p.Services {
		names = append(names, s.Name)
	}
	for _, d := range p.Databases {
		names = append(names, d.Name)
	}
	got := strings.Join(names, ",")
	if strings.Contains(got, "db-test") || strings.Contains(got, "tools") || !strings.Contains(got, "web") {
		t.Fatalf("imported %s, want web and db only", got)
	}
	var report []string
	for _, l := range p.Report {
		report = append(report, l.Text)
	}
	r := strings.Join(report, "\n")
	if !strings.Contains(r, "db-test") || !strings.Contains(r, "tools") || !strings.Contains(r, "docker compose up") {
		t.Fatalf("report = %s, want the profiled services named", r)
	}
}

// A service with no profile that needs a profiled one: `docker compose up`
// starts the one it needs, so it is imported too.
func TestProfiledServiceNeededByAnotherIsKept(t *testing.T) {
	file := []byte("services:\n  web:\n    image: nginx:1.27\n    depends_on: [cache]\n  cache:\n    image: redis:8\n    profiles: [full]\n")
	p, err := Plan(context.Background(), file, nil)
	if err != nil {
		t.Fatalf("plan: %v", err)
	}
	found := false
	for _, d := range p.Databases {
		found = found || d.Name == "cache"
	}
	for _, s := range p.Services {
		found = found || s.Name == "cache"
	}
	if !found {
		t.Fatalf("cache left out though web needs it: %+v", p)
	}
}
