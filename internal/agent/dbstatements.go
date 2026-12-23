// Where a PostgreSQL database's time goes: its 50 statements with the most
// total time, from pg_stat_statements, about once an hour. Each statement's
// plan is looked at (EXPLAIN with a generic plan, never run) to mark the ones
// that read every row of a table over 10,000 rows. Everything here only
// reads: the plans are made inside a read-only transaction with a time
// limit, and a statement that cannot be planned is simply not marked.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// StatementsEvery is how often statement totals are read once they are on.
// While they are off, they are looked for at every read, so they appear
// within a minute of the database restarting with them on.
const StatementsEvery = time.Hour

// statementsTimeout bounds one database's statement reading.
const statementsTimeout = 30 * time.Second

// statementsState is "loaded|the schema the extension is in", loaded as t or f;
// the schema is empty when the extension was never made in this database.
const statementsState = `/* stackstead */ select current_setting('shared_preload_libraries') ~ 'pg_stat_statements',
	coalesce((select n.nspname from pg_extension e join pg_namespace n on n.oid = e.extnamespace where e.extname = 'pg_stat_statements'), '')`

// statementsSchema is where Stackstead keeps the extension: a schema of its
// own, never the app's public. An app may check that everything in its schema
// is its own, and refuse to deploy when it is not, as TemeCMS does (#2027).
const statementsSchema = "stackstead"

// statementsMake makes the extension there. statementsMove takes one an earlier
// helper left in public to the same place; what it has counted stays.
const (
	statementsMake = `/* stackstead */ create schema if not exists ` + statementsSchema + `;
/* stackstead */ create extension if not exists pg_stat_statements schema ` + statementsSchema
	statementsMove = `/* stackstead */ create schema if not exists ` + statementsSchema + `;
/* stackstead */ alter extension pg_stat_statements set schema ` + statementsSchema
)

// statementsRead lists the top 50 statements of this database as one JSON
// line. Stackstead's own reads (marked /* stackstead */) are left out. The
// DO block plans each SELECT or WITH with EXPLAIN (GENERIC_PLAN), which never
// runs it, and keeps the ids of those whose plan has a sequential scan of a
// table over 10,000 rows in a setting local to the transaction, which is
// rolled back. %[1]s is the extension's view with its schema: the search path is
// left as it is, since the planned statements find the app's tables by it.
const statementsRead = `/* stackstead */ begin read only;
/* stackstead */ set local statement_timeout = '20s';
/* stackstead */ do $$
declare r record; p jsonb; rel text; big boolean; whole text := '';
begin
  for r in select queryid, query from %[1]s
    where dbid = (select oid from pg_database where datname = current_database()) and toplevel
      and query !~ '^/\* stackstead \*/' and query ~* '^\s*(select|with)\M'
    order by total_exec_time desc limit 50 loop
    begin
      execute 'explain (generic_plan, format json) ' || r.query into p;
      for rel in select jsonb_path_query(p, 'lax $.** ? (@."Node Type" == "Seq Scan")."Relation Name"') #>> '{}' loop
        select coalesce(greatest(c.reltuples, coalesce(t.n_live_tup, 0)), 0) > 10000 into big
          from pg_class c left join pg_stat_user_tables t on t.relid = c.oid where c.oid = to_regclass(quote_ident(rel));
        if big then whole := whole || ',' || r.queryid; exit; end if;
      end loop;
    exception when others then null;
    end;
  end loop;
  perform set_config('stackstead.whole', whole || ',', true);
end $$;
/* stackstead */ select coalesce(json_agg(x), '[]') from (
  select s.queryid as "queryId", left(s.query, 2000) as query, s.calls, s.total_exec_time as "totalMs", s.rows,
         position(',' || s.queryid || ',' in current_setting('stackstead.whole')) > 0 as "wholeTable"
  from %[1]s s
  where s.dbid = (select oid from pg_database where datname = current_database()) and s.toplevel
    and s.query !~ '^/\* stackstead \*/'
  order by s.total_exec_time desc limit 50) x;
/* stackstead */ rollback;
`

// readStatements reads the statement totals, making the extension first if
// the library is loaded but the extension was never made in this database
// (a new database, or the first read after Turn on).
func readStatements(ctx context.Context, ex ContainerExec, name, user, db string, managed bool) (*proto.StatementSet, error) {
	psql := func(args ...string) []string {
		return append([]string{"psql", "-U", user, "-d", db, "-qtA", "-v", "ON_ERROR_STOP=1"}, args...)
	}
	var out bytes.Buffer
	if _, err := ex.ExecIn(ctx, name, psql("-F", "|", "-c", statementsState), nil, &out); err != nil {
		return nil, err
	}
	loaded, schema, ok := strings.Cut(strings.TrimSpace(out.String()), "|")
	if !ok {
		return nil, errors.New("unexpected answer: " + out.String())
	}
	if loaded != "t" {
		return &proto.StatementSet{On: false}, nil
	}
	// Made or moved as the superuser only in a database part Stackstead
	// manages, never in an app's own container (#1494 review).
	fix := ""
	switch {
	case schema == "" && !managed:
		return &proto.StatementSet{On: false}, nil
	case schema == "":
		fix = statementsMake
	case schema == "public" && managed:
		fix = statementsMove
	}
	if fix != "" {
		if stderr, err := ex.ExecIn(ctx, name, psql("-c", fix), nil, &bytes.Buffer{}); err != nil {
			return nil, errors.New(strings.TrimSpace(stderr + " " + err.Error()))
		}
		schema = statementsSchema
	}
	view := `"` + strings.ReplaceAll(schema, `"`, `""`) + `".pg_stat_statements`
	out.Reset()
	if stderr, err := ex.ExecIn(ctx, name, psql("-f", "-"), strings.NewReader(fmt.Sprintf(statementsRead, view)), &out); err != nil {
		return nil, errors.New(strings.TrimSpace(stderr + " " + err.Error()))
	}
	set := &proto.StatementSet{On: true, Rows: []proto.StatementRow{}}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), &set.Rows); err != nil {
		return nil, err
	}
	return set, nil
}
