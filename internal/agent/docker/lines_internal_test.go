// Tests for reading a copy's output line by line (#113): a line of any
// length is cut and marked, and the lines after it still arrive.
package docker

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestReadLines_CutsAHugeLineAndCarriesOn(t *testing.T) {
	ts := "2026-11-30T10:00:00.000000000Z "
	in := ts + "first\n" + ts + strings.Repeat("x", 3<<20) + "\n" + ts + "after\n" + ts + "no newline"
	var got []proto.LogLine
	readLines(strings.NewReader(in), "stdout", "c1", func(l proto.LogLine) bool {
		got = append(got, l)
		return true
	})
	if len(got) != 4 {
		t.Fatalf("read %d lines, want 4", len(got))
	}
	if got[0].Text != "first" || got[2].Text != "after" || got[3].Text != "no newline" {
		t.Fatalf("lines = %q, %q, %q", got[0].Text, got[2].Text, got[3].Text)
	}
	if got[0].At.IsZero() || got[1].At.IsZero() {
		t.Fatal("the time was not read")
	}
	long := got[1].Text
	if len(long) > proto.LogLineMax+len(proto.LineCutMark) || !strings.HasSuffix(long, strings.TrimSpace(proto.LineCutMark)) {
		t.Fatalf("the long line arrived as %d bytes", len(long))
	}
}

func TestReadLines_MarksALineCutJustOverTheLimit(t *testing.T) {
	// No time to strip: the kept part is the limit plus room for a time.
	in := strings.Repeat("y", proto.LogLineMax+40) + "\n"
	var got []proto.LogLine
	readLines(strings.NewReader(in), "stderr", "c1", func(l proto.LogLine) bool {
		got = append(got, l)
		return true
	})
	if len(got) != 1 || !strings.HasSuffix(got[0].Text, strings.TrimSpace(proto.LineCutMark)) {
		t.Fatalf("got %d lines", len(got))
	}
}

// #1135: output that ends with a line of exactly the reader's size and no
// newline used to index an empty part and panic the whole helper.
func TestReadLines_LastLineFillsTheBufferExactly(t *testing.T) {
	for _, n := range []int{64 << 10, 128 << 10} {
		var got []proto.LogLine
		in := strings.Repeat("word ", n/5) + strings.Repeat("x", n%5)
		readLines(strings.NewReader(in), "stdout", "c1", func(l proto.LogLine) bool {
			got = append(got, l)
			return true
		})
		if len(got) != 1 || !strings.HasPrefix(got[0].Text, "word word") {
			t.Fatalf("%d bytes: lines = %d", n, len(got))
		}
	}
}
