package agent

// A PostgreSQL restore keeps the app's own roles and the owners of its
// tables (#808). Until 1.6.1 every restore ran pg_restore --no-owner
// --no-acl, so a table its own role owned came back owned by the
// database's main user, and an app (or its migrations) logging in as that
// role could no longer change it.
//
// Now, before loading a dump, the roles its schema names (owners, grantees,
// default privileges) are made in the database it goes into:
//   - with their passwords and memberships, read from the live database
//     when it runs on the same server (a restore copy beside it, a major
//     upgrade from the old version), so the app logs in as before once the
//     copy is applied;
//   - otherwise (a deleted app's restore) without a login: the owners are
//     kept, and a role the app logs in as needs its password set again.
//
// The database's own users are never touched: their passwords are
// Stackstead's. A roles dump never leaves the server: it goes from one
// container into the other. Where the roles can't be made (a main user
// that may not create roles), the restore runs as before, without owners.

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// noOwnerFlags are pg_restore's flags when the roles could not be made.
var noOwnerFlags = []string{"--no-owner", "--no-acl"}

// PGRoleNames reads the roles a dump's schema names, from pg_restore
// --schema-only (or pg_dump --schema-only) output: the owners (OWNER TO,
// AUTHORIZATION), grantees and revokees, default privileges' roles and
// the roles of row security policies.
// PUBLIC and the CURRENT_/SESSION_ names are no roles.
func PGRoleNames(r io.Reader) []string {
	seen := map[string]bool{}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		var rest []string
		switch {
		case strings.HasPrefix(line, "ALTER ") && strings.Contains(line, " OWNER TO "):
			rest = []string{line[strings.LastIndex(line, " OWNER TO ")+len(" OWNER TO "):]}
		case strings.HasPrefix(line, "CREATE POLICY ") && strings.Contains(line, " TO "):
			rest = []string{line[strings.Index(line, " TO ")+len(" TO "):]}
		case strings.HasPrefix(line, "CREATE SCHEMA ") && strings.Contains(line, " AUTHORIZATION "):
			rest = []string{line[strings.LastIndex(line, " AUTHORIZATION ")+len(" AUTHORIZATION "):]}
		case strings.HasPrefix(line, "GRANT "), strings.HasPrefix(line, "REVOKE "), strings.HasPrefix(line, "ALTER DEFAULT PRIVILEGES "):
			for _, kw := range []string{" FOR ROLE ", " FOR USER "} {
				if i := strings.Index(line, kw); i >= 0 {
					rest = append(rest, line[i+len(kw):])
				}
			}
			for _, kw := range []string{" TO ", " FROM "} {
				if i := strings.LastIndex(line, kw); i >= 0 {
					rest = append(rest, line[i+len(kw):])
				}
			}
			if i := strings.Index(line, " GRANTED BY "); i >= 0 {
				rest = append(rest, line[i+len(" GRANTED BY "):])
			}
		}
		for _, s := range rest {
			for _, name := range pgIdents(s) {
				switch strings.ToUpper(name) {
				case "PUBLIC", "CURRENT_USER", "SESSION_USER", "CURRENT_ROLE":
					continue
				}
				if strings.ContainsFunc(name, unicode.IsControl) {
					continue // not made: its restore falls back to no owners
				}
				seen[name] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	slices.Sort(out)
	return out
}

var bareIdent = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_$]*`)

// pgIdents reads a list of identifiers separated by commas from the start
// of s, stopping at anything else (WITH, IN SCHEMA, the semicolon).
func pgIdents(s string) []string {
	var out []string
	for {
		s = strings.TrimLeft(s, " ")
		var name string
		switch {
		case strings.HasPrefix(s, `"`):
			var b strings.Builder
			i := 1
			for i < len(s) {
				if s[i] == '"' {
					if i+1 < len(s) && s[i+1] == '"' {
						b.WriteByte('"')
						i += 2
						continue
					}
					break
				}
				b.WriteByte(s[i])
				i++
			}
			if i >= len(s) {
				return out // unterminated: not a name
			}
			name, s = b.String(), s[i+1:]
		default:
			m := bareIdent.FindString(s)
			if m == "" {
				return out
			}
			// An unquoted name is folded to lower case by PostgreSQL; pg_dump
			// quotes any that is not already.
			name, s = strings.ToLower(m), s[len(m):]
		}
		if name != "" {
			out = append(out, name)
		}
		s = strings.TrimLeft(s, " ")
		if !strings.HasPrefix(s, ",") {
			return out
		}
		s = s[1:]
	}
}

// pgIdent quotes a role name for SQL.
func pgIdent(name string) string {
	return `"` + strings.ReplaceAll(name, `"`, `""`) + `"`
}

// PGRolesScript keeps, from pg_dumpall --roles-only output, the statements
// that make and set up the roles in want (CREATE ROLE, ALTER ROLE, with
// its password), and the memberships between roles that will exist (want
// and have). Nothing about a role in have: those are the database's own
// users, whose passwords are Stackstead's.
//
// The script runs as the database's main user, so only lines exactly as
// pg_dumpall writes them are kept, and memberships are written anew. A
// statement whose name or value runs over a line break (a role comment of
// several lines) is left out whole, and nothing inside it is read as a line
// of its own (#1268); a quote never closed leaves out everything.
func PGRolesScript(all string, want, have []string) string {
	lines, ok := pgStatements(all)
	if !ok {
		return ""
	}
	keep := map[string]bool{}
	for _, n := range want {
		keep[n] = true
	}
	own := map[string]bool{}
	for _, n := range have {
		own[n] = true
		delete(keep, n)
	}
	var b strings.Builder
	for _, line := range lines {
		if strings.ContainsAny(line, "\r\n") {
			continue
		}
		if rest, ok := strings.CutPrefix(line, "CREATE ROLE "); ok {
			if name, tail, ok := pgIdentAt(rest); ok && keep[name] && tail == ";" {
				b.WriteString(line + "\n")
			}
			continue
		}
		if rest, ok := strings.CutPrefix(line, "ALTER ROLE "); ok {
			if name, tail, ok := pgIdentAt(rest); ok && keep[name] && (roleWith.MatchString(tail) || roleSet.MatchString(tail)) {
				b.WriteString(line + "\n")
			}
			continue
		}
		rest, ok := strings.CutPrefix(line, "GRANT ")
		if !ok {
			continue
		}
		role, rest, ok := pgIdentAt(rest)
		if !ok {
			continue
		}
		rest, ok = strings.CutPrefix(rest, " TO ")
		if !ok {
			continue
		}
		member, rest, ok := pgIdentAt(rest)
		m := grantTail.FindStringSubmatch(rest)
		if !ok || m == nil {
			continue
		}
		if (keep[role] || own[role]) && (keep[member] || own[member]) && (keep[role] || keep[member]) {
			b.WriteString("GRANT " + pgIdent(role) + " TO " + pgIdent(member) + m[1] + ";\n")
		}
	}
	return b.String()
}

var (
	// roleWith is the rest of pg_dumpall's ALTER ROLE x WITH ...: attribute
	// words, a connection limit, an expiry and a password hash, none of which
	// can hold a quote.
	roleWith = regexp.MustCompile(`^ WITH(?: (?:[A-Z]+|CONNECTION LIMIT -?[0-9]+|VALID UNTIL '[0-9A-Za-z:+. -]+'|PASSWORD '[A-Za-z0-9$:+/=-]+'))+;$`)
	// roleSet is the rest of ALTER ROLE x SET name TO value, ...: quoted
	// values ('' inside) or plain words.
	// No backslash (an escape where standard_conforming_strings is off) and
	// no $ (a dollar quote).
	roleSet = regexp.MustCompile(`^ SET [A-Za-z_][A-Za-z0-9_.]* TO (?:'(?:[^'\\]|'')*'|[A-Za-z0-9_.-]+)(?:, (?:'(?:[^'\\]|'')*'|[A-Za-z0-9_.-]+))*;$`)
	// grantTail is the rest of GRANT role TO member: its options (kept) and
	// who granted it (left out: that role may not exist here, and the
	// restore's user grants it).
	grantTail = regexp.MustCompile(`^((?: WITH (?:ADMIN|INHERIT|SET) (?:OPTION|TRUE|FALSE)(?:, (?:ADMIN|INHERIT|SET) (?:OPTION|TRUE|FALSE))*)?)(?: GRANTED BY (?:[A-Za-z_][A-Za-z0-9_$]*|"(?:[^"]|"")*"))?;$`)
)

// pgStatements splits pg_dumpall output into its lines, a line going on
// while a quoted name or string runs over a line break, so a value of
// several lines stays inside its own statement. In an E” string a
// backslash escapes the next character. ok is false when a quote is never
// closed.
func pgStatements(sql string) (lines []string, ok bool) {
	var quote byte
	escapes := false
	start := 0
	for i := 0; i < len(sql); i++ {
		c := sql[i]
		switch {
		case quote == 0 && c == '\n':
			lines = append(lines, sql[start:i])
			start = i + 1
		case quote == 0 && c == '-' && i+1 < len(sql) && sql[i+1] == '-':
			for i+1 < len(sql) && sql[i+1] != '\n' {
				i++
			}
		case quote == 0 && (c == '"' || c == '\''):
			quote = c
			escapes = c == '\'' && i > 0 && (sql[i-1] == 'E' || sql[i-1] == 'e') && (i < 2 || !isIdentByte(sql[i-2]))
		case quote != 0 && escapes && c == '\\':
			i++
		case quote != 0 && c == quote:
			if i+1 < len(sql) && sql[i+1] == quote {
				i++ // a doubled quote is one inside
			} else {
				quote = 0
			}
		}
	}
	if start < len(sql) {
		lines = append(lines, sql[start:])
	}
	return lines, quote == 0
}

func isIdentByte(c byte) bool {
	return c == '_' || c == '$' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= 0x80
}

// pgIdentAt reads one identifier from the start of s, as pg_dumpall writes
// it, and the rest of s.
func pgIdentAt(s string) (name, rest string, ok bool) {
	if strings.HasPrefix(s, `"`) {
		var b strings.Builder
		for i := 1; i < len(s); i++ {
			if s[i] == '"' {
				if i+1 < len(s) && s[i+1] == '"' {
					b.WriteByte('"')
					i++
					continue
				}
				return b.String(), s[i+1:], b.Len() > 0
			}
			b.WriteByte(s[i])
		}
		return "", "", false
	}
	m := bareIdent.FindString(s)
	return strings.ToLower(m), s[len(m):], m != ""
}

// pgEnsureRoles makes the roles names that the database (as user, in db)
// does not have: first by script (from the live database, with passwords;
// errors such as "already exists" are let pass), then any still missing
// without a login, which it returns. It fails when a role is still missing
// after that.
func pgEnsureRoles(ctx context.Context, exec DBExec, user, db string, names []string, script string) (noLogin []string, err error) {
	if len(names) == 0 {
		return nil, nil
	}
	if script != "" {
		// As pg_dumpall's own header sets it: quotes then hold no escapes.
		script = "SET standard_conforming_strings = on;\n" + script
		_, _ = exec(ctx, []string{"psql", "-X", "-q", "-U", user, "-d", db, "-f", "-"}, strings.NewReader(script), io.Discard)
	}
	var out bytes.Buffer
	if stderr, err := exec(ctx, []string{"psql", "-X", "-U", user, "-d", db, "-tAc", "select rolname from pg_roles"}, nil, &out); err != nil {
		return nil, roleError(stderr, err)
	}
	have := map[string]bool{}
	for _, n := range strings.Split(out.String(), "\n") {
		have[strings.TrimSpace(n)] = true
	}
	var sql strings.Builder
	for _, n := range names {
		if !have[n] {
			sql.WriteString("CREATE ROLE " + pgIdent(n) + " NOLOGIN;\n")
			noLogin = append(noLogin, n)
		}
	}
	if sql.Len() == 0 {
		return nil, nil
	}
	// All or none: a role left made by a failed batch would never be
	// removed (#1268).
	if stderr, err := exec(ctx, []string{"psql", "-X", "-q", "-1", "-v", "ON_ERROR_STOP=1", "-U", user, "-d", db, "-f", "-"}, strings.NewReader(sql.String()), io.Discard); err != nil {
		return nil, roleError(stderr, err)
	}
	return noLogin, nil
}

// pgDropRoles removes roles a restore made that nothing uses after all (a
// restore that failed, or ran without owners): best effort, a role
// something depends on stays.
func pgDropRoles(ctx context.Context, exec DBExec, user, db string, names []string) {
	for _, n := range names {
		_, _ = exec(ctx, []string{"psql", "-X", "-q", "-U", user, "-d", db, "-c", "DROP ROLE IF EXISTS " + pgIdent(n)}, nil, io.Discard)
	}
}

type roleErr struct{ msg string }

func (e roleErr) Error() string { return e.msg }

func roleError(stderr string, err error) error {
	return roleErr{strings.TrimSpace(lastLines(stderr, 3) + " " + err.Error())}
}

// pgSourceRoles is pg_dumpall --roles-only of the database in container
// name, as user; without passwords when the user may not read them; "" when
// neither works.
func pgSourceRoles(ctx context.Context, exec DBExec, user string) string {
	for _, extra := range [][]string{nil, {"--no-role-passwords"}} {
		var out bytes.Buffer
		if _, err := exec(ctx, append([]string{"pg_dumpall", "-U", user, "--roles-only"}, extra...), nil, &out); err == nil {
			return out.String()
		}
	}
	return ""
}

// ownersNote is how a restore's tables came back (#1268).
type ownersNote struct {
	// none says why they came back owned by the database's main user; ""
	// when their owners were kept.
	none string
	// noLogin are the roles made without a login.
	noLogin []string
}

// words says it in plain words, "" when there is nothing to say.
func (n ownersNote) words() string {
	var out []string
	if n.none != "" {
		out = append(out, ownersNoneWords(n.none))
	}
	if len(n.noLogin) > 0 && n.none == "" {
		out = append(out, noLoginWords(n.noLogin))
	}
	return strings.Join(out, " ")
}

// result writes the note into a restore's result.
func (n ownersNote) result(b *proto.BackupResult) {
	b.Owners, b.OwnersWhy, b.NoLogin = proto.OwnersKept, "", nil
	if n.none != "" {
		b.Owners, b.OwnersWhy = proto.OwnersNone, n.none
		return
	}
	b.NoLogin = n.noLogin
}

// ownersNoneWords is the sentence for tables restored without their owners.
func ownersNoneWords(why string) string {
	return "Restored without the app's own owners: " + strings.TrimSuffix(why, ".") + ". Its own database user may not reach these tables."
}

// noLoginWords is the sentence for roles made without a login.
func noLoginWords(names []string) string {
	return "Made without a login, as none was found to copy: " + strings.Join(names, ", ") + ". If the app logs in as one of them, set its password again."
}

// pgKeepOwners makes the roles a dump names in the target and says which
// pg_restore flags to use: none when they all exist, noOwnerFlags (as
// before #808) when they could not be made or the dump's schema could not
// be read (schemaErr, or nothing). source runs commands in the live
// database to read roles from, or is nil.
func pgKeepOwners(ctx context.Context, into DBExec, user, db string, schema []byte, schemaErr error, source DBExec, sourceUser string) ([]string, ownersNote) {
	if schemaErr != nil || len(bytes.TrimSpace(schema)) == 0 {
		why := "it was empty"
		if schemaErr != nil {
			why = schemaErr.Error()
		}
		return noOwnerFlags, ownersNote{none: "the dump's table owners could not be read (" + why + ")"}
	}
	names := PGRoleNames(bytes.NewReader(schema))
	script := ""
	if source != nil {
		script = PGRolesScript(pgSourceRoles(ctx, source, sourceUser), names, []string{user, sourceUser})
	}
	noLogin, err := pgEnsureRoles(ctx, into, user, db, names, script)
	if err != nil {
		return noOwnerFlags, ownersNote{none: "the app's own roles could not be made (" + err.Error() + ")"}
	}
	return nil, ownersNote{noLogin: noLogin}
}

// ownersError reports whether a load failed over a table's owner or a
// grant: a role it names is missing, or may not be set.
func ownersError(stderr string, err error) bool {
	if err == nil {
		return false
	}
	msg := strings.ToLower(stderr + " " + err.Error())
	return strings.Contains(msg, `role "`) || strings.Contains(msg, "permission denied for schema")
}

// pipeClosed reports whether a dump stream's error is only that its reader
// stopped reading.
func pipeClosed(msg string) bool {
	msg = strings.ToLower(msg)
	return strings.Contains(msg, "closed pipe") || strings.Contains(msg, "broken pipe")
}

// ownersFailed is why a restore that kept the owners failed and ran again
// without them.
func ownersFailed(stderr string, err error) string {
	return "loading with them failed (" + strings.TrimSpace(lastLines(stderr, 3)+" "+err.Error()) + ")"
}

// execIn is a DBExec in the running container name.
func execIn(ex ContainerExec, name string) DBExec {
	return func(ctx context.Context, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
		return ex.ExecIn(ctx, name, cmd, stdin, stdout)
	}
}
