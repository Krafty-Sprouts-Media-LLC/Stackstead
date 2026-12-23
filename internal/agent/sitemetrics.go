// Each site's requests, errors and response times, read from the web proxy's
// own counters (Caddy's per-host metrics on its admin address). Counters only
// grow, so each read reports what changed since the previous one.
package agent

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// durationMetric is Caddy's histogram of request times, labelled by host,
// handler and status code.
const durationMetric = "caddy_http_request_duration_seconds"

// countedHandlers are the handlers that end a request. Caddy counts a request
// once for every handler it passes through (encode, then reverse_proxy), so
// only the last one is counted.
var countedHandlers = map[string]bool{"reverse_proxy": true, "static_response": true}

// SiteReader reads Caddy's metrics and turns them into per-site samples.
type SiteReader struct {
	// Fetch returns Caddy's metrics in the Prometheus text format.
	Fetch func(ctx context.Context) (io.ReadCloser, error)

	mu     sync.Mutex
	primed bool
	last   map[string]siteTotals
}

// NewSiteReader reads the metrics from Caddy's admin address (host:port).
func NewSiteReader(admin string) *SiteReader {
	client := &http.Client{Timeout: 5 * time.Second}
	return &SiteReader{Fetch: func(ctx context.Context) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+admin+"/metrics", nil)
		if err != nil {
			return nil, err
		}
		res, err := client.Do(req)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != http.StatusOK {
			_ = res.Body.Close()
			return nil, fmt.Errorf("the proxy answered %s", res.Status)
		}
		return res.Body, nil
	}}
}

// siteTotals are one host's counters since Caddy started.
type siteTotals struct {
	total   float64
	classes [6]float64          // by the status code's first digit
	buckets map[float64]float64 // cumulative count at or under each bound (seconds)
}

// Read returns each known host's requests since the previous read. The first
// read only records the starting counts. A host whose counters fell (Caddy
// restarted) is skipped for that interval. A host nobody asked for is reported
// with 0 requests, so a quiet address is told apart from a proxy that could not
// be read (#2157). Hosts not in hostToService are dropped.
func (s *SiteReader) Read(ctx context.Context, hostToService map[string]string) ([]proto.SiteSample, error) {
	body, err := s.Fetch(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = body.Close() }()
	now, err := parseCaddy(body)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	prev, primed := s.last, s.primed
	s.last, s.primed = now, true
	if !primed {
		return nil, nil
	}
	hosts := make([]string, 0, len(hostToService))
	for h := range hostToService {
		hosts = append(hosts, h)
	}
	slices.Sort(hosts)
	var out []proto.SiteSample
	for _, h := range hosts {
		svc := hostToService[h]
		cur, old := now[h], prev[h]
		if cur.total < old.total {
			continue // Caddy restarted: its counters started again
		}
		d := cur.total - old.total
		if d == 0 {
			out = append(out, proto.SiteSample{Host: h, ServiceID: svc})
			continue
		}
		smp := proto.SiteSample{Host: h, ServiceID: svc, Requests: int64(d),
			R2xx: int64(cur.classes[2] - old.classes[2]), R3xx: int64(cur.classes[3] - old.classes[3]),
			R4xx: int64(cur.classes[4] - old.classes[4]), R5xx: int64(cur.classes[5] - old.classes[5])}
		delta := map[float64]float64{}
		for le, n := range cur.buckets {
			delta[le] = n - old.buckets[le]
		}
		smp.P50Ms = quantile(delta, d, 0.5) * 1000
		smp.P95Ms = quantile(delta, d, 0.95) * 1000
		out = append(out, smp)
	}
	return out, nil
}

// quantile estimates the q-th quantile from cumulative histogram buckets,
// interpolating inside the bucket that holds it. Requests above the highest
// bound count as the highest bound.
func quantile(buckets map[float64]float64, total, q float64) float64 {
	bounds := make([]float64, 0, len(buckets))
	for le := range buckets {
		bounds = append(bounds, le)
	}
	slices.Sort(bounds)
	rank := q * total
	lower, below := 0.0, 0.0
	for _, le := range bounds {
		n := buckets[le]
		if n >= rank {
			if math.IsInf(le, 1) {
				return lower
			}
			if n == below {
				return le
			}
			return lower + (le-lower)*(rank-below)/(n-below)
		}
		if !math.IsInf(le, 1) {
			lower = le
		}
		below = n
	}
	return lower
}

// parseCaddy reads the request time histogram per host from Prometheus text.
func parseCaddy(r io.Reader) (map[string]siteTotals, error) {
	out := map[string]siteTotals{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, durationMetric+"_") {
			continue
		}
		name, labels, value, ok := splitSample(line)
		if !ok || !countedHandlers[labels["handler"]] || labels["host"] == "" {
			continue
		}
		t := out[labels["host"]]
		if t.buckets == nil {
			t.buckets = map[float64]float64{}
		}
		switch name {
		case durationMetric + "_count":
			t.total += value
			if c := labels["code"]; len(c) == 3 && c[0] >= '1' && c[0] <= '5' {
				t.classes[c[0]-'0'] += value
			}
		case durationMetric + "_bucket":
			le, err := strconv.ParseFloat(labels["le"], 64)
			if err != nil {
				continue
			}
			t.buckets[le] += value
		}
		out[labels["host"]] = t
	}
	return out, sc.Err()
}

// splitSample parses `name{a="b",c="d"} value`.
func splitSample(line string) (string, map[string]string, float64, bool) {
	open := strings.IndexByte(line, '{')
	end := strings.LastIndexByte(line, '}')
	if open < 0 || end < open {
		return "", nil, 0, false
	}
	value, err := strconv.ParseFloat(strings.TrimSpace(line[end+1:]), 64)
	if err != nil {
		return "", nil, 0, false
	}
	labels := map[string]string{}
	rest := line[open+1 : end]
	for rest != "" {
		eq := strings.IndexByte(rest, '=')
		if eq < 0 || eq+1 >= len(rest) || rest[eq+1] != '"' {
			return "", nil, 0, false
		}
		key := strings.TrimSpace(rest[:eq])
		var b strings.Builder
		i := eq + 2
		for ; i < len(rest) && rest[i] != '"'; i++ {
			if rest[i] == '\\' && i+1 < len(rest) {
				i++
			}
			b.WriteByte(rest[i])
		}
		labels[key] = b.String()
		rest = strings.TrimPrefix(rest[min(i+1, len(rest)):], ",")
	}
	return line[:open], labels, value, true
}

// SiteHosts maps each address the proxy serves, and its www. twin when it
// redirects, to the service it belongs to.
func (r *Reconciler) SiteHosts() map[string]string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]string{}
	for _, rt := range r.desired.Proxy.Routes {
		if rt.ServiceID == "" {
			continue
		}
		for _, h := range rt.Hosts {
			out[h] = rt.ServiceID
			if rt.WWWRedirect && !strings.HasPrefix(h, "www.") {
				out["www."+h] = rt.ServiceID
			}
		}
	}
	return out
}

// SiteReader returns a reader for this server's proxy, or nil without one.
func (r *Reconciler) SiteReader() *SiteReader {
	p, ok := r.Proxy.(*Proxy)
	if !ok || p == nil {
		return nil
	}
	return &SiteReader{Fetch: func(ctx context.Context) (io.ReadCloser, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.adminURL("/metrics"), nil)
		if err != nil {
			return nil, err
		}
		res, err := p.adminClient(ctx, 5*time.Second).Do(req)
		if err != nil {
			return nil, err
		}
		if res.StatusCode != http.StatusOK {
			_ = res.Body.Close()
			return nil, fmt.Errorf("the proxy answered %s", res.Status)
		}
		return res.Body, nil
	}}
}
