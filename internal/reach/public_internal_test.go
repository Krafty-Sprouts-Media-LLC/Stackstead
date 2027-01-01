package reach

import (
	"net/netip"
	"testing"
)

// A tailnet or carrier address is not one visitors use.
func TestPublic(t *testing.T) {
	for addr, want := range map[string]bool{"203.0.114.9": true, "100.101.102.103": false, "10.0.0.1": false, "::ffff:100.64.0.1": false, "2606:4700::1111": true, "127.0.0.1": false} {
		if got := public(netip.MustParseAddr(addr)); got != want {
			t.Errorf("%s = %v", addr, got)
		}
	}
}
