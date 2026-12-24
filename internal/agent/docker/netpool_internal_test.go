package docker

import (
	"context"
	"net/netip"
	"slices"
	"testing"

	"github.com/moby/moby/client"
)

// #2026: a range is never one the server already reaches or a network has.
func TestFreeSubnet(t *testing.T) {
	p := netip.MustParsePrefix
	for _, c := range []struct {
		used []netip.Prefix
		want string
	}{
		{nil, "10.213.0.0/24"},
		{[]netip.Prefix{p("172.17.0.0/16"), p("10.213.0.0/24"), p("10.213.1.128/25")}, "10.213.2.0/24"},
		{[]netip.Prefix{p("10.213.0.0/16")}, "10.214.0.0/24"}, // a private network of the provider's
	} {
		if got, ok := freeSubnet(c.used); !ok || got.String() != c.want {
			t.Errorf("with %v used = %v %v, want %s", c.used, got, ok, c.want)
		}
	}
	if got, ok := freeSubnet([]netip.Prefix{p("10.0.0.0/8")}); ok {
		t.Errorf("a server on 10.0.0.0/8 was given %v", got)
	}
}

func TestParseRoutes(t *testing.T) {
	got := parseRoutes("Iface\tDestination\tGateway \tFlags\tRefCnt\tUse\tMetric\tMask\t\tMTU\tWindow\tIRTT\n" +
		"ens3\t00000000\t0113E50A\t0003\t0\t0\t100\t00000000\t0\t0\t0\n" +
		"docker0\t000011AC\t00000000\t0001\t0\t0\t0\t0000FFFF\t0\t0\t0\n" +
		"ens4\t0000D50A\t00000000\t0001\t0\t0\t0\t00FFFFFF\t0\t0\t0\n")
	want := []netip.Prefix{netip.MustParsePrefix("172.17.0.0/16"), netip.MustParsePrefix("10.213.0.0/24")}
	if !slices.Equal(got, want) {
		t.Fatalf("routes = %v, want %v", got, want)
	}
}

// Two networks made with Stackstead's own ranges on a real Docker.
func TestCreateSmallNetworks(t *testing.T) {
	d, err := New()
	if err != nil {
		t.Skip(err)
	}
	ctx := context.Background()
	if _, err := d.c.Ping(ctx, client.PingOptions{}); err != nil {
		t.Skip("no Docker here")
	}
	var subnets []netip.Prefix
	for _, name := range []string{"ss-test-small-1", "ss-test-small-2"} {
		_, _ = d.c.NetworkRemove(ctx, name, client.NetworkRemoveOptions{})
		t.Cleanup(func() { _, _ = d.c.NetworkRemove(ctx, name, client.NetworkRemoveOptions{}) })
		if err := d.createSmall(ctx, name, client.NetworkCreateOptions{Driver: "bridge", Labels: managedLabels(nil)}); err != nil {
			t.Fatal(err)
		}
		in, err := d.c.NetworkInspect(ctx, name, client.NetworkInspectOptions{})
		if err != nil || len(in.Network.IPAM.Config) != 1 {
			t.Fatalf("%s = %+v, %v", name, in.Network.IPAM, err)
		}
		subnets = append(subnets, in.Network.IPAM.Config[0].Subnet)
	}
	if subnets[0].Bits() != 24 || subnets[1].Bits() != 24 || subnets[0].Overlaps(subnets[1]) {
		t.Fatalf("ranges = %v", subnets)
	}
}
