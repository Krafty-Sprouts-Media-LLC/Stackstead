package api

import "testing"

// #1249 review of #1264: before a place is held, the first buffer is at most
// 64 KB whatever Content-Length says, so stalled senders with a forged
// signature pin little memory each.
func TestHookFirstRead(t *testing.T) {
	for _, c := range []struct {
		length int64
		held   bool
		want   int64
	}{
		{-1, false, 512},
		{0, false, 512},
		{2000, false, 2000},
		{maxHookBody, false, 64 << 10},
		{5 << 20, true, 5 << 20},
	} {
		if got := hookFirstRead(c.length, c.held); got != c.want {
			t.Fatalf("hookFirstRead(%d, %v) = %d, want %d", c.length, c.held, got, c.want)
		}
	}
}
