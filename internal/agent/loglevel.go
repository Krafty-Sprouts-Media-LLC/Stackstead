// A guess at how serious a log line is, from the words apps commonly use.
// It is a guess: a line saying "no error" counts as an error.
package agent

import "strings"

// Words that mark a line as an error or a warning, matched as whole words,
// whatever their case.
var (
	errorWords = []string{"error", "err", "fatal", "panic", "traceback", "critical"}
	warnWords  = []string{"warn", "warning"}
)

// Level returns "error", "warn" or "" for a line of output.
func Level(text string) string {
	lower := strings.ToLower(text)
	// Exception names run into the class name (NullPointerException).
	if strings.Contains(lower, "exception") || hasWord(lower, errorWords) {
		return "error"
	}
	if hasWord(lower, warnWords) {
		return "warn"
	}
	return ""
}

// hasWord reports whether s holds one of words with no letter, digit or
// underscore directly before or after it.
func hasWord(s string, words []string) bool {
	for _, w := range words {
		for i := 0; ; {
			j := strings.Index(s[i:], w)
			if j < 0 {
				break
			}
			start, end := i+j, i+j+len(w)
			if (start == 0 || !isWordByte(s[start-1])) && (end == len(s) || !isWordByte(s[end])) {
				return true
			}
			i = start + 1
		}
	}
	return false
}

func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= '0' && b <= '9' || b == '_'
}
