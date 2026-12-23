// Tests for reading each site's requests, errors and response times from
// Caddy's own per-host metrics.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// histogram writes Caddy's request duration lines for one host, handler and
// code: count requests, all of them under le seconds.
func histogram(host, handler, code string, le float64, count int) string {
	var b strings.Builder
	labels := fmt.Sprintf(`code=%q,handler=%q,host=%q,method="GET",server="https"`, code, handler, host)
	for _, l := range []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10} {
		n := 0
		if l >= le {
			n = count
		}
		fmt.Fprintf(&b, "caddy_http_request_duration_seconds_bucket{%s,le=\"%g\"} %d\n", labels, l, n)
	}
	fmt.Fprintf(&b, "caddy_http_request_duration_seconds_bucket{%s,le=\"+Inf\"} %d\n", labels, count)
	fmt.Fprintf(&b, "caddy_http_request_duration_seconds_count{%s} %d\n", labels, count)
	return b.String()
}

// reader returns a SiteReader that answers each Read with the next text.
func reader(texts ...string) *SiteReader {
	i := 0
	return &SiteReader{Fetch: func(context.Context) (io.ReadCloser, error) {
		t := texts[min(i, len(texts)-1)]
		i++
		return io.NopCloser(strings.NewReader(t)), nil
	}}
}

func one(t *testing.T, got []proto.SiteSample, host string) proto.SiteSample {
	t.Helper()
	for _, s := range got {
		if s.Host == host {
			return s
		}
	}
	t.Fatalf("no sample for %s in %+v", host, got)
	return proto.SiteSample{}
}

func TestCaddyConfigEnablesPerHostMetrics(t *testing.T) {
	b, err := buildCaddyConfig(proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"a.example"}, Upstreams: []string{"x:80"}}}}, Ports{HTTP: 80, HTTPS: 443, Admin: "127.0.0.1:2019"})
	if err != nil {
		t.Fatal(err)
	}
	var c struct {
		Apps struct {
			HTTP struct {
				Metrics struct {
					PerHost bool `json:"per_host"`
				} `json:"metrics"`
			} `json:"http"`
		} `json:"apps"`
	}
	if err := json.Unmarshal(b, &c); err != nil || !c.Apps.HTTP.Metrics.PerHost {
		t.Fatalf("per-host metrics are off: %s", b)
	}
}

func TestSiteReaderParsesRealCaddyOutput(t *testing.T) {
	real, err := os.ReadFile("testdata/caddy-metrics.txt")
	if err != nil {
		t.Fatal(err)
	}
	r := reader("", string(real))
	hosts := map[string]string{"shop.example.com": "svc-shop", "api.example.com": "svc-api"}
	if got, err := r.Read(context.Background(), hosts); err != nil || len(got) != 0 {
		t.Fatalf("first read = %+v, %v; want nothing (it only sets the starting counts)", got, err)
	}
	got, err := r.Read(context.Background(), hosts)
	if err != nil {
		t.Fatal(err)
	}
	shop, api := one(t, got, "shop.example.com"), one(t, got, "api.example.com")
	if shop.ServiceID != "svc-shop" || shop.Requests != 3 || shop.R2xx != 3 || shop.R5xx != 0 || shop.P50Ms <= 0 || shop.P50Ms > 5 {
		t.Fatalf("shop = %+v", shop)
	}
	if api.Requests != 1 || api.R5xx != 1 {
		t.Fatalf("api = %+v", api)
	}
}

func TestSiteReaderDeltas(t *testing.T) {
	hosts := map[string]string{"a.example": "svc"}
	r := reader(histogram("a.example", "reverse_proxy", "200", 0.05, 10),
		histogram("a.example", "reverse_proxy", "200", 0.05, 25)+histogram("a.example", "reverse_proxy", "502", 0.05, 4))
	_, _ = r.Read(context.Background(), hosts)
	got, _ := r.Read(context.Background(), hosts)
	a := one(t, got, "a.example")
	if a.Requests != 19 || a.R2xx != 15 || a.R5xx != 4 {
		t.Fatalf("deltas = %+v, want 19 requests: 15 ok and 4 server errors", a)
	}
}

func TestSiteReaderCountsOnlyTheLastHandler(t *testing.T) {
	hosts := map[string]string{"a.example": "svc"}
	// Caddy counts a request once per handler in its chain: encode, then reverse_proxy.
	r := reader("", histogram("a.example", "encode", "200", 0.05, 7)+histogram("a.example", "reverse_proxy", "200", 0.05, 7))
	_, _ = r.Read(context.Background(), hosts)
	got, _ := r.Read(context.Background(), hosts)
	if a := one(t, got, "a.example"); a.Requests != 7 {
		t.Fatalf("requests = %d, want 7 (not counted once per handler)", a.Requests)
	}
}

func TestSiteReaderCounterResetSkipsInterval(t *testing.T) {
	hosts := map[string]string{"a.example": "svc"}
	r := reader(histogram("a.example", "reverse_proxy", "200", 0.05, 100), histogram("a.example", "reverse_proxy", "200", 0.05, 3), histogram("a.example", "reverse_proxy", "200", 0.05, 8))
	_, _ = r.Read(context.Background(), hosts)
	if got, _ := r.Read(context.Background(), hosts); len(got) != 0 {
		t.Fatalf("after Caddy restarted = %+v, want the interval skipped", got)
	}
	got, _ := r.Read(context.Background(), hosts)
	if a := one(t, got, "a.example"); a.Requests != 5 {
		t.Fatalf("next interval = %d requests, want 5", a.Requests)
	}
}

func TestSiteReaderPercentiles(t *testing.T) {
	hosts := map[string]string{"a.example": "svc"}
	r := reader("", histogram("a.example", "reverse_proxy", "200", 0.1, 90)+histogram("a.example", "reverse_proxy", "201", 2.5, 10))
	_, _ = r.Read(context.Background(), hosts)
	got, _ := r.Read(context.Background(), hosts)
	a := one(t, got, "a.example")
	if a.P50Ms <= 0 || a.P50Ms > 100 {
		t.Fatalf("p50 = %v ms, want under 100", a.P50Ms)
	}
	if a.P95Ms <= 1000 || a.P95Ms > 2500 {
		t.Fatalf("p95 = %v ms, want between 1 s and 2.5 s", a.P95Ms)
	}
}

func TestSiteReaderDropsUnknownHosts(t *testing.T) {
	r := reader("", histogram("stranger.example", "reverse_proxy", "200", 0.05, 5))
	_, _ = r.Read(context.Background(), map[string]string{"a.example": "svc"})
	got, _ := r.Read(context.Background(), map[string]string{"a.example": "svc"})
	if len(got) != 1 || got[0].Host != "a.example" {
		t.Fatalf("got %+v, want hosts Stackstead does not route dropped", got)
	}
}

// A quiet address is 0 requests, never left out: left out means not measured (#2157).
func TestSiteReaderReportsQuietHosts(t *testing.T) {
	hosts := map[string]string{"a.example": "svc", "never.example": "svc2"}
	r := reader(histogram("a.example", "reverse_proxy", "200", 0.05, 10))
	_, _ = r.Read(context.Background(), hosts)
	got, _ := r.Read(context.Background(), hosts)
	for _, h := range []string{"a.example", "never.example"} {
		if x := one(t, got, h); x.Requests != 0 || x.P50Ms != 0 || x.ServiceID != hosts[h] {
			t.Fatalf("%s = %+v, want 0 requests", h, x)
		}
	}
}
