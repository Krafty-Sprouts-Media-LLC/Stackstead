// Tests for the Dokploy API client: the key goes in the x-api-key header,
// answers decode into Dokploy's own field names, a refused key is ErrKey,
// and no error ever carries the key.
package dokploy_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
)

const key = "dk_test_SECRET_KEY_123"

// fake answers /api/<route> from testdata/<route>.json, or with the given status.
func fake(t *testing.T, status int, seen *http.Request) *dokploy.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if seen != nil {
			*seen = *r
		}
		if status != 200 {
			w.WriteHeader(status)
			_, _ = w.Write([]byte(`{"message":"Unauthorized"}`))
			return
		}
		route := strings.TrimPrefix(r.URL.Path, "/api/")
		b, err := os.ReadFile("testdata/" + route + ".json")
		if err != nil {
			w.WriteHeader(404)
			return
		}
		_, _ = w.Write(b)
	}))
	t.Cleanup(srv.Close)
	return &dokploy.Client{BaseURL: srv.URL + "/", APIKey: key}
}

func TestClientSendsKeyHeader(t *testing.T) {
	var seen http.Request
	c := fake(t, 200, &seen)
	if _, err := c.Projects(context.Background()); err != nil {
		t.Fatal(err)
	}
	if seen.Header.Get("x-api-key") != key || seen.URL.Path != "/api/project.all" || seen.Method != http.MethodGet {
		t.Fatalf("request = %s %s key %q", seen.Method, seen.URL.Path, seen.Header.Get("x-api-key"))
	}
}

func TestProjectsDecodesEnvironmentsAndServices(t *testing.T) {
	ps, err := fake(t, 200, nil).Projects(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(ps) != 1 || ps[0].Name != "Lakeside Florist" || len(ps[0].Environments) != 2 {
		t.Fatalf("projects = %+v", ps)
	}
	e := ps[0].Environments[0]
	if e.Name != "production" || len(e.Applications) != 1 || len(e.Compose) != 1 || len(e.Postgres) != 1 || len(e.Redis) != 1 {
		t.Fatalf("environment = %+v", e)
	}
	if e.Applications[0].ID != "a1" || e.Applications[0].AppName != "shop-web-x8k2" || e.Redis[0].ServerID == nil || *e.Redis[0].ServerID != "s2" {
		t.Fatalf("refs = %+v %+v", e.Applications[0], e.Redis[0])
	}
}

func TestApplicationDecodesDomainsAndMounts(t *testing.T) {
	var seen http.Request
	a, err := fake(t, 200, &seen).Application(context.Background(), "a1")
	if err != nil {
		t.Fatal(err)
	}
	if seen.URL.RawQuery != "applicationId=a1" {
		t.Fatalf("query = %q", seen.URL.RawQuery)
	}
	if a.BuildType != "dockerfile" || a.SourceType != "github" || a.Owner != "lakeside" || a.Branch != "main" || a.Replicas != 2 {
		t.Fatalf("application = %+v", a)
	}
	if len(a.Domains) != 1 || a.Domains[0].Host != "lakesideflorist.example" || a.Domains[0].Port != 3000 || !a.Domains[0].HTTPS {
		t.Fatalf("domains = %+v", a.Domains)
	}
	if len(a.Mounts) != 2 || a.Mounts[0].Type != "volume" || a.Mounts[0].VolumeName != "shop-uploads" || a.Mounts[1].Content != `{"a":1}` {
		t.Fatalf("mounts = %+v", a.Mounts)
	}
	if len(a.WatchPaths) != 1 || !strings.Contains(a.Env, "STRIPE_KEY=${{project.STRIPE}}") {
		t.Fatalf("watch paths and env = %v %q", a.WatchPaths, a.Env)
	}
}

func TestDatabaseEachEngine(t *testing.T) {
	c := fake(t, 200, nil)
	pg, err := c.Database(context.Background(), "postgres", "pg1")
	if err != nil {
		t.Fatal(err)
	}
	if pg.ID != "pg1" || pg.DatabaseName != "shop" || pg.DatabaseUser != "shop" || pg.DatabasePassword != "s3cret-pw" || pg.DockerImage != "postgres:14" || len(pg.Mounts) != 1 {
		t.Fatalf("postgres = %+v", pg)
	}
	r, err := c.Database(context.Background(), "redis", "r1")
	if err != nil || r.ID != "r1" || r.DatabasePassword != "redis-pw" {
		t.Fatalf("redis = %+v %v", r, err)
	}
	mb, err := c.Database(context.Background(), "mariadb", "mb1")
	if err != nil || mb.ID != "mb1" || mb.DatabaseRootPassword != "root-pw" {
		t.Fatalf("mariadb = %+v %v", mb, err)
	}
	if _, err := c.Database(context.Background(), "oracle", "x"); err == nil {
		t.Fatal("an unknown engine was accepted")
	}
}

func TestUnauthorizedIsErrKey(t *testing.T) {
	_, err := fake(t, 401, nil).Projects(context.Background())
	if !errors.Is(err, dokploy.ErrKey) {
		t.Fatalf("err = %v, want ErrKey", err)
	}
}

func TestErrorsNeverCarryTheKey(t *testing.T) {
	for _, status := range []int{401, 500} {
		_, err := fake(t, status, nil).Projects(context.Background())
		if err == nil || strings.Contains(err.Error(), key) {
			t.Fatalf("status %d: err = %v", status, err)
		}
	}
	c := &dokploy.Client{BaseURL: "http://127.0.0.1:1/", APIKey: key}
	if _, err := c.Projects(context.Background()); err == nil || strings.Contains(err.Error(), key) {
		t.Fatalf("unreachable: err = %v", err)
	}
}

func TestServersAndPublicIP(t *testing.T) {
	c := fake(t, 200, nil)
	ss, err := c.Servers(context.Background())
	if err != nil || len(ss) != 1 || ss[0].ServerID != "s2" || ss[0].IPAddress != "203.0.113.7" || ss[0].Port != 2222 {
		t.Fatalf("servers = %+v %v", ss, err)
	}
	ip, err := c.PublicIP(context.Background())
	if err != nil || ip != "203.0.113.5" {
		t.Fatalf("public ip = %q %v", ip, err)
	}
}
