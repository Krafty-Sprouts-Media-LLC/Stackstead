package compose

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// depends_on with condition: service_healthy makes the part wait; a
// database Stackstead runs is healthy first anyway, and a plain depends_on
// orders nothing (#881).
func TestDependsOnServiceHealthyWaits(t *testing.T) {
	file := []byte(`services:
  web:
    image: ghcr.io/teme/web:1
    depends_on:
      installer: {condition: service_healthy}
      db: {condition: service_healthy}
      cache: {condition: service_started}
  installer:
    image: ghcr.io/teme/web:1
  db:
    image: postgres:17
  cache:
    image: ghcr.io/teme/cache:1
`)
	p, err := PlanWith(context.Background(), file, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	var web PlannedService
	for _, s := range p.Services {
		if s.Name == "web" {
			web = s
		}
	}
	if !slices.Equal(web.Settings.WaitFor, []string{"installer"}) {
		t.Fatalf("web waits for %v, want installer", web.Settings.WaitFor)
	}
	var said []string
	for _, l := range p.Report {
		said = append(said, l.Text)
	}
	all := strings.Join(said, "\n")
	if !strings.Contains(all, "web: starts once installer is healthy") || !strings.Contains(all, "depends_on (cache) does not order starts") {
		t.Fatalf("report = %s", all)
	}
}

// A service named with capitals is waited for by its part's lowercase name.
func TestDependsOnServiceHealthyLowercase(t *testing.T) {
	file := []byte("services:\n  web:\n    image: ghcr.io/teme/web:1\n    depends_on:\n      Installer: {condition: service_healthy}\n  Installer:\n    image: ghcr.io/teme/web:1\n")
	p, err := PlanWith(context.Background(), file, nil, Options{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range p.Services {
		if s.Name == "web" && !slices.Equal(s.Settings.WaitFor, []string{"installer"}) {
			t.Fatalf("web waits for %v, want installer", s.Settings.WaitFor)
		}
		if err := s.Settings.Check(); err != nil {
			t.Fatalf("%s: %v", s.Name, err)
		}
	}
}

// A dropped wait is said: one on a service not made as a part warns; one on
// a database Stackstead runs is kept aside, so the part waits for it again if
// it is made a plain part (#881 review).
func TestDroppedWaitsAreSaid(t *testing.T) {
	p := ImportPlan{
		Services: []PlannedService{
			{Name: "web", Settings: settingsWaiting("ghost", "db", "installer", "Cache")},
			{Name: "cache"},
			{Name: "installer"},
			{Name: "db"},
		},
		Databases: []PlannedDatabase{{Name: "db", Engine: "postgres"}},
	}
	waitsFor(&p)
	web := p.Services[0]
	if !slices.Equal(web.Settings.WaitFor, []string{"installer", "cache"}) || !slices.Equal(web.WaitsForDatabases, []string{"db"}) {
		t.Fatalf("web = %+v", web)
	}
	var said []string
	for _, l := range p.Report {
		said = append(said, l.Text)
	}
	all := strings.Join(said, "\n")
	if strings.Contains(all, "waits for Cache to be healthy, which is not made") {
		t.Fatalf("a name in other letters is said dropped: %s", all)
	}
	if !strings.Contains(all, "web: waits for ghost to be healthy, which is not made as a part, so it does not wait for it.") ||
		!strings.Contains(all, "web: waits for db, a database Stackstead runs, which is healthy before any part starts.") {
		t.Fatalf("report = %s", all)
	}
}

func settingsWaiting(names ...string) services.Settings {
	s := services.Defaults()
	s.WaitFor = names
	return s
}
