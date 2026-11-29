// Tests for the limits on what is kept of a stopped copy (#960).
package proto_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestCutStoppedLinesKeepsTheNewest(t *testing.T) {
	var in []proto.LogLine
	for i := 0; i < 1000; i++ {
		in = append(in, proto.LogLine{Text: fmt.Sprintf("n%d", i)})
	}
	out := proto.CutStoppedLines(in)
	if len(out) != proto.StoppedCopyMaxLines || out[len(out)-1].Text != "n999" || out[0].Text != "n800" {
		t.Fatalf("kept %d lines from %q to %q, want the newest %d in order", len(out), out[0].Text, out[len(out)-1].Text, proto.StoppedCopyMaxLines)
	}
}

func TestCutStoppedLinesHoldsTheByteLimit(t *testing.T) {
	var in []proto.LogLine
	for i := 0; i < 100; i++ {
		in = append(in, proto.LogLine{Text: strings.Repeat("a", 3000) + fmt.Sprint(i)})
	}
	out := proto.CutStoppedLines(in)
	total := 0
	for _, l := range out {
		total += len(l.Text)
	}
	if total > proto.StoppedCopyMaxBytes || len(out) == 0 || !strings.HasSuffix(out[len(out)-1].Text, "99") {
		t.Fatalf("%d lines, %d bytes: want at most %d bytes and the newest line kept", len(out), total, proto.StoppedCopyMaxBytes)
	}
}

func TestCutStoppedLinesCutsOneLongLineWithoutSplittingACharacter(t *testing.T) {
	long := strings.Repeat("é", proto.StoppedCopyMaxLine) // two bytes each
	out := proto.CutStoppedLines([]proto.LogLine{{Text: long}})
	if len(out) != 1 || len(out[0].Text) > proto.StoppedCopyMaxLine || strings.ContainsRune(out[0].Text, '�') {
		t.Fatalf("line of %d bytes, want at most %d and valid UTF-8", len(out[0].Text), proto.StoppedCopyMaxLine)
	}
}
