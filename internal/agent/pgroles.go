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
)

// noOwnerFlags are pg_restore's flags when the roles could not be made.
var noOwnerFlags = []string{"--no-owner", "--no-acl"}

// PGRoleNames reads the roles a dump's schema names, from pg_restore
// --schema-only (or pg_dump --schema-only) output: the owners (OWNER TO,
// AUTHORIZATION), grantees and revokees, and default privileges' roles.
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
func PGRolesScript(all string, want, have []string) string {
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
	sc := bufio.NewScanner(strings.NewReader(all))
	sc.Buffer(make([]byte, 64<<10), 16<<20)
	for sc.Scan() {
		line := sc.Text()
		for _, verb := range []string{"CREATE ROLE ", "ALTER ROLE "} {
			if rest, ok := strings.CutPrefix(line, verb); ok {
				if names := pgIdents(rest); len(names) > 0 && keep[names[0]] {
					b.WriteString(line + "\n")
				}
			}
		}
		rest, ok := strings.CutPrefix(line, "GRANT ")
		if !ok {
			continue
		}
		roles := pgIdents(rest)
		i := strings.Index(rest, " TO ")
		if len(roles) != 1 || i < 0 {
			continue
		}
		members := pgIdents(rest[i+len(" TO "):])
		if len(members) != 1 {
			continue
		}
		role, member := roles[0], members[0]
		if (keep[role] || own[role]) && (keep[member] || own[member]) && (keep[role] || keep[member]) {
			// As written, without GRANTED BY: the granting role may not
			// exist here, and the restore's user grants it.
			stmt := strings.TrimSuffix(line, ";")
			if j := strings.Index(stmt, " GRANTED BY "); j >= 0 {
				stmt = stmt[:j]
			}
			b.WriteString(stmt + ";\n")
		}
	}
	return b.String()
}

// pgEnsureRoles makes the roles names that the database (as user, in db)
// does not have: first by script (from the live database, with passwords;
// errors such as "already exists" are let pass), then any still missing
// without a login. It fails when a role is still missing after that.
func pgEnsureRoles(ctx context.Context, exec DBExec, user, db string, names []string, script string) error {
	if len(names) == 0 {
		return nil
	}
	if script != "" {
		_, _ = exec(ctx, []string{"psql", "-X", "-q", "-U", user, "-d", db, "-f", "-"}, strings.NewReader(script), io.Discard)
	}
	var out bytes.Buffer
	if stderr, err := exec(ctx, []string{"psql", "-X", "-U", user, "-d", db, "-tAc", "select rolname from pg_roles"}, nil, &out); err != nil {
		return roleError(stderr, err)
	}
	have := map[string]bool{}
	for _, n := range strings.Split(out.String(), "\n") {
		have[strings.TrimSpace(n)] = true
	}
	var sql strings.Builder
	for _, n := range names {
		if !have[n] {
			sql.WriteString("CREATE ROLE " + pgIdent(n) + " NOLOGIN;\n")
		}
	}
	if sql.Len() == 0 {
		return nil
	}
	if stderr, err := exec(ctx, []string{"psql", "-X", "-q", "-v", "ON_ERROR_STOP=1", "-U", user, "-d", db, "-f", "-"}, strings.NewReader(sql.String()), io.Discard); err != nil {
		return roleError(stderr, err)
	}
	return nil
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

// pgKeepOwners makes the roles a dump names in the target and says which
// pg_restore flags to use: none when they all exist, noOwnerFlags (as
// before #808) when they could not be made. schema is the dump's schema
// as SQL; source runs commands in the live database to read roles from,
// or is nil.
func pgKeepOwners(ctx context.Context, into DBExec, user, db string, schema io.Reader, source DBExec, sourceUser string, logf func(string)) []string {
	names := PGRoleNames(schema)
	script := ""
	if source != nil {
		script = PGRolesScript(pgSourceRoles(ctx, source, sourceUser), names, []string{user, sourceUser})
	}
	if err := pgEnsureRoles(ctx, into, user, db, names, script); err != nil {
		if logf != nil {
			logf("The database's own roles could not be made, so its tables are restored owned by " + user + ": " + err.Error())
		}
		return noOwnerFlags
	}
	return nil
}

// execIn is a DBExec in the running container name.
func execIn(ex ContainerExec, name string) DBExec {
	return func(ctx context.Context, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
		return ex.ExecIn(ctx, name, cmd, stdin, stdout)
	}
}
