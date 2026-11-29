// Cutting what is kept of a copy that stopped to its limits (#960), shared by
// the helper (before it sends) and the control server (before it stores).
package proto

// CutStoppedLines keeps the newest lines of a stopped copy that fit the
// limits: at most StoppedCopyMaxLines lines and StoppedCopyMaxBytes bytes of
// text, each line cut to StoppedCopyMaxLine bytes. The lines keep their order.
func CutStoppedLines(lines []LogLine) []LogLine {
	out := make([]LogLine, 0, min(len(lines), StoppedCopyMaxLines))
	total := 0
	for i := len(lines) - 1; i >= 0 && len(out) < StoppedCopyMaxLines; i-- {
		l := lines[i]
		if len(l.Text) > StoppedCopyMaxLine {
			l.Text = cutUTF8(l.Text, StoppedCopyMaxLine)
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
