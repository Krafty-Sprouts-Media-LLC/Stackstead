package agent_test

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1748: a request the proxy cut off, or could not hand to the app, left
// no line an owner could open. The proxy's errors now go to the helper's
// own log, which the server's Logs tab shows, naming the address.
func TestProxyErrorLine(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{`{"level":"error","ts":1796928816.1,"logger":"http.log.error","msg":"read tcp 127.0.0.1:52018->127.0.0.1:18090: read: connection reset by peer","request":{"remote_ip":"::1","method":"POST","host":"web.15-204-225-37.sslip.io","uri":"/wp-admin/admin-ajax.php"},"duration":0.4,"status":502}`,
			"Proxy: POST web.15-204-225-37.sslip.io/wp-admin/admin-ajax.php answered 502: read tcp 127.0.0.1:52018->127.0.0.1:18090: read: connection reset by peer"},
		{`{"level":"error","ts":1,"logger":"http.handlers.reverse_proxy","msg":"aborting with incomplete response","upstream":"10.0.0.5:8080","duration":7.3,"request":{"method":"POST","host":"ssp.example.test","uri":"/wp-admin/admin.php?import=wordpress&step=2"},"error":"writing: http2: stream closed"}`,
			"Proxy: POST ssp.example.test/wp-admin/admin.php?import=wordpress&step=2: aborting with incomplete response: writing: http2: stream closed"},
	} {
		got, ok := agent.ProxyErrorLine(c.in)
		if !ok || got != c.want {
			t.Errorf("ProxyErrorLine(%s)\n = %q, %v\nwant %q", c.in, got, ok, c.want)
		}
	}
	for _, quiet := range []string{
		`{"level":"info","ts":1,"logger":"http.log.access","msg":"handled request"}`,
		`{"level":"info","ts":1,"msg":"serving initial configuration"}`,
		`{"level":"warn","ts":1,"logger":"tls","msg":"stapling OCSP"}`,
		`not json`,
	} {
		if got, ok := agent.ProxyErrorLine(quiet); ok {
			t.Errorf("ProxyErrorLine(%s) = %q; want nothing", quiet, got)
		}
	}
}

func TestFollowProxyErrorsWritesThemToTheOwnLog(t *testing.T) {
	f := newFakeDocker()
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var lines []string
	r.Logf = func(format string, a ...any) {
		mu.Lock()
		defer mu.Unlock()
		lines = append(lines, fmt.Sprintf(format, a...))
	}
	name := "stackstead-proxy"
	_, _ = f.Start(context.Background(), proto.DesiredService{ID: agent.ProxyServiceID, Image: "caddy"}, name)
	f.said = map[string][]string{name: {
		`{"level":"info","ts":1,"msg":"serving initial configuration"}`,
		`{"level":"error","ts":1,"logger":"http.log.error","msg":"context canceled","request":{"method":"POST","host":"ssp.example.test","uri":"/up"},"status":502}`,
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.FollowProxyErrors(ctx, 20*time.Millisecond)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		got := strings.Join(lines, "\n")
		mu.Unlock()
		if strings.Contains(got, "Proxy: POST ssp.example.test/up answered 502: context canceled") {
			if strings.Contains(got, "serving initial configuration") {
				t.Fatalf("an info line was written: %s", got)
			}
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	t.Fatalf("the proxy's error did not reach the own log: %q", lines)
}

// #2224: a certificate refused before the helper started is known, and one
// refused now is in the own log.
func TestFollowProxyErrorsHearsCertificates(t *testing.T) {
	f := newFakeDocker()
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	heard := make(chan string, 8)
	r.Proxy = &certEar{heard: heard}
	logged := make(chan string, 8)
	r.Logf = func(format string, a ...any) { logged <- fmt.Sprintf(format, a...) }
	name := "stackstead-proxy"
	_, _ = f.Start(context.Background(), proto.DesiredService{ID: agent.ProxyServiceID, Image: "caddy"}, name)
	f.said = map[string][]string{name: {
		`{"level":"error","ts":1,"logger":"tls.obtain","msg":"could not get certificate from issuer","identifier":"shop.example.com","issuer":"acme-v02.api.letsencrypt.org-directory","error":"HTTP 403 urn:ietf:params:acme:error:caa - CAA record prevents issuance"}`,
	}}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go r.FollowProxyErrors(ctx, 20*time.Millisecond)
	const why = "Let's Encrypt refused it: CAA record prevents issuance"
	for i, c := range []chan string{heard, logged} {
		select {
		case got := <-c:
			if !strings.Contains(got, "shop.example.com") || !strings.Contains(got, why) {
				t.Errorf("%d: %q", i, got)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("%d: nothing heard", i)
		}
	}
}

type certEar struct {
	agent.ProxyApplier
	heard chan string
}

func (c *certEar) CertGaveUp(string) {}

func (c *certEar) CertSaid(host, _, why string) {
	select {
	case c.heard <- host + " " + why:
	default:
	}
}
