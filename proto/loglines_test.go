// Tests for the limits on live output lines (#113): a line is cut with a
// marker, and a batch is measured by its encoded size.
package proto_test

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestCutLogLineMarksALongLine(t *testing.T) {
	l := proto.CutLogLine(proto.LogLine{Text: strings.Repeat("é", proto.LogLineMax)})
	if len(l.Text) > proto.LogLineMax+len(proto.LineCutMark) || !strings.HasSuffix(l.Text, strings.TrimSpace(proto.LineCutMark)) {
		t.Fatalf("cut line is %d bytes, ends %q", len(l.Text), l.Text[len(l.Text)-20:])
	}
	if !utf8.ValidString(l.Text) {
		t.Fatal("the cut split a character")
	}
	short := proto.CutLogLine(proto.LogLine{Text: "ready"})
	if short.Text != "ready" {
		t.Fatalf("a short line changed: %q", short.Text)
	}
}

func TestLogLineSizeIsItsEncodedSize(t *testing.T) {
	// Control characters and < grow sixfold when encoded.
	l := proto.LogLine{Stream: "stdout", Container: "c1", Text: strings.Repeat("\x01<", 100)}
	raw, _ := json.Marshal(l)
	if got := proto.LogLineSize(l); got != len(raw) {
		t.Fatalf("size = %d, encoded = %d", got, len(raw))
	}
	// The worst line still fits a batch many times over.
	worst := proto.CutLogLine(proto.LogLine{Text: strings.Repeat("\x01", 1<<20)})
	if 2*proto.LogLineSize(worst) > proto.LogBatchMaxBytes {
		t.Fatalf("a worst-case cut line encodes to %d bytes, batch limit %d", proto.LogLineSize(worst), proto.LogBatchMaxBytes)
	}
}

// The control server hides secrets in whole; a secret cut in half by the
// line limit would show its first half. The cut drops the word it falls in.
func TestCutLogLineNeverEndsInsideAWord(t *testing.T) {
	secret := "s3cr3t-T0KEN-value-abcdefghijklmnop"
	text := strings.Repeat("a ", (proto.LogLineMax-10)/2) + "token=" + secret + " tail"
	l := proto.CutLogLine(proto.LogLine{Text: text})
	body := strings.TrimSuffix(l.Text, proto.LineCutMark)
	if strings.Contains(body, "s3cr") || strings.Contains(body, "token=") {
		t.Fatalf("the cut line ends with %q", body[len(body)-20:])
	}
	if !strings.HasSuffix(body, "a") {
		t.Fatalf("the words before the cut were lost: ends %q", body[len(body)-20:])
	}
	// One unbroken word over the limit keeps nothing of it.
	one := proto.CutLogLine(proto.LogLine{Text: strings.Repeat("k", proto.LogLineMax+1)})
	if one.Text != strings.TrimSpace(proto.LineCutMark) && one.Text != proto.LineCutMark {
		t.Fatalf("an unbroken word kept %d bytes", len(one.Text))
	}
	// A cut that falls on a space keeps the whole last word.
	edge := strings.Repeat("b", proto.LogLineMax) + " more"
	if got := proto.CutLogLine(proto.LogLine{Text: edge}).Text; got != strings.Repeat("b", proto.LogLineMax)+proto.LineCutMark {
		t.Fatalf("a word ending at the limit was dropped (%d bytes)", len(got))
	}
}
