package backups

import (
	"regexp"
	"strings"
)

var (
	// A key and its value: "(email)=(bob@example.com)", parentheses inside
	// too, so it runs to the last ")" on the line.
	keyValue = regexp.MustCompile(`\(.*\)=\(.*\)`)
	// A row PostgreSQL quotes in full.
	failingRow = regexp.MustCompile(`Failing row contains \(.*`)
	// Bytes that would not decode, in hex.
	hexBytes = regexp.MustCompile(`0x[0-9a-fA-F]{2}(?: 0x[0-9a-fA-F]{2})*`)
)

// schemaWords come before a quoted name of the schema, not a value: what
// failed stays named.
var schemaWords = map[string]bool{
	"table": true, "relation": true, "constraint": true, "column": true, "index": true,
	"encoding": true, "type": true, "role": true, "schema": true, "database": true,
	"sequence": true, "view": true, "function": true, "extension": true, "trigger": true,
}

// Quiet is err as it may be said (#1316): an error from pg_restore,
// PostgreSQL or the bucket can quote a row of the backed-up database (a
// CONTEXT or DETAIL line, a value that would not load, an object's key), so
// only its first line is kept and every value is hidden. A quoted name of
// the schema (a table, a constraint) stays, so what failed is still named.
// A value's quotes are not trusted to close (PostgreSQL does not escape
// them), so a quoted value hides the rest of the line.
func Quiet(err error) string {
	if err == nil {
		return ""
	}
	s, _, _ := strings.Cut(err.Error(), "\n")
	s = keyValue.ReplaceAllString(s, "(…)=(…)")
	s = failingRow.ReplaceAllString(s, "Failing row contains (…)")
	s = hexBytes.ReplaceAllString(s, "0x…")
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if q := otherQuote(s[i:]); q {
			// A translated message quotes with other marks: hide the rest.
			b.WriteString("«…»")
			return strings.TrimSpace(b.String())
		}
		switch {
		case c == '"' && schemaWords[lastWord(s[:i])]:
			end := strings.IndexByte(s[i+1:], '"')
			if end < 0 {
				b.WriteString(`"…"`)
				return strings.TrimSpace(b.String())
			}
			b.WriteString(s[i : i+end+2])
			i += end + 1
		case c == '"':
			b.WriteString(`"…"`)
			return strings.TrimSpace(b.String())
		case c == '\'' && (i == 0 || strings.IndexByte(" (=:,[", s[i-1]) >= 0):
			// A quote opens after a space or a sign; between letters it is
			// an apostrophe (storage's, can't).
			b.WriteString("'…'")
			return strings.TrimSpace(b.String())
		default:
			b.WriteByte(c)
		}
	}
	return strings.TrimSpace(b.String())
}

// otherQuotes are the quote marks translated messages use.
var otherQuotes = []string{"»", "«", "“", "”", "„", "‚", "‘", "’", "‹", "›", "「", "」"}

func otherQuote(s string) bool {
	for _, q := range otherQuotes {
		if strings.HasPrefix(s, q) {
			return true
		}
	}
	return false
}

// errorFirst puts pg_restore's own error line first (never a server's
// NOTICE that happens to say "error:"): pg_restore first
// says where it was ("while PROCESSING TOC", "from TOC entry"), and only
// then "error: COPY failed for table ...". Quiet keeps the first line.
func errorFirst(msg string) string {
	lines := strings.Split(msg, "\n")
	for i, l := range lines {
		if strings.HasPrefix(l, "pg_restore: error:") {
			return strings.Join(append(append([]string{l}, lines[:i]...), lines[i+1:]...), "\n")
		}
	}
	return msg
}

// lastWord is the word just before the end of s, lower case.
func lastWord(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return ""
	}
	return strings.ToLower(f[len(f)-1])
}
