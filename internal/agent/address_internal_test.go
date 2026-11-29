// Tests for which control addresses a helper accepts from the control server.
package agent

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestAdopt_RefusesAddressesThatDoNotLookRight(t *testing.T) {
	dir := t.TempDir()
	good := State{ControlURL: "https://a.example:7443", ConnectURL: "wss://a.example:7443/connect", ServerID: "x"}
	if err := saveState(dir, good); err != nil {
		t.Fatal(err)
	}
	l := newLinks(dir, good)
	for _, a := range []proto.Address{
		{ControlURL: "https://b.example:7443", ConnectURL: "ws://b.example:7443/connect"},           // not wss
		{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/other"},            // not /connect
		{ControlURL: "https://b.example:7443", ConnectURL: "wss://user:pw@b.example:7443/connect"},  // has a user
		{ControlURL: "http://b.example:7443", ConnectURL: "wss://b.example:7443/connect"},           // not https
		{ControlURL: "https://b.example:7443", ConnectURL: "wss:///connect"},                        // no host
		{ControlURL: "https://b.example:7443/x", ConnectURL: "wss://b.example:7443/connect"},        // a path
		{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/connect?x=1#frag"}, // query
		{},
	} {
		moved, err := l.adopt(&a, good.ConnectURL)
		if moved || err != nil {
			t.Errorf("adopt(%+v) = %v, %v; want it ignored", a, moved, err)
		}
	}
	if moved, _ := l.adopt(nil, good.ConnectURL); moved {
		t.Error("a missing address moved the helper")
	}
	if st, _ := LoadState(dir); st != good {
		t.Fatalf("state changed to %+v", st)
	}
}

func TestAdopt_KeepsTheOldAddressUntilTheNewOneWorks(t *testing.T) {
	dir := t.TempDir()
	start := State{ControlURL: "https://a.example:7443", ConnectURL: "wss://a.example:7443/connect", ServerID: "x"}
	l := newLinks(dir, start)
	next := proto.Address{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/connect"}
	if moved, err := l.adopt(&next, start.ConnectURL); !moved || err != nil {
		t.Fatalf("adopt = %v, %v", moved, err)
	}
	if got := l.candidates(); len(got) != 2 || got[0] != next.ConnectURL || got[1] != start.ConnectURL {
		t.Fatalf("candidates = %v; want the new address, then the old as fallback", got)
	}
	// A connection through the old address does not forget it.
	if err := l.confirm(start.ConnectURL); err != nil {
		t.Fatal(err)
	}
	if got := l.candidates(); len(got) != 2 {
		t.Fatalf("candidates after a connection on the old address = %v", got)
	}
	if err := l.confirm(next.ConnectURL); err != nil {
		t.Fatal(err)
	}
	if got := l.candidates(); len(got) != 1 || got[0] != next.ConnectURL {
		t.Fatalf("candidates after the new address worked = %v", got)
	}
	// What is on disk is what a restart would read.
	if st, _ := LoadState(dir); st.ConnectURL != next.ConnectURL || st.ControlURL != next.ControlURL || st.FallbackConnectURL != "" || st.ServerID != "x" {
		t.Fatalf("saved state = %+v", st)
	}
}

func TestAdopt_ConnectedThroughTheNewAddressAlreadyNeedsNoFallback(t *testing.T) {
	dir := t.TempDir()
	start := State{ControlURL: "https://a.example:7443", ConnectURL: "wss://a.example:7443/connect"}
	l := newLinks(dir, start)
	a := proto.Address{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/connect"}
	if moved, _ := l.adopt(&a, a.ConnectURL); !moved {
		t.Fatal("not moved")
	}
	if got := l.candidates(); len(got) != 1 {
		t.Fatalf("candidates = %v", got)
	}
}
