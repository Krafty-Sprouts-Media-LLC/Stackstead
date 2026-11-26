// What a major version upgrade compares (Phase 9 database tools, design
// 5.5): run as stackstead_reader, read-only, with a longer limit than a
// question has, because it counts every table. It answers counts and
// fingerprints only, never a row, and the SQL is fixed here: nothing a
// person typed runs.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// CheckTimeout bounds one check: a database's every table counted.
const CheckTimeout = time.Hour

// checkHashMax is the most rows a table may have and still be fingerprinted.
const checkHashMax = "1000000"

// checkSQL is every ordinary table (with its schema), its columns and their
// types, its indexes, its exact rows, and an MD5 over its rows' text: each
// row's MD5, sorted bytewise (collations can differ between images), joined
// and hashed again, so the memory it takes is 32 bytes a row. Floating-point
// columns print differently between some versions, so those tables are only
// counted.
const checkSQL = `/* stackstead */ with t as (
  select c.oid, n.nspname as s, c.relname as r
  from pg_class c join pg_namespace n on n.oid = c.relnamespace
  where c.relkind = 'r' and n.nspname not in ('pg_catalog', 'information_schema') and n.nspname !~ '^pg_(toast|temp)'
), x as (
  select t.s, t.r,
    (select coalesce(string_agg(a.attname || ' ' || format_type(a.atttypid, a.atttypmod), ', ' order by a.attnum), '')
       from pg_attribute a where a.attrelid = t.oid and a.attnum > 0 and not a.attisdropped) as cols,
    (select count(*) from pg_index i where i.indrelid = t.oid) as idx,
    exists (select 1 from pg_attribute a where a.attrelid = t.oid and a.attnum > 0 and not a.attisdropped
       and a.atttypid in ('float4'::regtype, 'float8'::regtype)) as floaty,
    (xpath('/row/n/text()', query_to_xml(format('select count(*) as n from only %I.%I', t.s, t.r), false, true, '')))[1]::text::bigint as n
  from t
)
select json_build_object(
  'tables', coalesce((select json_agg(json_build_object(
      'name', case when s = 'public' then r else s || '.' || r end, 'columns', cols, 'indexes', idx, 'rows', n,
      'hash', case when not floaty and n <= ` + checkHashMax + ` then (xpath('/row/h/text()', query_to_xml(format(
        'select md5(coalesce(string_agg(m, '''' order by m collate "C"), '''')) as h from (select md5(z::text) as m from only %I.%I z) y', s, r),
        false, true, '')))[1]::text end)
    order by s collate "C", r collate "C") from x), '[]'),
  'sequences', coalesce((select json_agg(json_build_object(
      'name', case when schemaname = 'public' then sequencename else schemaname || '.' || sequencename end, 'last', last_value)
    order by schemaname collate "C", sequencename collate "C") from pg_sequences
    where schemaname not in ('pg_catalog', 'information_schema')), '[]'),
  'views', (select count(*) from pg_views where schemaname not in ('pg_catalog', 'information_schema'))
)`

// checkDatabase runs checkSQL as the reader and reads its answer.
func checkDatabase(ctx context.Context, ex ContainerExec, name, db, id string) (*proto.DBCheck, error) {
	cctx, cancel := context.WithTimeout(ctx, CheckTimeout)
	defer cancel()
	app := "ssc-" + safeAppName.ReplaceAllString(id, "")
	var out bytes.Buffer
	se, err := ex.ExecIn(cctx, name, []string{"psql", "-X", "-q", "-tA", "-d", "dbname=" + db + " user=" + ReaderRole + " application_name=" + app,
		"-v", "ON_ERROR_STOP=1", "-c", "set statement_timeout = '1h'", "-c", checkSQL}, nil, &out)
	if cctx.Err() != nil {
		return nil, errors.New("it ran for an hour without an answer, so it was stopped")
	}
	if err != nil {
		return nil, errors.New(pgError(se, err))
	}
	c := &proto.DBCheck{}
	if err := json.Unmarshal(bytes.TrimSpace(out.Bytes()), c); err != nil {
		return nil, errors.New("its answer could not be read: " + strings.TrimSpace(err.Error()))
	}
	return c, nil
}
