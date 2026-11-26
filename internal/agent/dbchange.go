// An owner's change to a database (Phase 9 database tools, design 5.3): one
// statement, tried first inside a transaction that is always rolled back,
// then run for real. Changes run as stackstead_changer, a role Stackstead
// makes in the database that may read and write rows (pg_read_all_data and
// pg_write_all_data) and nothing else: it is no superuser and a member of no
// other role, so it cannot run programs on the server, read its files, end
// other sessions, or make or change users and passwords. It signs in over
// the container's own socket and has no password.
//
// The statement goes inside a PL/pgSQL EXECUTE, which runs exactly what it
// is given and refuses COMMIT and ROLLBACK, so a try cannot keep what it
// did. The row count comes back in the error that ends the try (and rolls
// it back), or in a notice after the real run. psql's own backslash
// commands are refused, as for questions: psql -c never reads them inside a
// statement, only at its start. A change never outlives the time it was
// given: its timeout is the window's time left, and a stop ends every
// changer session in the database from outside.
package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ChangeTimeout is how long one change may run, tried or for real. A lock
// held by the app makes it wait at most ChangeLockWait, so a busy table
// gives an answer instead of a stall.
const (
	ChangeTimeout  = 2 * time.Minute
	ChangeLockWait = 10 * time.Second
)

// ChangerRole is the role changes run as.
const ChangerRole = "stackstead_changer"

// changerSetup makes the changer role when it is missing and holds it to
// rows only: no superuser or other powers, and no membership but the two
// data roles (a membership in the owner role would let it become a
// superuser with SET ROLE).
const changerSetup = `/* stackstead */ do $$ declare r record; begin
  if not exists (select 1 from pg_roles where rolname = '` + ChangerRole + `') then
    create role ` + ChangerRole + ` login;
  end if;
  alter role ` + ChangerRole + ` nosuperuser nocreatedb nocreaterole noreplication nobypassrls inherit login password null;
  for r in select g.rolname from pg_auth_members m join pg_roles g on g.oid = m.roleid join pg_roles u on u.oid = m.member
      where u.rolname = '` + ChangerRole + `' and g.rolname not in ('pg_read_all_data', 'pg_write_all_data') loop
    execute format('revoke %I from ` + ChangerRole + `', r.rolname);
  end loop;
end $$;
/* stackstead */ grant pg_read_all_data, pg_write_all_data to ` + ChangerRole + `;
/* stackstead */ alter role ` + ChangerRole + ` set statement_timeout = '2min';
/* stackstead */ alter role ` + ChangerRole + ` set idle_in_transaction_session_timeout = '30s';
`

// stopChanges ends every changer session in the database. The role a
// session signed in as cannot be changed from inside it, unlike its
// application_name.
const stopChanges = "/* stackstead */ select pg_terminate_backend(pid) from pg_stat_activity where usename = '" + ChangerRole + "' and datname = current_database() and pid <> pg_backend_pid()"

// prepareChanger makes the changer role and its limits, as the owner.
func prepareChanger(ctx context.Context, ex ContainerExec, name, owner, db string) error {
	if se, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-U", owner, "-d", db, "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(changerSetup), io.Discard); err != nil {
		return errors.New(pgError(se, err))
	}
	return nil
}

// stopChangesIn ends every change still running in the database, as the owner.
func stopChangesIn(ctx context.Context, ex ContainerExec, name, owner, db string) error {
	if se, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-U", owner, "-d", db, "-v", "ON_ERROR_STOP=1", "-c", stopChanges},
		nil, io.Discard); err != nil {
		return errors.New(pgError(se, err))
	}
	return nil
}

// changeTimeout is the time a change may take: the window's time left, at
// most ChangeTimeout.
func changeTimeout(ms int64) time.Duration {
	d := ChangeTimeout
	if ms > 0 && time.Duration(ms)*time.Millisecond < d {
		d = time.Duration(ms) * time.Millisecond
	}
	return d
}

// rowsMark carries the row count out of the DO block.
var rowsMark = regexp.MustCompile(`ss-rows:(\d+)`)

// changeBlock wraps sql in a DO block that runs it once. try ends the block
// with an error carrying the count, which rolls everything back.
func changeBlock(sql string, try bool) string {
	sql = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(sql), ";"))
	tag := "ss_" + randomHex(8)
	for strings.Contains(sql, "$"+tag+"$") {
		tag = "ss_" + randomHex(8)
	}
	q := "$" + tag + "$"
	end := "raise notice 'ss-rows:%', n;"
	if try {
		end = "raise exception 'ss-rows:%', n;"
	}
	outer := "$" + tag + "_do$"
	return "/* stackstead change */ do " + outer + " declare n bigint; begin execute " + q + sql + q +
		"; get diagnostics n = row_count; " + end + " end " + outer
}

func randomHex(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// changeQuery tries (rolled back) or runs one change as the changer, for
// at most timeout.
func changeQuery(ctx context.Context, ex ContainerExec, name, owner, db, id, sql string, try bool, timeout time.Duration) *proto.DBQueryResult {
	out := &proto.DBQueryResult{}
	sql = strings.TrimSpace(sql)
	switch {
	case sql == "":
		out.Error = "Type a statement in SQL first."
		return out
	case strings.HasPrefix(sql, `\`):
		out.Error = "Only SQL runs here. psql's own commands, which start with a backslash, do not."
		return out
	}
	if timeout < time.Second {
		out.Error = "The time allowed for changes is over. Nothing was run."
		return out
	}
	if err := prepareChanger(ctx, ex, name, owner, db); err != nil {
		out.Error = "Could not prepare the user changes run as, so nothing was run: " + err.Error()
		return out
	}
	app := "ssc-" + safeAppName.ReplaceAllString(id, "")
	qctx, cancel := context.WithTimeout(ctx, timeout+5*time.Second)
	defer cancel()
	start := time.Now()
	se, err := ex.ExecIn(qctx, name, []string{"psql", "-X", "-q", "-d", "dbname=" + db + " user=" + ChangerRole + " application_name=" + app,
		"-v", "ON_ERROR_STOP=1",
		"-c", "set statement_timeout = '" + strconv.FormatInt(timeout.Milliseconds(), 10) + "ms'",
		"-c", "set lock_timeout = '" + strconv.Itoa(int(ChangeLockWait/time.Millisecond)) + "ms'",
		"-c", changeBlock(sql, try)}, nil, io.Discard)
	out.Ms = time.Since(start).Milliseconds()
	lost := qctx.Err() != nil
	if lost {
		end, c2 := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		_ = stopChangesIn(end, ex, name, owner, db)
		c2()
	}
	m := rowsMark.FindStringSubmatch(se)
	switch {
	case !lost && m != nil && (try == (err != nil)):
		out.Affected, _ = strconv.ParseInt(m[1], 10, 64)
	case try:
		// A try never commits: whatever ended it, its transaction is gone.
		if lost {
			out.Error = "It ran past the time allowed, so it was stopped and rolled back."
		} else {
			out.Error = strings.TrimSpace(strings.TrimSuffix(pgError(changeWords(se), err), ";")) + " It was rolled back."
		}
	case !lost && err != nil && strings.Contains(se, "ERROR:"):
		// The database refused or stopped it before its transaction ended.
		out.Error = strings.TrimSpace(strings.TrimSuffix(pgError(changeWords(se), err), ";")) + " It was rolled back, so no rows were changed."
	case !lost && err == nil:
		out.Error = "It ran and was kept, but the database did not say how many rows changed."
	case lost:
		out.Error = "It ran past the time allowed and was stopped. It is not known whether it finished first: look at the data before running it again. The snapshot taken before changes is there to go back to."
	default:
		out.Error = "The connection to the database was lost, so it is not known whether the change was kept: look at the data before running it again. The snapshot taken before changes is there to go back to."
	}
	return out
}

// changeWords keeps the database's own words from psql's output, without
// the lines that show the wrapping block.
func changeWords(stderr string) string {
	var keep []string
	for _, l := range strings.Split(stderr, "\n") {
		t := strings.TrimSpace(l)
		if strings.HasPrefix(t, "CONTEXT:") || strings.HasPrefix(t, "QUERY:") || strings.HasPrefix(t, "PL/pgSQL") ||
			strings.HasPrefix(t, "LINE ") || strings.HasPrefix(t, "^") || strings.HasPrefix(t, "SQL statement") {
			continue
		}
		keep = append(keep, l)
	}
	return strings.Join(keep, "\n")
}
