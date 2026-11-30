// Limits on live output lines (#113), shared by the helper (before it sends)
// and the control server (when it receives): one line is cut to LogLineMax
// bytes with LineCutMark, and a batch stays well under the 1 MiB a helper
// message may be, so a service printing huge lines cannot break its
// server's helper connection or fill the control server's memory.
package proto

import (
	"encoding/json"
	"strings"
)

const (
	// LogLineMax is how many bytes of one output line are kept.
	LogLineMax = 16 << 10
	// LogBatchMaxBytes is the most a batch of output lines may encode to,
	// a quarter of the control server's read limit.
	LogBatchMaxBytes = 256 << 10
	// LineCutMark ends a line that was cut, so a reader knows text is missing.
	LineCutMark = " … (line cut)"
)

// CutLogLine cuts l's text to at most LogLineMax bytes and marks it when it
// was cut. The cut drops the word it falls in: secrets are hidden by the
// control server only when whole, so half of one must never be shown.
func CutLogLine(l LogLine) LogLine {
	if len(l.Text) > LogLineMax {
		l.Text = MarkCut(l.Text[:LogLineMax+1])
	}
	return l
}

// MarkCut ends text that was cut short: the last byte of text is the first
// one not kept. The word the cut falls in is dropped (all of it when text
// has no space), and LineCutMark is added.
func MarkCut(text string) string {
	if text == "" {
		return strings.TrimSpace(LineCutMark)
	}
	next := text[len(text)-1]
	kept := cutUTF8(text, len(text)-1)
	if next != ' ' && next != '\t' {
		i := strings.LastIndexAny(kept, " \t")
		kept = kept[:max(i, 0)]
	}
	kept = strings.TrimRight(kept, " \t")
	if kept == "" {
		return strings.TrimSpace(LineCutMark)
	}
	return kept + LineCutMark
}

// LogLineSize is how many bytes l takes in a message. Text can grow up to
// sixfold when encoded (control characters, <, >, &), so it is measured,
// not guessed.
func LogLineSize(l LogLine) int {
	raw, err := json.Marshal(l)
	if err != nil {
		return LogBatchMaxBytes
	}
	return len(raw)
}
