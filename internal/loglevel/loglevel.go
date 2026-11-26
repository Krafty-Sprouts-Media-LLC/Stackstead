// Package loglevel works out how serious a line of app output is, so every
// line can carry a level (debug, info, warn or error) for the Logs page's
// level filter. Apps write their level in many ways, so it looks for what
// the app said (a JSON "level" field, a logfmt level=, a [WARN] tag) and
// then for the words that have always counted lines as errors or warnings.
// The two are combined by taking the more serious: the guess may overstate a
// line, never hide one. A line that says nothing is info.
package loglevel

import (
	"encoding/json"
	"strings"
)

// The four levels, least to most serious.
const (
	Debug = "debug"
	Info  = "info"
	Warn  = "warn"
	Error = "error"
)

// Rank orders a level for comparison: debug 0, info 1, warn 2, error 3.
// An unknown level ranks as info, so it is never filtered as quiet.
func Rank(level string) int {
	switch level {
	case Debug:
		return 0
	case Warn:
		return 2
	case Error:
		return 3
	}
	return 1
}

// Valid reports whether s names one of the four levels.
func Valid(s string) bool {
	return s == Debug || s == Info || s == Warn || s == Error
}

// Classify returns the level of a line of output: error, warn, info or
// debug. Whatever the line says about itself and the words in it are both
// read, and the more serious wins.
func Classify(text string) string {
	words := fromWords(text)
	said := declared(text)
	if said == "" {
		if words != "" {
			return words
		}
		return Info
	}
	if words != "" && Rank(words) > Rank(said) {
		return words
	}
	return said
}

// AtLeast reports whether level is as serious as min (empty min means all).
func AtLeast(level, min string) bool {
	return min == "" || Rank(level) >= Rank(min)
}

var (
	errorWords = []string{"error", "err", "fatal", "panic", "traceback", "critical"}
	warnWords  = []string{"warn", "warning"}
)

// fromWords is the long-standing guess: whole words anywhere in the line.
// It returns error, warn or "" (nothing found).
func fromWords(text string) string {
	lower := strings.ToLower(text)
	// Exception names run into the class name (NullPointerException).
	if strings.Contains(lower, "exception") || hasWord(lower, errorWords) {
		return Error
	}
	if hasWord(lower, warnWords) {
		return Warn
	}
	return ""
}

// declared reads the level an app wrote on purpose; "" when there is none.
func declared(text string) string {
	t := strings.TrimSpace(text)
	if strings.HasPrefix(t, "{") {
		if l := fromJSON(t); l != "" {
			return l
		}
	}
	if l := fromPairs(t); l != "" {
		return l
	}
	return fromTag(t)
}

// fromJSON reads level, lvl, severity or levelname from a JSON object line,
// as a word (zap, winston, Python) or a number (pino, bunyan).
func fromJSON(t string) string {
	var m map[string]any
	if json.Unmarshal([]byte(t), &m) != nil {
		return ""
	}
	for _, k := range []string{"level", "lvl", "severity", "levelname", "log.level", "loglevel"} {
		switch v := m[k].(type) {
		case string:
			if l := name(v); l != "" {
				return l
			}
		case float64:
			if l := number(v); l != "" {
				return l
			}
		}
	}
	return ""
}

// fromPairs reads level=warn, lvl=warn, severity=warn or levelname=warn
// (logfmt, Go slog, Python key=value formats), quoted or not.
func fromPairs(t string) string {
	lower := strings.ToLower(t)
	for _, k := range []string{"level", "lvl", "severity", "levelname", "loglevel"} {
		for i := 0; ; {
			j := strings.Index(lower[i:], k+"=")
			if j < 0 {
				break
			}
			start := i + j
			i = start + 1
			if start > 0 && isWordByte(lower[start-1]) {
				continue
			}
			v := lower[start+len(k)+1:]
			v = strings.TrimLeft(v, `"'`)
			end := 0
			for end < len(v) && isWordByte(v[end]) {
				end++
			}
			if l := name(v[:end]); l != "" {
				return l
			}
		}
	}
	return ""
}

// fromTag reads a level the line starts with, after an optional time:
// "[WARN] ...", "WARN: ...", "ERROR ...". Only the first few words count,
// and only a word in capitals or in square brackets, so a plain word like
// "fine" or "log" at the start of a message is not taken for a level.
func fromTag(t string) string {
	fields := strings.Fields(t)
	if len(fields) > 5 {
		fields = fields[:5]
	}
	for _, f := range fields {
		bracketed := strings.HasPrefix(f, "[")
		w := strings.Trim(f, "[]()<>:|-,")
		if w == "" || (!bracketed && w != strings.ToUpper(w)) {
			continue
		}
		if l := name(w); l != "" {
			return l
		}
	}
	return ""
}

// name maps the words apps use for a level to one of the four; "" when it
// is not a level word.
func name(s string) string {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "trace", "debug", "dbg", "verbose", "fine", "finer", "finest", "silly":
		return Debug
	case "info", "information", "notice", "log":
		return Info
	case "warn", "warning":
		return Warn
	case "error", "err", "fatal", "panic", "critical", "crit", "alert", "emerg", "emergency", "severe":
		return Error
	}
	return ""
}

// number maps pino and bunyan's numeric levels (10 trace ... 60 fatal).
func number(n float64) string {
	switch {
	case n <= 0:
		return ""
	case n < 30:
		return Debug
	case n < 40:
		return Info
	case n < 50:
		return Warn
	}
	return Error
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
