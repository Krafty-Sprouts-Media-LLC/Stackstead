// Look inside a database (Phase 9 database tools, design 5.3): list a
// PostgreSQL database's tables, or run one question in SQL. Questions run as
// stackstead_reader, a role Stackstead makes in the database with
// pg_read_all_data and nothing else, whose sessions are read-only and stop
// after 30 seconds. So a question that tries to change anything is refused
// by the database itself, not by reading the text. The helper also ends the
// question's session from outside if it runs past the limit or past the
// size cap, and refuses psql's own backslash commands, which would run on the
// container. The answer goes back to the person who asked and nowhere else.
package agent

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ReaderRole is the read-only role questions run as.
const ReaderRole = "stackstead_reader"

// Limits of a question (design 5.3).
const (
	QueryTimeout  = 30 * time.Second
	QueryMaxRows  = 1000
	QueryMaxBytes = 5 << 20
)

// nullMark stands for NULL in psql's CSV, where an empty field could also be
// an empty string.
const nullMark = "␀"

// readerSetup makes the read-only role when it is missing and holds it to
// its limits. The role signs in only over the container's own socket (the
// image trusts local connections); it has no password, so it cannot sign in
// over the network.
const readerSetup = `/* stackstead */ do $$ begin
  if not exists (select 1 from pg_roles where rolname = '` + ReaderRole + `') then
    create role ` + ReaderRole + ` login;
  end if;
end $$;
/* stackstead */ grant pg_read_all_data to ` + ReaderRole + `;
/* stackstead */ alter role ` + ReaderRole + ` set default_transaction_read_only = on;
/* stackstead */ alter role ` + ReaderRole + ` set statement_timeout = '30s';
/* stackstead */ alter role ` + ReaderRole + ` set idle_in_transaction_session_timeout = '30s';
`

// listTables is every table, largest first (at most 100), with its columns,
// an exact count under a million rows and PostgreSQL's estimate above.
const listTables = `/* stackstead */ select coalesce(json_agg(x order by x."sizeBytes" desc), '[]') from (
  select case when t.nspname = 'public' then t.relname else t.nspname || '.' || t.relname end as name,
         t.size as "sizeBytes",
         case when t.reltuples >= 1000000 then t.reltuples::bigint
              else (xpath('/row/c/text()', query_to_xml(format('select count(*) as c from %I.%I', t.nspname, t.relname), false, true, '')))[1]::text::bigint end as rows,
         t.reltuples >= 1000000 as estimated,
         format('%I.%I', t.nspname, t.relname) as "from",
         (select json_agg(json_build_object('name', a.attname, 'type', format_type(a.atttypid, a.atttypmod),
                   'key', coalesce(a.attnum = any(k.indkey), false)) order by a.attnum)
          from pg_attribute a left join pg_index k on k.indrelid = a.attrelid and k.indisprimary
          where a.attrelid = t.oid and a.attnum > 0 and not a.attisdropped) as columns
  from (select c.oid, n.nspname, c.relname, c.reltuples, pg_total_relation_size(c.oid) as size
        from pg_class c join pg_namespace n on n.oid = c.relnamespace
        where c.relkind in ('r', 'p') and not c.relispartition
          and n.nspname not in ('pg_catalog', 'information_schema') and n.nspname !~ '^pg_toast'
        order by size desc limit 100) t) x`

// safeAppName keeps a job id to what a connection string takes as it is.
var safeAppName = regexp.MustCompile(`[^A-Za-z0-9-]`)

// dbQuery runs a JobDBQuery.
func (r *Reconciler) dbQuery(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	q := j.DBQuery
	if q != nil && q.Mode == proto.DBQueryCheck && proto.MySQLLike(q.Database.Engine) {
		ex, ok := r.Driver.(ContainerExec)
		if !ok {
			return fail("This helper cannot reach into containers.")
		}
		name, err := r.runningContainer(ctx, q.Database.ServiceID)
		if err != nil {
			return fail("The database is not running, so it cannot be checked. Start it, then try again.")
		}
		c, err := mysqlDBCheck(ctx, execIn(ex, name), q.Database.Engine)
		if err != nil {
			return fail("Could not check the database: %v", err)
		}
		res.DBQuery = &proto.DBQueryResult{Check: c}
		return res
	}
	if q != nil && proto.MySQLLike(q.Database.Engine) && (q.Mode == proto.DBQueryTry || q.Mode == proto.DBQueryRun || q.Mode == proto.DBQueryStop) {
		// Database changes in MariaDB and MySQL (decision 0020 section 3).
		ex, ok := r.Driver.(ContainerExec)
		if !ok {
			return fail("This helper cannot reach into containers.")
		}
		name, err := r.runningContainer(ctx, q.Database.ServiceID)
		if err != nil {
			return fail("The database is not running, so nothing was run. Start it, then try again.")
		}
		if q.Mode == proto.DBQueryStop {
			if err := stopMySQLChanges(ctx, execIn(ex, name), q.Database.Engine); err != nil {
				return fail("Could not stop the changes running: %v", err)
			}
			res.DBQuery = &proto.DBQueryResult{}
			return res
		}
		if app, to, held := r.underLease(q.Database.ServiceID); held {
			res.DBQuery = &proto.DBQueryResult{Error: app + " is moving to " + to + ". Database changes open again when the move ends."}
			return res
		}
		res.DBQuery = mysqlChangeQuery(ctx, ex, name, q.Database.Engine, q.SQL, q.Mode == proto.DBQueryTry, changeTimeout(q.TimeoutMs))
		return res
	}
	if q != nil && q.Database.Engine == proto.EngineClickHouse {
		return r.clickHouseInside(ctx, j, res, fail)
	}
	if q == nil || q.Database.Engine != "postgres" {
		return fail("Only a PostgreSQL or ClickHouse database can be looked inside.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	name, err := r.runningContainer(ctx, q.Database.ServiceID)
	if err != nil {
		return fail("The database is not running, so it cannot be looked inside. Start it, then try again.")
	}
	owner, db := q.Database.PGUser(), q.Database.PGName()
	if q.Mode == proto.DBQueryMoment {
		m, err := nameMoment(ctx, ex, name, owner, db, q.Point)
		if err != nil {
			return fail("Could not name the moment: %v", err)
		}
		res.DBQuery = &proto.DBQueryResult{Moment: m}
		return res
	}
	if q.Mode == proto.DBQueryAbout {
		v, err := aboutServer(ctx, ex, name, owner, db)
		if err != nil {
			return fail("Could not read the database's version: %v", err)
		}
		res.DBQuery = &proto.DBQueryResult{Version: v}
		return res
	}
	if err := prepareReader(ctx, ex, name, owner, db); err != nil {
		return fail("Could not prepare the read-only user: %v", err)
	}
	switch q.Mode {
	case proto.DBQueryTables:
		var out bytes.Buffer
		if se, err := r.asReader(ctx, ex, name, db, "ssq-"+j.ID, listTables, false, &out); err != nil {
			return fail("Could not list the tables: %s", pgError(se, err))
		}
		res.DBQuery = &proto.DBQueryResult{Tables: []proto.DBTable{}}
		if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &res.DBQuery.Tables); err != nil {
			return fail("Could not read the list of tables: %v", err)
		}
		return res
	case proto.DBQueryRead:
		res.DBQuery = r.readQuery(ctx, ex, name, owner, db, j.ID, q)
		return res
	case proto.DBQueryTry, proto.DBQueryRun:
		// Preparing the changer gives it pg_write_all_data again, which a
		// move's quiet time took away.
		if app, to, held := r.underLease(q.Database.ServiceID); held {
			res.DBQuery = &proto.DBQueryResult{Error: app + " is moving to " + to + ". Database changes open again when the move ends."}
			return res
		}
		res.DBQuery = changeQuery(ctx, ex, name, owner, db, j.ID, q.SQL, q.Mode == proto.DBQueryTry, changeTimeout(q.TimeoutMs))
		return res
	case proto.DBQueryCheck:
		c, err := checkDatabase(ctx, ex, name, db, j.ID)
		if err != nil {
			return fail("Could not check the database: %v", err)
		}
		// A part's other databases are checked too (#733), their tables and
		// sequences named database/name.
		for _, other := range q.Database.Also {
			if !userNameRe.MatchString(other) {
				return fail("The part names a database Stackstead does not make: %q.", other)
			}
			o, err := checkDatabase(ctx, ex, name, other, j.ID)
			if err != nil {
				return fail("Could not check the database %s: %v", other, err)
			}
			for _, t := range o.Tables {
				t.Name = other + "/" + t.Name
				c.Tables = append(c.Tables, t)
			}
			for _, x := range o.Sequences {
				x.Name = other + "/" + x.Name
				c.Sequences = append(c.Sequences, x)
			}
			c.Views += o.Views
		}
		res.DBQuery = &proto.DBQueryResult{Check: c}
		return res
	case proto.DBQueryStop:
		if err := stopChangesIn(ctx, ex, name, owner, db); err != nil {
			return fail("Could not stop the changes running: %v", err)
		}
		res.DBQuery = &proto.DBQueryResult{}
		return res
	}
	return fail("Unknown look inside: %q.", q.Mode)
}

// prepareReader makes the read-only role and its limits, as the owner.
func prepareReader(ctx context.Context, ex ContainerExec, name, owner, db string) error {
	if se, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-U", owner, "-d", db, "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(readerSetup), io.Discard); err != nil {
		return errors.New(pgError(se, err))
	}
	return nil
}

// readQuery runs one question as the reader, within the limits.
func (r *Reconciler) readQuery(ctx context.Context, ex ContainerExec, name, owner, db, id string, q *proto.DBQueryJob) *proto.DBQueryResult {
	out := &proto.DBQueryResult{}
	sql := strings.TrimSpace(q.SQL)
	if sql == "" {
		out.Error = "Type a question in SQL first."
		return out
	}
	if strings.HasPrefix(sql, `\`) {
		// psql would run it as its own command (\! runs a shell).
		out.Error = "Only SQL runs here. psql's own commands, which start with a backslash, do not."
		return out
	}
	maxRows, maxBytes := cmpInt(q.MaxRows, QueryMaxRows), cmpInt(q.MaxBytes, QueryMaxBytes)
	app := "ssq-" + safeAppName.ReplaceAllString(id, "")
	qctx, cancel := context.WithTimeout(ctx, QueryTimeout+2*time.Second)
	defer cancel()
	capped := &capWriter{max: maxBytes}
	start := time.Now()
	se, err := r.asReader(qctx, ex, name, db, app, sql, true, capped)
	out.Ms = time.Since(start).Milliseconds()
	stopped := errors.Is(err, errCapped) || qctx.Err() != nil
	if stopped {
		// The question may still be running in the database: end it there.
		end, c2 := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		_, _ = ex.ExecIn(end, name, []string{"psql", "-X", "-q", "-U", owner, "-d", db, "-c",
			"/* stackstead */ select pg_terminate_backend(pid) from pg_stat_activity where application_name = '" + app + "'"}, nil, io.Discard)
		c2()
	}
	switch {
	case qctx.Err() != nil && !errors.Is(err, errCapped):
		out.Error = "It ran for 30 seconds without an answer, so it was stopped. Nothing was changed."
		return out
	case err != nil && !errors.Is(err, errCapped):
		out.Error = pgError(se, err)
		return out
	}
	out.Truncated = capped.over
	data := capped.buf.Bytes()
	if capped.over {
		// Keep whole lines only.
		if i := bytes.LastIndexByte(data, '\n'); i >= 0 {
			data = data[:i+1]
		}
	}
	cr := csv.NewReader(bytes.NewReader(data))
	cr.FieldsPerRecord = -1
	var recs [][]string
	for {
		rec, perr := cr.Read()
		if perr != nil {
			if !errors.Is(perr, io.EOF) && len(recs) == 0 {
				out.Error = "The answer could not be read: " + perr.Error()
				return out
			}
			break // the end, or a row cut at the size cap
		}
		recs = append(recs, rec)
	}
	if len(recs) == 0 {
		return out // a statement without rows, such as SHOW in some forms
	}
	out.Columns = recs[0]
	for _, rec := range recs[1:] {
		if len(out.Rows) == maxRows {
			out.Truncated = true
			break
		}
		row := make([]*string, len(rec))
		for i := range rec {
			if rec[i] != nullMark {
				v := rec[i]
				row[i] = &v
			}
		}
		out.Rows = append(out.Rows, row)
	}
	out.RowCount = len(out.Rows)
	return out
}

// asReader runs sql through psql as the read-only role, named app so it can
// be found and ended. csvOut asks for CSV with a header and nullMark.
func (r *Reconciler) asReader(ctx context.Context, ex ContainerExec, name, db, app, sql string, csvOut bool, w io.Writer) (string, error) {
	args := []string{"psql", "-X", "-q", "-d", "dbname=" + db + " user=" + ReaderRole + " application_name=" + app, "-v", "ON_ERROR_STOP=1"}
	if csvOut {
		args = append(args, "--csv", "-P", "null="+nullMark)
	} else {
		args = append(args, "-tA")
	}
	return ex.ExecIn(ctx, name, append(args, "-c", sql), nil, w)
}

// errCapped stops the answer at its size cap.
var errCapped = errors.New("the answer is over its size cap")

// capWriter keeps at most max bytes, then refuses more.
type capWriter struct {
	buf  bytes.Buffer
	max  int
	over bool
}

func (c *capWriter) Write(p []byte) (int, error) {
	if left := c.max - c.buf.Len(); len(p) > left {
		c.buf.Write(p[:max(left, 0)])
		c.over = true
		return 0, errCapped
	}
	return c.buf.Write(p)
}

// pgError is the database's own words from psql's error output.
func pgError(stderr string, err error) string {
	lines := []string{}
	for _, l := range strings.Split(strings.TrimSpace(stderr), "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		if i := strings.Index(l, "ERROR:"); i >= 0 {
			l = strings.TrimSpace(l[i+len("ERROR:"):])
		} else if strings.HasPrefix(l, "psql:") {
			l = strings.TrimSpace(strings.TrimPrefix(l, "psql:"))
		}
		lines = append(lines, l)
	}
	if len(lines) == 0 {
		return err.Error()
	}
	return strings.Join(lines, " ")
}

func cmpInt(v, def int) int {
	if v > 0 && v < def {
		return v
	}
	return def
}
