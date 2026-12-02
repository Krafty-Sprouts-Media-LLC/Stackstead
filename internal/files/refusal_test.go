package files

import "testing"

// The margin reads "1 GB", not "1.1 GB" (review of #1228).
func TestNoRoomWords(t *testing.T) {
	got := NoRoomWords(3<<30, 3<<29)
	want := "This upload is 3 GB and the volume's disk has 1.5 GB free. Stackstead keeps 1 GB free for the app, so at most 0.5 GB can be uploaded now. Nothing was written."
	if got != want {
		t.Fatalf("NoRoomWords = %q\nwant %q", got, want)
	}
}
