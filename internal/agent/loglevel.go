// A guess at how serious a log line is, for the error and warning counts.
// The guess itself lives in internal/loglevel, shared with the control
// server; a line saying "no error" still counts as an error, because the
// guess may overstate a line but never hide one.
package agent

import "github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/loglevel"

// Level returns "error", "warn" or "" (anything quieter) for a line of output.
func Level(text string) string {
	if l := loglevel.Classify(text); l == loglevel.Error || l == loglevel.Warn {
		return l
	}
	return ""
}
