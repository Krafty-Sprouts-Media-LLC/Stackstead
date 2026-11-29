package main

import "testing"

// #782: which lost addresses point nowhere once the IP is gone (servers
// must join again) and which are a domain the owner can point here.
func TestIPBasedHost(t *testing.T) {
	for host, want := range map[string]bool{
		"49-12-188-31.sslip.io": true, "10.0.0.5.nip.io": true, "203.0.113.7": true, "[2001:db8::1]": true,
		"panel.kraftysprouts.app": false, "stackstead.example.com": false,
	} {
		if got := ipBasedHost(host); got != want {
			t.Errorf("ipBasedHost(%q) = %v, want %v", host, got, want)
		}
	}
}
