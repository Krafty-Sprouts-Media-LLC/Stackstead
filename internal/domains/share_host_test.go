package domains_test

import (
	"context"
	"strings"
	"testing"

	"github.com/google/uuid"
)

// #2062: one address on two parts of an app, each with its own path, as
// Countlytics' web and /ingest on jobs: both are saved and both route; the
// same path twice, the host with no path twice, and the host on another app
// are refused; removing one leaves the other.
func TestOneHostOnTwoPartsByPath(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	var env uuid.UUID
	if err := f.pool.QueryRow(ctx, `select environment_id from services where id = $1`, f.web).Scan(&env); err != nil {
		t.Fatal(err)
	}
	jobs := f.must(t, admin, "service.create", map[string]any{"environmentId": env, "name": "jobs", "image": "nginx", "tag": "1",
		"settings": map[string]any{"port": 8788}})["id"].(uuid.UUID)
	_, _ = f.pool.Exec(ctx, `update services set live_settings = settings, live_image = image, live_tag = tag where id = $1`, jobs)

	f.must(t, admin, "domain.add", map[string]any{"serviceId": f.web, "host": "count.example.com"})
	if _, err := f.pool.Exec(ctx, `update domains set cert = '{"host":"count.example.com","notAfter":"2027-03-01T00:00:00Z"}'`); err != nil {
		t.Fatal(err)
	}
	f.must(t, admin, "domain.add", map[string]any{"serviceId": jobs, "host": "Count.example.com", "pathPrefix": "/ingest"})
	// The host's certificate is jobs' address's too, from the start (#2093).
	var certs int
	if err := f.pool.QueryRow(ctx, `select count(*) from domains where cert->>'notAfter' = '2027-03-01T00:00:00Z'`).Scan(&certs); err != nil || certs != 2 {
		t.Fatalf("addresses with the host's certificate = %d, %v; want both", certs, err)
	}

	// Both route, /ingest to jobs and the rest to web.
	if err := f.eng.PushDesired(ctx, f.srv, nil); err != nil {
		t.Fatal(err)
	}
	f.hub.mu.Lock()
	routes := f.hub.desired[len(f.hub.desired)-1].Proxy.Routes
	f.hub.mu.Unlock()
	got := map[string]string{}
	for _, r := range routes {
		for _, h := range r.Hosts {
			if h == "count.example.com" {
				got[r.PathPrefix] = r.ServiceID
			}
		}
	}
	if got[""] != f.web.String() || got["/ingest"] != jobs.String() || len(got) != 2 {
		t.Fatalf("routes for count.example.com = %v (web %s, jobs %s)", got, f.web, jobs)
	}

	for _, c := range []struct {
		in   map[string]any
		want string
	}{
		{map[string]any{"serviceId": jobs, "host": "count.example.com", "pathPrefix": "ingest/"}, "count.example.com/ingest is already on jobs"},
		{map[string]any{"serviceId": jobs, "host": "count.example.com"}, "give this part its own path"},
	} {
		if _, err := f.exec(admin, "domain.add", c.in); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v = %v, want %q", c.in, err, c.want)
		}
	}
	// Another app cannot share it, with any path.
	_, _, blog := f.app(t, "Blog", "production", "web")
	if _, err := f.exec(admin, "domain.add", map[string]any{"serviceId": blog, "host": "count.example.com", "pathPrefix": "/blog"}); err == nil ||
		!strings.Contains(err.Error(), "already on one of your other apps") {
		t.Fatalf("another app = %v", err)
	}

	// Removing web's leaves jobs' /ingest.
	var id uuid.UUID
	_ = f.pool.QueryRow(ctx, `select id from domains where service_id = $1`, f.web).Scan(&id)
	f.must(t, admin, "domain.remove", map[string]any{"id": id})
	var left string
	if err := f.pool.QueryRow(ctx, `select string_agg(host || coalesce(path_prefix, ''), ',') from domains`).Scan(&left); err != nil || left != "count.example.com/ingest" {
		t.Fatalf("left = %q, %v", left, err)
	}
}
