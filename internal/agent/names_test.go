// Tests for the helper's name answerer: the web proxy looks up each app's
// stable name here, so switching versions changes an answer, never the
// proxy's configuration (#125).
package agent

import (
	"context"
	"net"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func lookup(t *testing.T, addr, name string) []string {
	t.Helper()
	r := &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		return (&net.Dialer{}).DialContext(ctx, network, addr)
	}}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	ips, err := r.LookupHost(ctx, name)
	if err != nil {
		return nil
	}
	slices.Sort(ips)
	return ips
}

func TestNames_AnswersWhatItWasGiven(t *testing.T) {
	n := &Names{Addr: "127.0.0.1:0"}
	if err := n.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(n.Stop)
	_, _ = n.Set(map[string][]string{"ss-aaaaaaaa.stackstead.internal": {"172.18.0.5", "172.18.0.4"}})
	if got := lookup(t, n.Address(), "ss-aaaaaaaa.stackstead.internal"); !slices.Equal(got, []string{"172.18.0.4", "172.18.0.5"}) {
		t.Fatalf("answer = %v", got)
	}
	if got := lookup(t, n.Address(), "ss-bbbbbbbb.stackstead.internal"); len(got) != 0 {
		t.Fatalf("unknown name answered %v", got)
	}
	_, _ = n.Set(map[string][]string{"ss-aaaaaaaa.stackstead.internal": {"172.18.0.9"}})
	if got := lookup(t, n.Address(), "ss-aaaaaaaa.stackstead.internal"); !slices.Equal(got, []string{"172.18.0.9"}) {
		t.Fatalf("after a switch, answer = %v", got)
	}
}

// With names, a new version of an app keeps the proxy configuration byte for
// byte (so Caddy is not reloaded, which drops connections from distant
// visitors), and the app's stable name answers the new copies instead.
func TestProxy_VersionSwitchKeepsTheConfiguration(t *testing.T) {
	ips := map[string][]string{"ss-aaaaaaaa-11111111": {"172.18.0.4"}, "ss-aaaaaaaa-22222222": {"172.18.0.7"}}
	names := &Names{}
	p := &Proxy{Names: names, Resolve: func(_ context.Context, alias string) ([]string, error) { return ips[alias], nil }}
	route := func(alias string) proto.ProxyConfig {
		return proto.ProxyConfig{Routes: []proto.Route{{Hosts: []string{"a.example.com"}, Upstreams: []string{alias + ":3000"}}}}
	}
	ctx := context.Background()
	c1, m1 := p.resolve(ctx, route("ss-aaaaaaaa-11111111"))
	_, _ = names.Set(m1)
	b1, err := buildCaddyConfig(c1, DefaultPorts)
	if err != nil {
		t.Fatal(err)
	}
	if got := names.answer("ss-aaaaaaaa.stackstead.internal"); !slices.Equal(got, []string{"172.18.0.4"}) {
		t.Fatalf("v1 answer = %v", got)
	}
	c2, m2 := p.resolve(ctx, route("ss-aaaaaaaa-22222222"))
	_, _ = names.Set(m2)
	b2, _ := buildCaddyConfig(c2, DefaultPorts)
	if string(b1) != string(b2) {
		t.Fatalf("the configuration changed with the version:\n%s\n%s", b1, b2)
	}
	if got := names.answer("ss-aaaaaaaa.stackstead.internal"); !slices.Equal(got, []string{"172.18.0.7"}) {
		t.Fatalf("v2 answer = %v", got)
	}
}

// The name answerer listens on a privileged port, so only root (the helper)
// can take it: a local user who grabbed it could send app traffic anywhere.
func TestNames_DefaultAddressIsPrivileged(t *testing.T) {
	_, port, err := net.SplitHostPort(NamesAddr)
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := strconv.Atoi(port); p == 0 || p >= 1024 {
		t.Fatalf("NamesAddr %s is not on a privileged port", NamesAddr)
	}
	if host, _, _ := net.SplitHostPort(NamesAddr); host != "127.0.0.1" {
		t.Fatalf("NamesAddr %s is not on loopback", NamesAddr)
	}
}
