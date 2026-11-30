// Tests for the limits on what is kept of a stopped copy (#960).
package proto_test

import (
	"fmt"
	"strings"
	"testing"
	"time"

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

// stdout and stderr are read apart, so a line can arrive before older ones
// from the other stream: what is kept is in the order it was written (#1014).
func TestCutStoppedLinesPutsLinesInTheOrderTheyWereWritten(t *testing.T) {
	at := time.Date(2026, 11, 29, 20, 0, 0, 0, time.UTC)
	in := []proto.LogLine{
		{At: at.Add(3 * time.Second), Stream: "stderr", Text: "boom"},
		{At: at.Add(1 * time.Second), Stream: "stdout", Text: "starting"},
		{At: at.Add(2 * time.Second), Stream: "stdout", Text: "listening"},
	}
	out := proto.CutStoppedLines(in)
	if len(out) != 3 || out[0].Text != "starting" || out[1].Text != "listening" || out[2].Text != "boom" {
		t.Fatalf("kept %+v, want starting, listening, boom", out)
	}
}

// #1126: a cut stopped line is marked like a live one, so the control server
// can tell where it was cut (and hide a secret the cut fell in).
func TestCutStoppedLinesMarksTheCut(t *testing.T) {
	long := strings.Repeat("word ", proto.StoppedCopyMaxLine)
	out := proto.CutStoppedLines([]proto.LogLine{{Text: long}})
	if len(out) != 1 || !strings.HasSuffix(out[0].Text, proto.LineCutMark) || len(out[0].Text) > proto.StoppedCopyMaxLine {
		t.Fatalf("cut line ends %q, %d bytes; want the cut mark within %d", out[0].Text[max(0, len(out[0].Text)-20):], len(out[0].Text), proto.StoppedCopyMaxLine)
	}
}
