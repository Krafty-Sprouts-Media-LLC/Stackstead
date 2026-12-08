package control

import (
	"slices"
	"testing"
)

// #47: two address changes committed at almost the same moment can run
// their after-commit steps out of order; the older never replaces the
// newer in memory.
func TestAddressChangesApplyInCommitOrder(t *testing.T) {
	var a Address
	first, second := a.next.Add(1), a.next.Add(1)
	if !a.setAt(second, []string{"new.example.com", "old.example.com"}) {
		t.Fatal("the newer change was not set")
	}
	if a.setAt(first, []string{"old.example.com"}) {
		t.Fatal("the older change, arriving late, was set over the newer")
	}
	if got := a.Hosts(); !slices.Equal(got, []string{"new.example.com", "old.example.com"}) {
		t.Fatalf("hosts = %v", got)
	}
}
