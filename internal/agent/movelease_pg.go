// PostgreSQL under a move's quiet time (#546, the design's "How read-only
// is enforced"): what is there is read first and kept as undo steps, then
// the part users lose the data role and get SELECT instead, functions
// that run as their owner lose EXECUTE, stackstead_changer loses
// pg_write_all_data, the server's default turns read-only, and the
// sessions of the part users and the changer end. Last, what the part
// users own is looked at again: anything they own, they could still write.
package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"regexp"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// leaseSep separates the columns the quiet time reads: no name holds it.
const leaseSep = "\x1f"

// settingRe is a setting's value Stackstead writes back as it was.
var settingRe = regexp.MustCompile(`^[A-Za-z0-9_]+$`)

func checkLeasePG(p proto.MoveCheckPG) string {
	if !pgIdentRe.MatchString(p.Database.PGUser()) {
		return "The database's owner user has characters Stackstead does not write into commands."
	}
	for _, d := range p.Database.PGAll() {
		if !pgIdentRe.MatchString(d) {
			return "A database's name has characters Stackstead does not write into commands."
		}
	}
	for _, u := range p.Users {
		if !userNameRe.MatchString(u) {
			return "A part's user name is not one Stackstead makes."
		}
	}
	return ""
}

// leasePSQL runs sql as owner in db, writable whatever the server's
// default says: the session starts with default_transaction_read_only off.
// tx runs it in one transaction. out, when set, takes the rows.
func leasePSQL(ctx context.Context, ex DBExec, owner, db, sql string, tx bool, out io.Writer) error {
	if out == nil {
		out = io.Discard
	}
	args := []string{"psql", "-X", "-q", "-tA", "-F", leaseSep, "-U", owner,
		"-d", "dbname=" + db + " options=-cdefault_transaction_read_only=off", "-v", "ON_ERROR_STOP=1"}
	if tx {
		args = append(args, "-1")
	}
	if se, err := ex(ctx, append(args, "-f", "-"), strings.NewReader(sql), out); err != nil {
		return fmt.Errorf("in %s: %s", db, pgError(se, err))
	}
	return nil
}

func leaseRows(s string) [][]string {
	var out [][]string
	for _, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		if l != "" {
			out = append(out, strings.Split(l, leaseSep))
		}
	}
	return out
}

// leaseClusterSQL reads what the server holds once: the part users that
// are members of the data role, whether the changer may write, and the
// read-only default ALTER SYSTEM set, if any.
func leaseClusterSQL(owner, users string) string {
	return `/* stackstead */ select 'member', u.rolname from pg_auth_members m join pg_roles g on g.oid = m.roleid join pg_roles u on u.oid = m.member
where g.rolname = '` + DataRole(owner) + `' and u.rolname = any(` + users + `)
union all
select 'changer', '1' from pg_auth_members m join pg_roles g on g.oid = m.roleid join pg_roles u on u.oid = m.member
where g.rolname = 'pg_write_all_data' and u.rolname = '` + ChangerRole + `'
union all
(select 'system', setting from pg_file_settings
  where name = 'default_transaction_read_only' and sourcefile like '%postgresql.auto.conf' order by seqno desc limit 1);
`
}

// leaseDatabaseSQL reads, in one database, the statements that take the
// writes away and the ones that give them back, as two columns (either
// may be empty): USAGE and SELECT the part users lack themselves, on the
// schemas and relations of the data role and the main user; and EXECUTE
// on the functions of those two that run as their owner, from PUBLIC and
// the part users, given back exactly as proacl holds it.
func leaseDatabaseSQL(owner, users string) string {
	o, d := owner, DataRole(owner)
	return `/* stackstead */ with us as (select oid, rolname from pg_roles where rolname = any(` + users + `)),
definers as (
  select p.oid, p.proacl from pg_proc p join pg_namespace n on n.oid = p.pronamespace
  where p.prosecdef and pg_get_userbyid(p.proowner) in ('` + o + `', '` + d + `')
    and n.nspname not in ('pg_catalog', 'information_schema'))
select format('grant usage on schema %I to %I', n.nspname, us.rolname), format('revoke usage on schema %I from %I', n.nspname, us.rolname)
from pg_namespace n cross join us
where pg_get_userbyid(n.nspowner) in ('` + o + `', '` + d + `') and n.nspname <> 'information_schema' and n.nspname not like 'pg\_%'
  and not exists (select 1 from aclexplode(n.nspacl) a where a.grantee = us.oid and a.privilege_type = 'USAGE')
union all
select format('grant select on %s to %I', c.oid::regclass::text, us.rolname), format('revoke select on %s from %I', c.oid::regclass::text, us.rolname)
from pg_class c join pg_namespace n on n.oid = c.relnamespace cross join us
where c.relkind in ('r', 'p', 'v', 'm', 'f', 'S') and pg_get_userbyid(c.relowner) in ('` + o + `', '` + d + `')
  and n.nspname <> 'information_schema' and n.nspname not like 'pg\_%'
  and not exists (select 1 from aclexplode(c.relacl) a where a.grantee = us.oid and a.privilege_type = 'SELECT')
union all
select 'revoke execute on routine ' || p.oid::regprocedure::text || ' from public' ||
  coalesce((select string_agg(', ' || quote_ident(rolname), '') from us), ''), ''
from definers p
union all
select '', 'grant execute on routine ' || p.oid::regprocedure::text || ' to public' from definers p
where p.proacl is null or exists (select 1 from aclexplode(p.proacl) a where a.grantee = 0 and a.privilege_type = 'EXECUTE')
union all
select '', format('grant execute on routine %s to %I', p.oid::regprocedure::text, us.rolname) from definers p cross join us
where exists (select 1 from aclexplode(p.proacl) a where a.grantee = us.oid and a.privilege_type = 'EXECUTE');
`
}

// quietPG makes one PostgreSQL part quiet. Each undo step is on disk
// before what it undoes is done. It answers what the part users own
// after their writes were taken away.
func (r *Reconciler) quietPG(ctx context.Context, ex ContainerExec, l *moveLease, p proto.MoveCheckPG) ([]proto.MoveOwned, error) {
	sid, owner, dbs := p.Database.ServiceID, p.Database.PGUser(), p.Database.PGAll()
	name, err := r.runningContainer(ctx, sid)
	if err != nil {
		return nil, fmt.Errorf("the database is not running, so it could not be made read-only")
	}
	if !waitPostgres(ctx, ex, name, owner, dbs[0]) {
		return nil, fmt.Errorf("%s", StartingUpWords)
	}
	dbx := execIn(ex, name)
	users := pgList(p.Users)
	read := func(db, sql string) ([][]string, error) {
		var buf bytes.Buffer
		if err := leasePSQL(ctx, dbx, owner, db, sql, false, &buf); err != nil {
			return nil, err
		}
		return leaseRows(buf.String()), nil
	}
	main := dbs[0]

	// What is there now.
	rows, err := read(main, leaseClusterSQL(owner, users))
	if err != nil {
		return nil, fmt.Errorf("could not read the database's users: %w", err)
	}
	var members []string
	changer, system := false, ""
	for _, row := range rows {
		if len(row) != 2 {
			continue
		}
		switch row[0] {
		case "member":
			members = append(members, row[1])
		case "changer":
			changer = true
		case "system":
			system = row[1]
		}
	}
	type pair struct{ do, undo []string }
	per := map[string]*pair{}
	for _, db := range dbs {
		rows, err := read(db, leaseDatabaseSQL(owner, users))
		if err != nil {
			return nil, fmt.Errorf("could not read what the part users may do: %w", err)
		}
		pr := &pair{}
		for _, row := range rows {
			if len(row) != 2 {
				continue
			}
			if row[0] != "" {
				pr.do = append(pr.do, row[0])
			}
			if row[1] != "" {
				pr.undo = append(pr.undo, row[1])
			}
		}
		per[db] = pr
	}

	// The ways back, on disk first.
	var give []string
	for _, u := range members {
		give = append(give, "grant "+quoteIdent(DataRole(owner))+" to "+quoteIdent(u))
	}
	if changer {
		give = append(give, "grant pg_write_all_data to "+ChangerRole)
	}
	step := func(kind, db string, stmts []string) {
		if len(stmts) > 0 {
			l.Undo = append(l.Undo, undoStep{Kind: kind, ServiceID: sid, Owner: owner, DB: db, SQL: "/* stackstead */ " + strings.Join(stmts, ";\n/* stackstead */ ") + ";\n"})
		}
	}
	step(undoSQL, main, give)
	for _, db := range dbs {
		step(undoSQL, db, per[db].undo)
	}
	back := "alter system reset default_transaction_read_only"
	if system != "" && settingRe.MatchString(system) {
		back = "alter system set default_transaction_read_only = '" + system + "'"
	}
	step(undoSystem, main, []string{back, "select pg_reload_conf()"})
	if err := r.saveLease(); err != nil {
		return nil, err
	}

	// Then the writes go.
	var take []string
	for _, u := range members {
		take = append(take, "revoke "+quoteIdent(DataRole(owner))+" from "+quoteIdent(u))
	}
	if changer {
		take = append(take, "revoke pg_write_all_data from "+ChangerRole)
	}
	run := func(db string, stmts []string, tx bool) error {
		if len(stmts) == 0 {
			return nil
		}
		return leasePSQL(ctx, dbx, owner, db, "/* stackstead */ "+strings.Join(stmts, ";\n/* stackstead */ ")+";\n", tx, nil)
	}
	if err := run(main, take, true); err != nil {
		return nil, fmt.Errorf("could not take the writes away: %w", err)
	}
	for _, db := range dbs {
		if err := run(db, per[db].do, true); err != nil {
			return nil, fmt.Errorf("could not take the writes away: %w", err)
		}
	}
	if err := run(main, []string{"alter system set default_transaction_read_only = on", "select pg_reload_conf()"}, false); err != nil {
		return nil, fmt.Errorf("could not make the database read-only: %w", err)
	}
	// No session that began before stays writable.
	ends := append([]string{ChangerRole}, p.Users...)
	if err := run(main, []string{"select pg_terminate_backend(pid) from pg_stat_activity where usename = any(" + pgList(ends) + ") and pid <> pg_backend_pid()"}, false); err != nil {
		return nil, fmt.Errorf("could not end the parts' sessions: %w", err)
	}

	// What the part users own now, after the revoke: nothing can be made
	// between this look and the end of the quiet time.
	var owned []proto.MoveOwned
	if len(p.Users) > 0 {
		for i, db := range dbs {
			shared := ""
			if i == 0 {
				shared = " or d.dbid = 0"
			}
			rows, err := read(db, moveOwnedSQL(users, shared))
			if err != nil {
				return nil, fmt.Errorf("could not read who owns what in %s: %w", db, err)
			}
			for _, row := range rows {
				if len(row) == 2 {
					owned = append(owned, proto.MoveOwned{User: row[0], Database: db, Object: row[1]})
				}
			}
		}
	}
	return owned, nil
}
