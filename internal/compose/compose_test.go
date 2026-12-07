// Tests for Compose import: mapping stacks onto services, reporting what is
// not supported in plain words, never showing values, and re-import staging
// only the differences.
package compose_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/compose"
)

func load(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func plan(t *testing.T, file []byte, files map[string][]byte) compose.ImportPlan {
	t.Helper()
	p, err := compose.Plan(context.Background(), file, files)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func svc(p compose.ImportPlan, name string) *compose.PlannedService {
	for i := range p.Services {
		if p.Services[i].Name == name {
			return &p.Services[i]
		}
	}
	return nil
}

func report(p compose.ImportPlan) string {
	var b strings.Builder
	for _, l := range p.Report {
		b.WriteString(l.Level + ": " + l.Text + "\n")
	}
	return b.String()
}

func TestPlan_WordPressStack(t *testing.T) {
	p := plan(t, load(t, "wordpress.yaml"), nil)
	wp, cron, db := svc(p, "wordpress"), svc(p, "cron"), svc(p, "db")
	if wp == nil || cron == nil || db == nil {
		t.Fatalf("services = %+v", p.Services)
	}
	if wp.Image != "wordpress" || wp.Tag != "6.8-php8.3" || wp.Settings.Port != 80 {
		t.Fatalf("wordpress = %+v", wp)
	}
	// The cron sidecar shares the uploads volume, by name.
	if len(wp.Settings.Volumes) != 1 || len(cron.Settings.Volumes) != 1 || wp.Settings.Volumes[0].Name != cron.Settings.Volumes[0].Name {
		t.Fatalf("volumes: wordpress %+v, cron %+v", wp.Settings.Volumes, cron.Settings.Volumes)
	}
	if strings.Join(cron.Settings.Command, " ") != "sh -c while true; do php /var/www/html/wp-cron.php; sleep 300; done" {
		t.Fatalf("cron command = %v", cron.Settings.Command)
	}
	// Redis and MariaDB are offered as managed databases (#96), MariaDB on
	// its own line, with the volume an earlier run of the stack filled.
	if len(p.Databases) != 2 || p.Databases[0].Name != "cache" || p.Databases[0].Engine != "redis" || p.Databases[0].Version != "8" {
		t.Fatalf("databases = %+v", p.Databases)
	}
	if d := p.Databases[1]; d.Name != "db" || d.Engine != "mariadb" || d.Version != "11.4" || d.Moving || d.DataVolume != "db-data" || d.Database != "wp" {
		t.Fatalf("db = %+v", d)
	}
	if !strings.Contains(report(p), "depends_on") {
		t.Fatalf("start order not explained: %s", report(p))
	}
}

func TestPlan_BuildIsUnsupportedWithMessage(t *testing.T) {
	dir := filepath.Join("testdata", "nginx-app")
	file := load(t, "nginx-app/compose.yaml")
	conf, _ := os.ReadFile(filepath.Join(dir, "nginx.conf"))
	p := plan(t, file, map[string][]byte{"nginx.conf": conf})
	r := report(p)
	if !strings.Contains(r, "unsupported: api: builds its image from source. Add it with Add an app, or set its repository in Source & build.") {
		t.Fatalf("report = %s", r)
	}
	if svc(p, "api") != nil {
		t.Fatal("a service that builds from source was imported")
	}
	web := svc(p, "web")
	if web == nil || len(web.Vars) != 1 || web.Vars[0].AsFile != "/etc/nginx/conf.d/default.conf" || !strings.Contains(web.Vars[0].Value, "proxy_pass") {
		t.Fatalf("the pasted nginx config is not mounted: %+v", web)
	}
}

func TestPlan_DokployNetworkDropped(t *testing.T) {
	r := report(plan(t, load(t, "wordpress.yaml"), nil))
	if !strings.Contains(r, "dokploy-network") || !strings.Contains(r, "own private network") || !strings.Contains(r, "traefik") {
		t.Fatalf("report = %s", r)
	}
}

func TestPlan_RequiredVarsCollected(t *testing.T) {
	p := plan(t, load(t, "wordpress.yaml"), nil)
	wp := svc(p, "wordpress")
	if !slices.Contains(wp.Settings.RequiredVars, "DB_PASSWORD") {
		t.Fatalf("required = %v", wp.Settings.RequiredVars)
	}
	// The variable that refers to ${DB_PASSWORD} is kept as a reference, filled
	// in at deploy: dropping it left WordPress without its database password
	// (found in the Phase 2 acceptance run).
	var ref *compose.PlannedVar
	for i, v := range wp.Vars {
		if v.Name == "WORDPRESS_DB_PASSWORD" {
			ref = &wp.Vars[i]
		}
	}
	if ref == nil || ref.Value != "${DB_PASSWORD}" || !ref.Expand {
		t.Fatalf("WORDPRESS_DB_PASSWORD = %+v, want a reference to ${DB_PASSWORD}", ref)
	}
	db := svc(p, "db")
	for _, v := range db.Vars {
		if v.Name == "MARIADB_ROOT_PASSWORD" && !v.Secret {
			t.Fatal("a password was imported as a plain variable")
		}
	}
}

func TestPlan_ReportHasNoValues(t *testing.T) {
	p := plan(t, load(t, "wordpress.yaml"), nil)
	b, _ := json.Marshal(p.Report)
	for _, secret := range []string{"rootsecret-literal", "WP_CACHE"} {
		if strings.Contains(string(b), secret) {
			t.Fatalf("the report shows a value (%s): %s", secret, b)
		}
	}
}

func TestDiff_OnlyDifferences(t *testing.T) {
	before := plan(t, load(t, "wordpress.yaml"), nil)
	changed := strings.Replace(string(load(t, "wordpress.yaml")), "wordpress:6.8-php8.3\n    ports", "wordpress:6.9-php8.3\n    ports", 1)
	after := plan(t, []byte(changed), nil)
	d := compose.Diff(before, after)
	if len(d.Changed) != 1 || d.Changed[0].Name != "wordpress" || len(d.Added) != 0 || len(d.Removed) != 0 {
		t.Fatalf("diff = %+v", d)
	}
}

// A Compose file can never make the control server read its own files:
// include, extends from another file and env_file are refused (issue #107).
func TestPlan_RefusesFilesOutsideTheImport(t *testing.T) {
	for name, file := range map[string]string{
		"env_file":        "services:\n  web:\n    image: nginx\n    env_file: /etc/stackstead/brain.env\n",
		"include":         "include:\n  - /etc/stackstead/other.yaml\nservices:\n  web:\n    image: nginx\n",
		"extends file":    "services:\n  web:\n    image: nginx\n    extends:\n      file: /etc/passwd\n      service: x\n",
		"relative up":     "services:\n  web:\n    image: nginx\n    extends:\n      file: ../../secrets.yaml\n      service: x\n",
		"second document": "services:\n  web:\n    image: nginx\n---\nservices:\n  web:\n    env_file: /etc/stackstead/brain.env\n",
		"label_file":      "services:\n  web:\n    image: nginx\n    label_file: /etc/stackstead/brain.env\n",
		"merge key":       "x-base: &base\n  env_file: /etc/stackstead/brain.env\nservices:\n  web:\n    image: nginx\n    <<: *base\n",
		"unknown key":     "services:\n  web:\n    image: nginx\n    some_future_key: /etc/passwd\n",
		"top-level key":   "models:\n  m:\n    model: x\nservices:\n  web:\n    image: nginx\n",
	} {
		_, err := compose.Plan(context.Background(), []byte(file), nil)
		if err == nil || !strings.Contains(err.Error(), "not supported") {
			t.Errorf("%s: Plan = %v, want a refusal", name, err)
		}
	}
	// extends within the same file still works.
	same := "services:\n  base:\n    image: nginx\n  web:\n    extends:\n      service: base\n"
	if _, err := compose.Plan(context.Background(), []byte(same), nil); err != nil {
		t.Fatalf("extends in the same file = %v", err)
	}
}

// Add an app: a build: service is built from its repository (plan Task 2).
func TestPlanBuildFromRepo(t *testing.T) {
	file := []byte(`services:
  app:
    build:
      context: ./app
      dockerfile: Dockerfile
    command: ["node", "src/server.js"]
  worker:
    build: .
  remote:
    build: https://github.com/acme/x.git
`)
	p, err := compose.PlanWith(context.Background(), file, nil, compose.Options{FromRepo: true})
	if err != nil {
		t.Fatal(err)
	}
	app, worker := svc(p, "app"), svc(p, "worker")
	if app == nil || app.Build == nil || app.Build.Dockerfile != "app/Dockerfile" || app.Build.Context != "app" || app.Image != "" {
		t.Fatalf("app = %+v", app)
	}
	if worker == nil || worker.Build == nil || worker.Build.Dockerfile != "Dockerfile" || worker.Build.Context != "." {
		t.Fatalf("worker = %+v", worker)
	}
	if svc(p, "remote") != nil || !strings.Contains(report(p), "remote: builds from another repository") {
		t.Fatalf("remote kept, report %s", report(p))
	}
	if strings.Contains(report(p), "app: builds its image") {
		t.Fatalf("app refused: %s", report(p))
	}
}

// A Compose healthcheck's timeout is how long one try may take, not how long
// a new copy has to become healthy: Happy's 10s timeout gave its first
// deploy 10 seconds in all (issue found on the owner's test server).
func TestPlanHealthTimeoutIsPerTry(t *testing.T) {
	file := []byte("services:\n  app:\n    image: node:20\n    healthcheck:\n      test: [\"CMD\", \"wget\", \"-q\", \"--spider\", \"http://localhost:3000/healthz\"]\n      interval: 30s\n      timeout: 10s\n      retries: 3\n      start_period: 10s\n")
	p, err := compose.PlanWith(context.Background(), file, nil, compose.Options{})
	if err != nil {
		t.Fatal(err)
	}
	h := svc(p, "app").Settings.Health
	if h.Kind != "exec" || h.Timeout.Duration < 5*time.Minute {
		t.Fatalf("health %+v: a new copy gets at least the usual 5 minutes", h)
	}
	long := []byte("services:\n  app:\n    image: node:20\n    healthcheck:\n      test: [\"CMD\", \"true\"]\n      interval: 2m\n      timeout: 30s\n      retries: 5\n      start_period: 1m\n")
	p, _ = compose.PlanWith(context.Background(), long, nil, compose.Options{})
	if got := svc(p, "app").Settings.Health.Timeout.Duration; got != 13*time.Minute+30*time.Second {
		t.Fatalf("a longer window from the file = %s, want 13m30s (start 1m + 5 tries of 2m30s)", got)
	}
}

// MariaDB and MySQL (#96, decision 0020 section 7): a tag on a line keeps
// it; an older one moves up to the oldest line above it, never down; a
// newer one stays an app; one naming no version gets the newest line a new
// part picks, and the version of any data on the server decides later.
func TestPlanMySQLLines(t *testing.T) {
	for _, c := range []struct{ image, version, note string }{
		{"mariadb:11.4", "11.4", ""},
		{"mariadb:11.4.5-noble", "11.4", ""},
		{"mariadb:10.6", "10.11", "becomes MariaDB 10.11"},
		{"mariadb:11.0", "11.4", "becomes MariaDB 11.4"},
		{"mysql:8.0", "8.4", "becomes MySQL 8.4"},
		{"mysql:5.7", "8.4", "becomes MySQL 8.4"},
		{"mysql:8.4.3", "8.4", ""},
		{"mysql:9.1", "", "runs MySQL 9.1, newer than Stackstead offers (8.4). It stays an app."},
		{"mariadb:13.0", "", "newer than Stackstead offers (12.3)"},
		{"mariadb:latest", "12.3", "names no version"},
		{"mariadb:lts", "12.3", "names no version"},
		{"mysql", "8.4", "names no version"},
		{"mariadb:11", "12.3", "names no version"},
	} {
		p, err := compose.Plan(context.Background(), []byte("name: Shop\nservices:\n  db:\n    image: "+c.image+"\n    volumes: [\"data:/var/lib/mysql\"]\nvolumes:\n  data: {}\n"), nil)
		if err != nil {
			t.Fatal(err)
		}
		if p.Project != "shop" {
			t.Fatalf("project = %q", p.Project)
		}
		switch {
		case c.version == "" && len(p.Databases) != 0:
			t.Errorf("%s is offered: %+v", c.image, p.Databases)
		case c.version != "" && (len(p.Databases) != 1 || p.Databases[0].Version != c.version || p.Databases[0].DataVolume != "data" ||
			p.Databases[0].Moving != strings.Contains(c.note, "no version")):
			t.Errorf("%s: %+v, want %s", c.image, p.Databases, c.version)
		}
		if r := report(p); c.note != "" && !strings.Contains(r, c.note) || c.note == "" && strings.Contains(r, "becomes") {
			t.Errorf("%s: %s", c.image, r)
		}
	}
}

// A Valkey service becomes a Valkey database Stackstead runs (#864).
func TestPlanValkeyIsAManagedDatabase(t *testing.T) {
	p, err := compose.Plan(context.Background(), []byte("services:\n  web:\n    image: nginx:1.27\n  cache:\n    image: valkey/valkey:8.1-alpine\n"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Databases) != 1 || p.Databases[0].Name != "cache" || p.Databases[0].Engine != "valkey" || p.Databases[0].Version != "8" {
		t.Fatalf("databases = %+v", p.Databases)
	}
}

// A Valkey tag Stackstead does not run becomes the one that reads its data,
// so choosing "managed" never fails the import (#864).
func TestPlanValkeyVersionIsOneStacksteadRuns(t *testing.T) {
	for tag, want := range map[string]string{"7.2": "8", "latest": "9", "9.0.2": "9"} {
		p, err := compose.Plan(context.Background(), []byte("services:\n  cache:\n    image: valkey/valkey:"+tag+"\n"), nil)
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Databases) != 1 || p.Databases[0].Version != want {
			t.Errorf("%s: databases = %+v, want version %s", tag, p.Databases, want)
		}
	}
}
