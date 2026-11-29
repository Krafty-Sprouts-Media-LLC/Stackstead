// Tests for which control addresses a helper accepts from the control server.
package agent

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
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
	if st, _ := LoadState(dir); !reflect.DeepEqual(st, good) {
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
	if got := l.candidates(); len(got) != 2 || got[0] != next.ConnectURL || got[1] != start.ConnectURL || !l.lastResort(start.ConnectURL) {
		t.Fatalf("candidates after the new address worked = %v; want the old one kept as a last resort", got)
	}
	// What is on disk is what a restart would read.
	if st, _ := LoadState(dir); st.ConnectURL != next.ConnectURL || st.ControlURL != next.ControlURL || st.FallbackConnectURL != "" || st.ServerID != "x" {
		t.Fatalf("saved state = %+v", st)
	}
}

// Issue 955: once the new address has worked, the old one is still kept as
// a last resort, tried after the current address, and it survives a restart.
func TestConfirm_KeepsTheOldAddressAsALastResort(t *testing.T) {
	dir := t.TempDir()
	start := State{ControlURL: "https://a.example:7443", ConnectURL: "wss://a.example:7443/connect", ServerID: "x", LastResortConnectURLs: []string{"wss://a.example:7443/connect"}}
	l := newLinks(dir, start)
	next := proto.Address{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/connect"}
	if moved, err := l.adopt(&next, start.ConnectURL); !moved || err != nil {
		t.Fatalf("adopt = %v, %v", moved, err)
	}
	if err := l.confirm(next.ConnectURL); err != nil {
		t.Fatal(err)
	}
	want := []string{next.ConnectURL, start.ConnectURL}
	if got := l.candidates(); !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v; want %v", got, want)
	}
	if !l.lastResort(start.ConnectURL) || l.lastResort(next.ConnectURL) {
		t.Fatal("the old address is not marked as a last resort")
	}
	st, err := LoadState(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := newLinks(dir, st).candidates(); !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates after a restart = %v; want %v", got, want)
	}
}

// The control server's older addresses join the last resorts, even when the
// current address does not change, so a helper that already forgot its way
// back (before issue 955) learns it again. Bad ones are ignored.
func TestAdopt_LearnsTheControlServersOlderAddresses(t *testing.T) {
	dir := t.TempDir()
	start := State{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/connect"}
	if err := saveState(dir, start); err != nil {
		t.Fatal(err)
	}
	l := newLinks(dir, start)
	a := proto.Address{ControlURL: start.ControlURL, ConnectURL: start.ConnectURL,
		Older: []string{"wss://203.0.113.5:7443/connect", "ws://bad.example:7443/connect", "wss://bad.example:7443/x"}}
	if moved, err := l.adopt(&a, start.ConnectURL); moved || err != nil {
		t.Fatalf("adopt = %v, %v; want no move", moved, err)
	}
	want := []string{start.ConnectURL, "wss://203.0.113.5:7443/connect"}
	if got := l.candidates(); !reflect.DeepEqual(got, want) {
		t.Fatalf("candidates = %v; want %v", got, want)
	}
	if st, _ := LoadState(dir); !reflect.DeepEqual(st.LastResortConnectURLs, want[1:]) {
		t.Fatalf("saved last resorts = %v", st.LastResortConnectURLs)
	}
	// The same list again writes nothing.
	before, _ := os.ReadFile(filepath.Join(dir, stateFile))
	_ = os.Remove(filepath.Join(dir, stateFile))
	if moved, err := l.adopt(&a, start.ConnectURL); moved || err != nil {
		t.Fatalf("adopt again = %v, %v", moved, err)
	}
	if _, err := os.Stat(filepath.Join(dir, stateFile)); err == nil {
		t.Fatalf("state was written again for an unchanged list (was %s)", before)
	}
}

// The list stays bounded and keeps its first entries, such as the address
// the helper joined through.
func TestAdopt_LastResortsStayBounded(t *testing.T) {
	dir := t.TempDir()
	first := "wss://203.0.113.5:7443/connect"
	start := State{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/connect", LastResortConnectURLs: []string{first}}
	l := newLinks(dir, start)
	a := proto.Address{ControlURL: start.ControlURL, ConnectURL: start.ConnectURL}
	for i := range 20 {
		a.Older = append(a.Older, "wss://h"+string(rune('a'+i))+".example:7443/connect")
	}
	if _, err := l.adopt(&a, start.ConnectURL); err != nil {
		t.Fatal(err)
	}
	if n := len(l.st.LastResortConnectURLs); n != maxLastResorts || l.st.LastResortConnectURLs[0] != first {
		t.Fatalf("last resorts = %v", l.st.LastResortConnectURLs)
	}
}

// A state file from before issue 955 still loads: one mid-move keeps its
// fallback as the first last resort, one that never moved has none.
func TestLoadState_OldFileWithoutLastResorts(t *testing.T) {
	dir := t.TempDir()
	old := map[string]string{"controlUrl": "https://b.example:7443", "connectUrl": "wss://b.example:7443/connect", "serverId": "x", "fallbackConnectUrl": "wss://a.example:7443/connect"}
	b, _ := json.Marshal(old)
	if err := os.WriteFile(filepath.Join(dir, stateFile), b, 0o600); err != nil {
		t.Fatal(err)
	}
	st, err := LoadState(dir)
	if err != nil || st.ConnectURL != old["connectUrl"] || st.ServerID != "x" {
		t.Fatalf("LoadState = %+v, %v", st, err)
	}
	l := newLinks(dir, st)
	if err := l.confirm(st.ConnectURL); err != nil {
		t.Fatal(err)
	}
	if got := l.candidates(); !reflect.DeepEqual(got, []string{old["connectUrl"], old["fallbackConnectUrl"]}) {
		t.Fatalf("candidates after confirming = %v; want the old fallback kept as a last resort", got)
	}
	never := State{ControlURL: "https://a.example:7443", ConnectURL: "wss://a.example:7443/connect"}
	if got := newLinks(dir, never).candidates(); len(got) != 1 {
		t.Fatalf("candidates for a helper that never moved = %v", got)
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

// A full list still keeps the address the helper just moved away from: the
// oldest entry after the join address makes room (#964).
func TestAdopt_AFullListKeepsTheAddressJustLeft(t *testing.T) {
	dir := t.TempDir()
	first := "wss://203.0.113.5:7443/connect"
	list := []string{first}
	for i := range maxLastResorts - 1 {
		list = append(list, "wss://h"+string(rune('a'+i))+".example:7443/connect")
	}
	start := State{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/connect", LastResortConnectURLs: list}
	l := newLinks(dir, start)
	moved, err := l.adopt(&proto.Address{ControlURL: "https://c.example:7443", ConnectURL: "wss://c.example:7443/connect"}, start.ConnectURL)
	if err != nil || !moved {
		t.Fatalf("adopt = %v, %v", moved, err)
	}
	got := l.st.LastResortConnectURLs
	if len(got) != maxLastResorts || got[0] != first || !slices.Contains(got, start.ConnectURL) || slices.Contains(got, list[1]) {
		t.Fatalf("last resorts = %v; want the join address and the one just left kept, the oldest other dropped", got)
	}
}

// An older address the control server no longer lists (its certificate no
// longer covers it) is dropped; the join address and the current one stay
// (#964). An empty list from the control server drops nothing.
func TestAdopt_DropsAddressesTheControlServerNoLongerServes(t *testing.T) {
	dir := t.TempDir()
	first := "wss://join.example:7443/connect"
	gone := "wss://gone.example:7443/connect"
	kept := "wss://kept.example:7443/connect"
	start := State{ControlURL: "https://b.example:7443", ConnectURL: "wss://b.example:7443/connect", LastResortConnectURLs: []string{first, gone, kept}}
	l := newLinks(dir, start)
	a := proto.Address{ControlURL: start.ControlURL, ConnectURL: start.ConnectURL}
	if _, err := l.adopt(&a, start.ConnectURL); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(l.st.LastResortConnectURLs, []string{first, gone, kept}) {
		t.Fatalf("with no older list = %v; want nothing dropped", l.st.LastResortConnectURLs)
	}
	a.Older = []string{kept}
	if _, err := l.adopt(&a, start.ConnectURL); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(l.st.LastResortConnectURLs, []string{first, kept}) {
		t.Fatalf("last resorts = %v; want %s dropped", l.st.LastResortConnectURLs, gone)
	}
	saved, err := LoadState(dir)
	if err != nil || !reflect.DeepEqual(saved.LastResortConnectURLs, []string{first, kept}) {
		t.Fatalf("saved = %v, %v", saved.LastResortConnectURLs, err)
	}
}
