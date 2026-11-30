// Reading a copy's output line by line. A line of any length is cut to
// proto.LogLineMax and marked, and reading carries on after it: a scanner
// with a size limit would stop at the first huge line, and the copy's
// output would silently stop being followed and kept (#113).
package docker

import (
	"bufio"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// timeRoom is kept beyond proto.LogLineMax for the time Docker puts first.
const timeRoom = 64

// readLines calls fn with each line of src until src ends or fn returns
// false. Lines start with Docker's time when it was asked for; it becomes At.
func readLines(src io.Reader, stream, container string, fn func(proto.LogLine) bool) {
	r := bufio.NewReaderSize(src, 64<<10)
	keep := proto.LogLineMax + timeRoom
	var buf []byte
	total := 0 // the whole line's length, kept or not
	for {
		part, err := r.ReadSlice('\n')
		total += len(part)
		if room := keep - len(buf); room > 0 {
			buf = append(buf, part[:min(len(part), room)]...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue // the rest of a long line is dropped, not held in memory
		}
		if err != nil && total == 0 {
			return
		}
		// part can be empty after a full buffer (#1135).
		if len(part) > 0 && part[len(part)-1] == '\n' {
			total--
		}
		cut := total > keep
		text := strings.TrimSuffix(strings.TrimSuffix(string(buf), "\n"), "\r")
		buf, total = buf[:0], 0
		line := proto.LogLine{Stream: stream, Container: container, Text: text}
		if ts, rest, ok := strings.Cut(line.Text, " "); ok {
			if at, perr := time.Parse(time.RFC3339Nano, ts); perr == nil {
				line.At, line.Text = at, rest
			}
		}
		switch {
		case len(line.Text) > proto.LogLineMax:
			line = proto.CutLogLine(line)
		case cut:
			// Not reached with Docker's times, which are shorter than
			// timeRoom; kept so a cut line is always marked whole-word.
			line.Text = proto.MarkCut(line.Text + "x")
		}
		if !fn(line) || err != nil {
			return
		}
	}
}
