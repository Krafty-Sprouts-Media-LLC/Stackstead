// Cutting what is kept of a copy that stopped to its limits (#960), shared by
// the helper (before it sends) and the control server (before it stores).
package proto

import (
	"slices"
)

// byTime orders lines by when they were written.
func byTime(a, b LogLine) int { return a.At.Compare(b.At) }

// timed reports whether every line says when it was written; lines from a
// helper that sent no times keep the order they came in.
func timed(lines []LogLine) bool {
	return !slices.ContainsFunc(lines, func(l LogLine) bool { return l.At.IsZero() })
}

// CutStoppedLines keeps the newest lines of a stopped copy that fit the
// limits: at most StoppedCopyMaxLines lines and StoppedCopyMaxBytes bytes of
// text, each line cut to StoppedCopyMaxLine bytes. The lines are put in the
// order they were written, not the order they arrived: stdout and stderr are
// read apart, so one can arrive long before the other's older lines (#1014).
func CutStoppedLines(lines []LogLine) []LogLine {
	if timed(lines) && !slices.IsSortedFunc(lines, byTime) {
		lines = slices.Clone(lines)
		slices.SortStableFunc(lines, byTime)
	}
	out := make([]LogLine, 0, min(len(lines), StoppedCopyMaxLines))
	total := 0
	for i := len(lines) - 1; i >= 0 && len(out) < StoppedCopyMaxLines; i-- {
		l := lines[i]
		if len(l.Text) > StoppedCopyMaxLine {
			// Marked like a live line, the word it falls in dropped, so the
			// control server can tell where it was cut (#1126).
			l.Text = MarkCut(l.Text[:StoppedCopyMaxLine-len(LineCutMark)+1])
		}
		if total+len(l.Text) > StoppedCopyMaxBytes {
			break
		}
		total += len(l.Text)
		out = append(out, l)
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// cutUTF8 cuts s to at most n bytes without splitting a character.
func cutUTF8(s string, n int) string {
	for n > 0 && n < len(s) && s[n]&0xC0 == 0x80 {
		n--
	}
	return s[:n]
}
