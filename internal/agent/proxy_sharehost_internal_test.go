package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #2062: one host on two parts. /ingest forces HTTPS, the rest of the host
// does not: over plain HTTP, only /ingest is sent to HTTPS, and the rest is
// still served by web.
func TestProxyConfig_PathHTTPSRedirectKeepsToItsPath(t *testing.T) {
	got := caddyJSON(t, proto.ProxyConfig{Routes: []proto.Route{
		{Hosts: []string{"count.example.com"}, Upstreams: []string{"10.0.0.5:8790"}},
		{Hosts: []string{"count.example.com"}, Upstreams: []string{"10.0.0.6:8788"}, PathPrefix: "/ingest", ForceHTTPS: true},
	}})
	routes, _ := dig(got, "apps", "http", "servers", "http", "routes").([]any)
	if len(routes) != 2 {
		t.Fatalf("http routes = %v", routes)
	}
	first, _ := json.Marshal(routes[0])
	second, _ := json.Marshal(routes[1])
	if !strings.Contains(string(first), `"path":["/ingest","/ingest/*"]`) || !strings.Contains(string(first), "https://") {
		t.Fatalf("the first plain-HTTP route = %s, want /ingest sent to HTTPS", first)
	}
	if !strings.Contains(string(second), "10.0.0.5:8790") || strings.Contains(string(second), `"path"`) {
		t.Fatalf("the second plain-HTTP route = %s, want web serving the rest", second)
	}
}
