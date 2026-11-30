// Limits on live output lines (#113), shared by the helper (before it sends)
// and the control server (when it receives): one line is cut to LogLineMax
// bytes with LineCutMark, and a batch stays well under the 1 MiB a helper
// message may be, so a service printing huge lines cannot break its
// server's helper connection or fill the control server's memory.
package proto

import "encoding/json"

const (
	// LogLineMax is how many bytes of one output line are kept.
	LogLineMax = 16 << 10
	// LogBatchMaxBytes is the most a batch of output lines may encode to,
	// a quarter of the control server's read limit.
	LogBatchMaxBytes = 256 << 10
	// LineCutMark ends a line that was cut, so a reader knows text is missing.
	LineCutMark = " … (line cut)"
)

// CutLogLine cuts l's text to LogLineMax bytes, without splitting a
// character, and marks it when it was cut.
func CutLogLine(l LogLine) LogLine {
	if len(l.Text) > LogLineMax {
		l.Text = cutUTF8(l.Text, LogLineMax) + LineCutMark
	}
	return l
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
