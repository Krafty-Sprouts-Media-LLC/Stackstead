// The look inside before a move (#546, proto/move.go): for each running
// PostgreSQL part, what its own users own, the functions that run as the
// data role or the main user, and who logs in as the main user from
// outside; for each Redis-like part, whether it can hold writes. It only
// reads, as the database's owner user inside its container.
package agent

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func (r *Reconciler) moveCheck(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true, MoveCheck: &proto.MoveCheckResult{}}
	if j.MoveCheck == nil {
		res.OK, res.Message = false, "The job says nothing to check."
		return res
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		res.OK, res.Message = false, "This helper cannot reach into containers."
		return res
	}
	for _, p := range j.MoveCheck.Postgres {
		res.MoveCheck.Postgres = append(res.MoveCheck.Postgres, r.movePG(ctx, ex, p))
	}
	for _, d := range j.MoveCheck.Redis {
		res.MoveCheck.Redis = append(res.MoveCheck.Redis, r.moveRedis(ctx, ex, d))
	}
	return res
}

func (r *Reconciler) movePG(ctx context.Context, ex ContainerExec, p proto.MoveCheckPG) proto.MoveCheckPGResult {
	out := proto.MoveCheckPGResult{ServiceID: p.Database.ServiceID}
	owner := p.Database.PGUser()
	dbs := p.Database.PGAll()
	if !pgIdentRe.MatchString(owner) {
		out.Error = "The database's owner user has characters Stackstead does not write into commands."
		return out
	}
	for _, d := range dbs {
		if !pgIdentRe.MatchString(d) {
			out.Error = "A database's name has characters Stackstead does not write into commands."
			return out
		}
	}
	for _, u := range p.Users {
		if !userNameRe.MatchString(u) {
			out.Error = "A part's user name is not one Stackstead makes."
			return out
		}
	}
	name, err := r.runningContainer(ctx, p.Database.ServiceID)
	if err != nil {
		out.Error = "The database is not running, so it could not be looked at."
		return out
	}
	if !waitPostgres(ctx, ex, name, owner, dbs[0]) {
		out.Error = StartingUpWords
		return out
	}
	q := func(db, sql string) ([][]string, error) {
		var buf bytes.Buffer
		se, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-tA", "-F", "\t", "-U", owner, "-d", db, "-v", "ON_ERROR_STOP=1", "-f", "-"},
			strings.NewReader(sql), &buf)
		if err != nil {
			return nil, fmt.Errorf("%s", pgError(se, err))
		}
		return tsvRows(buf.String()), nil
	}
	users := pgList(p.Users)
	for i, d := range dbs {
		if len(p.Users) > 0 {
			// Shared objects (dbid 0) once, with the main database.
			shared := ""
			if i == 0 {
				shared = " or d.dbid = 0"
			}
			rows, err := q(d, moveOwnedSQL(users, shared))
			if err != nil {
				out.Error = "Could not read who owns what in " + d + ": " + err.Error()
				return out
			}
			for _, row := range rows {
				if len(row) == 2 {
					out.Owned = append(out.Owned, proto.MoveOwned{User: row[0], Database: d, Object: row[1]})
				}
			}
		}
		rows, err := q(d, moveDefinersSQL(owner))
		if err != nil {
			out.Error = "Could not read the functions of " + d + ": " + err.Error()
			return out
		}
		for _, row := range rows {
			if len(row) == 1 {
				out.Definers = append(out.Definers, d+": "+row[0])
			}
		}
	}
	rows, err := q(dbs[0], moveOutsideSQL(owner))
	if err != nil {
		out.Error = "Could not read who is signed in: " + err.Error()
		return out
	}
	for _, row := range rows {
		if len(row) == 1 && !slices.Contains(out.Outside, row[0]) {
			out.Outside = append(out.Outside, row[0])
		}
	}
	return out
}

// pgList is names as a SQL array of string literals. Each is checked
// against userNameRe first, so none holds a quote.
func pgList(names []string) string {
	q := make([]string, len(names))
	for i, n := range names {
		q[i] = "'" + n + "'"
	}
	return "array[" + strings.Join(q, ", ") + "]::text[]"
}

// moveOwnedSQL lists what the users own in the current database (and the
// shared objects, when shared says so), from the owner entries of
// pg_shdepend: every kind of object.
func moveOwnedSQL(users, shared string) string {
	return `/* stackstead */ select r.rolname, coalesce(pg_describe_object(d.classid, d.objid, d.objsubid), d.classid::regclass::text || ' ' || d.objid)
from pg_shdepend d join pg_roles r on r.oid = d.refobjid
where d.deptype = 'o' and d.refclassid = 'pg_authid'::regclass and r.rolname = any(` + users + `)
  and (d.dbid = (select oid from pg_database where datname = current_database())` + shared + `)
order by 1, 2;
`
}

// moveDefinersSQL lists the functions that run as the data role or the
// main user.
func moveDefinersSQL(owner string) string {
	return `/* stackstead */ select p.oid::regprocedure::text from pg_proc p join pg_namespace n on n.oid = p.pronamespace
where p.prosecdef and pg_get_userbyid(p.proowner) in ('` + owner + `', '` + DataRole(owner) + `')
  and n.nspname not in ('pg_catalog', 'information_schema')
order by 1;
`
}

// moveOutsideSQL lists the addresses that log in as the main user over
// the network, not from inside the container: Stackstead's helper, backups
// and tools all run inside it.
func moveOutsideSQL(owner string) string {
	return `/* stackstead */ select distinct host(client_addr) from pg_stat_activity
where usename = '` + owner + `' and client_addr is not null and not (client_addr << '127.0.0.0/8' or client_addr = '::1')
  and pid <> pg_backend_pid()
order by 1;
`
}

func tsvRows(s string) [][]string {
	var out [][]string
	for _, l := range strings.Split(strings.TrimRight(s, "\n"), "\n") {
		if l != "" {
			out = append(out, strings.Split(l, "\t"))
		}
	}
	return out
}

func (r *Reconciler) moveRedis(ctx context.Context, ex ContainerExec, d proto.DBRef) proto.MoveCheckRedisResult {
	out := proto.MoveCheckRedisResult{ServiceID: d.ServiceID}
	name, err := r.runningContainer(ctx, d.ServiceID)
	if err != nil {
		out.Error = "It is not running, so it could not be looked at."
		return out
	}
	var buf bytes.Buffer
	if _, err := ex.ExecIn(ctx, name, []string{"sh", "-c", redisAuth + proto.RedisCLIShell + " INFO server"}, nil, &buf); err != nil {
		out.Error = "Could not read its version: " + err.Error()
		return out
	}
	out.Version, out.CanPause = redisCanPause(buf.String())
	return out
}

// redisCanPause reads INFO server: the version, and whether CLIENT PAUSE
// takes WRITE (Redis 6.2 and newer, every Valkey).
func redisCanPause(info string) (string, bool) {
	kv := map[string]string{}
	for _, l := range strings.Split(info, "\n") {
		if k, v, ok := strings.Cut(strings.TrimSpace(l), ":"); ok {
			kv[k] = v
		}
	}
	if v := kv["valkey_version"]; v != "" || kv["server_name"] == "valkey" {
		if v == "" {
			v = kv["redis_version"]
		}
		return "Valkey " + v, true
	}
	v := kv["redis_version"]
	parts := strings.Split(v, ".")
	if len(parts) < 2 {
		return v, false
	}
	major, err1 := strconv.Atoi(parts[0])
	minor, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil {
		return v, false
	}
	return v, major > 6 || (major == 6 && minor >= 2)
}

// giveToDataRole gives everything user owns, in each of dbs, to the data
// role, one database at a time in a transaction each (DBUserGive).
func giveToDataRole(ctx context.Context, ex DBExec, user, owner string, dbs []string) error {
	for _, d := range dbs {
		sql := `/* stackstead */ do $ss$ begin
  if exists (select 1 from pg_roles where rolname = '` + user + `') then
    execute 'reassign owned by "` + user + `" to "` + DataRole(owner) + `"';
  end if;
end $ss$;
`
		if se, err := ex(ctx, []string{"psql", "-X", "-q", "-1", "-U", owner, "-d", d, "-v", "ON_ERROR_STOP=1", "-f", "-"}, strings.NewReader(sql), io.Discard); err != nil {
			return fmt.Errorf("in %s: %s", d, pgError(se, err))
		}
	}
	return nil
}
