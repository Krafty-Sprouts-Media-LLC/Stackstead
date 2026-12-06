// Each linked app's own PostgreSQL user (Phase 9 database tools, design
// 5.4): its name. <app>_<part>, made safe by PostgreSQL's own rules: lower
// case, letters, digits and _, starting with a letter, at most 63
// characters, never pg_*, never a name PostgreSQL or Stackstead keeps, and
// _2, _3 when taken.
package databases

import (
	"crypto/sha256"
	"encoding/hex"
	"strconv"
	"strings"
)

// maxUserName is PostgreSQL's longest name.
const maxUserName = 63

// reservedWords are PostgreSQL's reserved key words (its documentation's
// SQL Key Words table: "reserved" and "reserved, can be function or type").
var reservedWords = map[string]bool{}

func init() {
	for _, w := range strings.Fields(`all analyse analyze and any array as asc asymmetric authorization binary both case cast
		check collate collation column concurrently constraint create cross current_catalog current_date current_role
		current_schema current_time current_timestamp current_user default deferrable desc distinct do else end except
		false fetch for foreign freeze from full grant group having ilike in initially inner intersect into is isnull
		join lateral leading left like limit localtime localtimestamp natural not notnull null offset on only or order
		outer overlaps placing primary references returning right select session_user similar some symmetric
		system_user table tablesample then to trailing true union unique user using variadic verbose when where
		window with`) {
		reservedWords[w] = true
	}
}

// kept reports a name a user may not have as it is.
func kept(n string) bool {
	return reservedWords[n] || n == "public" || n == "postgres" || n == "app" || strings.HasPrefix(n, "stackstead_")
}

// safeName lower-cases s and turns anything but a letter, digit or _ into _.
func safeName(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// cut keeps n at most max characters, ending with a short mark of the whole
// so two long names that start alike stay apart.
func cut(n string, max int) string {
	if len(n) <= max {
		return n
	}
	sum := sha256.Sum256([]byte(n))
	end := "_" + hex.EncodeToString(sum[:3])
	return strings.TrimRight(n[:max-len(end)], "_") + end
}

// UserName is the user an app's part signs in as: <app>_<part> (or <app>
// alone when part is empty), made safe. taken reports names already used in
// that database; the first free of name, name_2, name_3 ... is returned.
func UserName(app, part string, taken func(string) bool) string {
	return userNameWithin(app, part, taken, maxUserName)
}

// userNameWithin is UserName at most maxLen characters long.
func userNameWithin(app, part string, taken func(string) bool, maxLen int) string {
	n := safeName(app)
	if p := safeName(part); p != "" {
		n += "_" + p
	}
	n = strings.Trim(n, "_")
	if n == "" {
		n = "app_user"
	}
	if c := n[0]; c < 'a' || c > 'z' || strings.HasPrefix(n, "pg_") {
		n = "u_" + n
	}
	if kept(n) {
		n += "_app"
	}
	n = cut(n, maxLen)
	if taken == nil || !taken(n) {
		return n
	}
	for i := 2; ; i++ {
		s := "_" + strconv.Itoa(i)
		c := cut(n, maxLen-len(s)) + s
		if !taken(c) {
			return c
		}
	}
}

// otherName is the name the second of a link's two users takes (they take
// turns when its password changes): name_b, within the length.
func otherName(n string) string {
	if strings.HasSuffix(n, "_b") {
		return strings.TrimSuffix(n, "_b")
	}
	return cut(n, maxUserName-2) + "_b"
}
