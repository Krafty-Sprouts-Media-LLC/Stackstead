// Small address ranges for networks once Docker's own have run out (#2026).
//
// Docker gives each network a whole range of its defaults, about 31 on a
// server in all; then nothing new starts. When it says so, Stackstead picks a
// /24 of its own from 10.213.0.0/16 to 10.216.0.0/16, a thousand of them,
// that no network has and the server has no route to.
package docker

import (
	"bufio"
	"context"
	"encoding/hex"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"

	"github.com/moby/moby/api/types/network"
	"github.com/moby/moby/client"
)

// ownPools are where small ranges come from.
var ownPools = []netip.Prefix{
	netip.MustParsePrefix("10.213.0.0/16"), netip.MustParsePrefix("10.214.0.0/16"),
	netip.MustParsePrefix("10.215.0.0/16"), netip.MustParsePrefix("10.216.0.0/16"),
}

// poolsFull says whether err is Docker having no range left to give.
func poolsFull(err error) bool {
	return err != nil && strings.Contains(err.Error(), "fully subnetted")
}

// freeSubnet is the first /24 of ownPools that overlaps none of used.
func freeSubnet(used []netip.Prefix) (netip.Prefix, bool) {
	for _, pool := range ownPools {
		b := pool.Addr().As4()
		for n := range 256 {
			p := netip.PrefixFrom(netip.AddrFrom4([4]byte{b[0], b[1], byte(n), 0}), 24)
			free := true
			for _, u := range used {
				if u.Overlaps(p) {
					free = false
					break
				}
			}
			if free {
				return p, true
			}
		}
	}
	return netip.Prefix{}, false
}

// parseRoutes reads the ranges of /proc/net/route, but for the default route,
// which is every address.
func parseRoutes(s string) []netip.Prefix {
	var out []netip.Prefix
	sc := bufio.NewScanner(strings.NewReader(s))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 8 {
			continue
		}
		dst, err1 := hex.DecodeString(f[1])
		mask, err2 := hex.DecodeString(f[7])
		if err1 != nil || err2 != nil || len(dst) != 4 || len(mask) != 4 {
			continue // the heading
		}
		// Both are little-endian.
		bits, _ := net.IPv4Mask(mask[3], mask[2], mask[1], mask[0]).Size()
		if bits == 0 {
			continue
		}
		out = append(out, netip.PrefixFrom(netip.AddrFrom4([4]byte{dst[3], dst[2], dst[1], dst[0]}), bits).Masked())
	}
	return out
}

// usedRanges are the ranges the server's routes, addresses and networks have.
func (d *Driver) usedRanges(ctx context.Context) ([]netip.Prefix, error) {
	var used []netip.Prefix
	if b, err := os.ReadFile("/proc/net/route"); err == nil {
		used = parseRoutes(string(b))
	}
	if addrs, err := net.InterfaceAddrs(); err == nil {
		for _, a := range addrs {
			if p, err := netip.ParsePrefix(a.String()); err == nil && p.Addr().Is4() {
				used = append(used, p.Masked())
			}
		}
	}
	nets, err := d.c.NetworkList(ctx, client.NetworkListOptions{})
	if err != nil {
		return nil, err
	}
	for _, n := range nets.Items {
		for _, c := range n.IPAM.Config {
			if c.Subnet.IsValid() && c.Subnet.Addr().Is4() {
				used = append(used, c.Subnet.Masked())
			}
		}
	}
	return used, nil
}

// createSmall makes a network with a /24 of Stackstead's own.
func (d *Driver) createSmall(ctx context.Context, name string, opts client.NetworkCreateOptions) error {
	used, err := d.usedRanges(ctx)
	if err != nil {
		return err
	}
	// Another network can take a range between the look and the creation.
	for range 5 {
		p, ok := freeSubnet(used)
		if !ok {
			return fmt.Errorf("could not start network %s: all predefined address pools have been fully subnetted, and Stackstead's own ranges are used too", name)
		}
		opts.IPAM = &network.IPAM{Config: []network.IPAMConfig{{Subnet: p}}}
		if _, err = d.c.NetworkCreate(ctx, name, opts); err == nil || !strings.Contains(err.Error(), "overlaps") {
			return err
		}
		used = append(used, p)
	}
	return err
}
