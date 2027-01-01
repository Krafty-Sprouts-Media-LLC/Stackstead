package backups

import (
	"net/url"
	"strings"
)

// pgTarget splits a database's address into what a PostgreSQL tool gets on
// its command line, which every user of the machine can read, and its
// password, which goes in the tool's environment. It reads every form
// pgxpool does: postgres:// with the password beside the user or as a
// parameter, and "host=... password=...".
func pgTarget(dsn string) (target, password string) {
	if strings.HasPrefix(dsn, "postgres://") || strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil {
			return dsn, ""
		}
		if u.User != nil {
			password, _ = u.User.Password()
			u.User = url.User(u.User.Username())
		}
		if q := u.Query(); q.Has("password") {
			password = q.Get("password") // it wins over the one beside the user
			q.Del("password")
			u.RawQuery = q.Encode()
		}
		return u.String(), password
	}
	// keyword = value pairs, a value perhaps in single quotes, with \ before
	// a quote or a backslash.
	var kept []string
	rest := dsn
	for {
		rest = strings.TrimLeft(rest, " \t\r\n")
		name, after, ok := strings.Cut(rest, "=")
		if !ok {
			if rest != "" {
				kept = append(kept, rest)
			}
			break
		}
		name = strings.TrimSpace(name)
		after = strings.TrimLeft(after, " \t\r\n")
		var value strings.Builder
		quoted := strings.HasPrefix(after, "'")
		i := 0
		if quoted {
			i = 1
		}
		for ; i < len(after); i++ {
			c := after[i]
			if c == '\\' && i+1 < len(after) {
				i++
				value.WriteByte(after[i])
				continue
			}
			if quoted && c == '\'' {
				i++
				break
			}
			if !quoted && strings.IndexByte(" \t\r\n", c) >= 0 {
				break
			}
			value.WriteByte(c)
		}
		if name == "password" {
			password = value.String()
		} else {
			kept = append(kept, name+"="+after[:i])
		}
		rest = after[i:]
	}
	return strings.Join(kept, " "), password
}
