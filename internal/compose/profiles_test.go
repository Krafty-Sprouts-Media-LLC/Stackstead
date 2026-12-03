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

// A field whose default cannot be read is said read from its variable only
// when a setting takes it, and never also said to have that default
// (#1238 review).
func TestUnreadableDefaultNotes(t *testing.T) {
	p, err := Plan(context.Background(), []byte("services:\n  a:\n    image: busybox\n    shm_size: ${S:-lots}\n  b:\n    image: busybox\n    mem_limit: ${M:-lots}\n    deploy:\n      resources:\n        limits:\n          memory: 1g\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	var r []string
	for _, l := range p.Report {
		r = append(r, l.Text)
	}
	all := strings.Join(r, "\n")
	for _, want := range []string{`a: shm_size is written as "${S:-lots}", whose default cannot be used; it is read from S`, `b: mem_limit is written as "${M:-lots}", which could not be read; it was left out.`} {
		if !strings.Contains(all, want) {
			t.Errorf("no %q in:\n%s", want, all)
		}
	}
	if strings.Contains(all, "until then it is lots") {
		t.Errorf("says the default holds:\n%s", all)
	}
}

// A service with no profile that needs a profiled one through links or
// network_mode keeps it too (#1278 review).
func TestProfiledServiceNeededThroughLinksOrNetworkMode(t *testing.T) {
	file := []byte("services:\n  web:\n    image: nginx:1.27\n    links: [cache]\n  sidecar:\n    image: busybox\n    network_mode: service:vpn\n  cache:\n    image: redis:8\n    profiles: [full]\n  vpn:\n    image: busybox\n    profiles: [full]\n")
	p, err := Plan(context.Background(), file, nil)
	if err != nil {
		t.Fatal(err)
	}
	have := map[string]bool{}
	for _, s := range p.Services {
		have[s.Name] = true
	}
	if !have["cache"] || !have["vpn"] {
		t.Fatalf("services = %v, want cache and vpn kept", have)
	}
}

// Profiles named in Options start their services.
func TestProfilesChosen(t *testing.T) {
	file := []byte("services:\n  web:\n    image: nginx:1.27\n  worker:\n    image: busybox\n    profiles: [prod]\n")
	p, err := PlanWith(context.Background(), file, nil, Options{Profiles: []string{"prod"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Services) != 2 {
		t.Fatalf("services = %+v", p.Services)
	}
}

// What the plan says of a profiled service holds only if it is kept, and a
// build target is kept on its build (#1278 review, #1296).
func TestProfiledNotesSayIfKept(t *testing.T) {
	file := []byte("services:\n  web:\n    image: nginx\n  tests:\n    build:\n      context: .\n      target: test\n    profiles: [test]\n    shm_size: 1g\n  tools:\n    build: ../other\n    profiles: [dev]\n")
	p, err := PlanWith(context.Background(), file, nil, Options{FromRepo: true, KeepProfiled: true})
	if err != nil {
		t.Fatal(err)
	}
	var said []string
	for _, l := range p.Report {
		said = append(said, l.Text)
		if strings.Contains(l.Text, "tests:") && !strings.HasPrefix(l.Text, "If tests is kept: ") || strings.Contains(l.Text, "tools:") && !strings.HasPrefix(l.Text, "If tools is kept: ") {
			t.Fatalf("report line %q, want it said only if kept", l.Text)
		}
	}
	if all := strings.Join(said, "\n"); !strings.Contains(all, "If tools is kept: tools: builds from another repository") {
		t.Fatalf("report = %q", said)
	}
	for _, s := range p.Services {
		if s.Name == "tests" && (s.Build == nil || s.Build.Target != "test") {
			t.Fatalf("tests build = %+v, want the test stage", s.Build)
		}
	}
}
