package api

import "testing"

// #1249 review of #1264, #1301: the first buffer is at most 64 KB whatever
// Content-Length says, before a place is held and after: it grows as bytes
// arrive, so senders that announce more than they send (up to four held
// places of 25 MB) pin little memory each.
func TestHookFirstRead(t *testing.T) {
	for _, c := range []struct {
		length int64
		want   int64
	}{
		{-1, 512},
		{0, 512},
		{2000, 2000},
		{maxHookBody, 64 << 10},
		{5 << 20, 64 << 10},
		{25 << 20, 64 << 10},
	} {
		if got := hookFirstRead(c.length); got != c.want {
			t.Fatalf("hookFirstRead(%d) = %d, want %d", c.length, got, c.want)
		}
	}
}
