// The one reader of references in a value (#1688): ${NAME} and Compose's
// other forms, with a default or other value that itself holds references
// (${A:-${B:-x}}), found by counting braces rather than stopping at the first
// }. A deploy's filling-in (expandRefs, References) and the Compose import
// (services.Interpolate) both read values with it, so every ${...} form,
// nested or not, deploys as the import read it. The two differ only where
// the deploy keeps a value as typed: a bare $NAME and a $$ that is not $${.
package variables

import "strings"

// Reader reads the references in a value. At is called for each one met,
// outside in and left to right, and gives the text to put in its place; a
// reference inside its argument is read only when At reads the argument
// itself, with Read, so a default that is not used is never filled in.
type Reader struct {
	// Compose reads the value as Compose does: a bare $NAME is a reference
	// too, and $$ is a plain $. Without it, as a deploy reads a value, only
	// ${...} is a reference, $${ is the text ${, and every other $ is kept
	// as typed, so a value with a $ in it (a password, a shell line) is
	// never altered.
	Compose bool
	// At gives what one reference becomes: name, then op (one of "", ":-",
	// "-", ":?", "?", ":+" and "+") and arg, the text after op, as written.
	At func(name, op, arg string) string
}

// Read fills in s's references. A ${ that is never closed is kept as
// written from there on, never half filled in; so is a ${...} that is not a
// reference ($ followed by {1} or {A B}).
func (r Reader) Read(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] != '$' || i+1 == len(s) {
			b.WriteByte(s[i])
			i++
			continue
		}
		switch c := s[i+1]; {
		case c == '$' && r.Compose:
			b.WriteByte('$')
			i += 2
		case c == '$' && i+2 < len(s) && s[i+2] == '{':
			b.WriteString("${") // $${ is the text ${
			i += 3
		case c == '$':
			b.WriteString("$$")
			i += 2
		case c == '{':
			end := closing(s, i+2)
			if end < 0 {
				b.WriteString(s[i:])
				return b.String()
			}
			b.WriteString(r.reference(s[i+2 : end]))
			i = end + 1
		case r.Compose && nameStart(c):
			j := i + 2
			for j < len(s) && nameByte(s[j]) {
				j++
			}
			b.WriteString(r.At(s[i+1:j], "", ""))
			i = j
		default:
			b.WriteByte('$')
			i++
		}
	}
	return b.String()
}

// closing finds the } that ends the reference whose body starts at from;
// -1 when there is none. It counts braces as Compose does (compose-go's
// getFirstBraceClosingIndex): every { opens a level, a reference's or a
// plain one in a default such as {"k":1}, and the byte after it is passed
// over; every } closes one (#1697).
func closing(s string, from int) int {
	depth := 0
	// The { of ${ was the first level; Compose passes over the byte after it.
	for i := from + 1; i < len(s); i++ {
		switch s[i] {
		case '}':
			if depth == 0 {
				return i
			}
			depth--
		case '{':
			depth++
			i++
		}
	}
	return -1
}

func nameStart(c byte) bool { return c == '_' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' }
func nameByte(c byte) bool  { return nameStart(c) || c >= '0' && c <= '9' }

// refOps are the operators a reference may have after its name, longest
// first.
var refOps = []string{":-", ":?", ":+", "-", "?", "+"}

// reference reads one reference's body: NAME, then perhaps an operator and
// its argument. A body that is not one is kept as written.
func (r Reader) reference(body string) string {
	j := 0
	for j < len(body) && nameByte(body[j]) {
		j++
	}
	name, rest := body[:j], body[j:]
	if name == "" || !nameStart(name[0]) {
		return "${" + body + "}"
	}
	op := ""
	for _, o := range refOps {
		if strings.HasPrefix(rest, o) {
			op, rest = o, rest[len(o):]
			break
		}
	}
	if op == "" && rest != "" {
		return "${" + body + "}" // not a reference Compose reads
	}
	return r.At(name, op, rest)
}

// Fill gives what a reference becomes as Compose fills it in, given v, the
// variable's value, and set, whether it is set. read fills in the argument
// (a default or other value) when it is used. missing reports a reference
// the value cannot do without: ${NAME:?message} with NAME empty or
// ${NAME?message} with NAME unset; the reference then gives v.
func Fill(op, arg, v string, set bool, read func(string) string) (out string, missing bool) {
	full := set && v != ""
	switch op {
	case ":-":
		if full {
			return v, false
		}
		return read(arg), false
	case "-":
		if set {
			return v, false
		}
		return read(arg), false
	case ":?":
		return v, !full
	case "?":
		return v, !set
	case ":+":
		if full {
			return read(arg), false
		}
		return "", false
	case "+":
		if set {
			return read(arg), false
		}
		return "", false
	}
	return v, false
}
