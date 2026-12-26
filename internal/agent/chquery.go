// Look inside a ClickHouse database (#2467): its tables, or one question in
// SQL. As in PostgreSQL (dbquery.go), a question runs as stackstead_reader,
// which Stackstead makes in the database: it may only read, may not change a
// setting, and stops after 30 seconds or 256 MB, so a question can neither
// change anything nor take the memory the app needs. The reader has no
// password and signs in only from inside the container.
//
// Questions go over the server's own HTTP port, not clickhouse-client: the
// client would itself carry out INTO OUTFILE and write a file in the
// container, and it takes many statements at once. Over HTTP the server
// refuses both.
package agent

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// chReaderMemory is the most memory one question may use. A part's least
// limit is 1 GB, of which its server takes 80%.
const chReaderMemory = 256 << 20

// chReaderSetup makes the read-only user when it is missing and holds it to
// its limits. One row over QueryMaxRows is let through, so the answer can say
// there is more.
var chReaderSetup = "CREATE USER IF NOT EXISTS " + ReaderRole + " IDENTIFIED WITH no_password HOST LOCAL;\n" +
	"ALTER USER " + ReaderRole + " IDENTIFIED WITH no_password HOST LOCAL SETTINGS readonly = 1, max_execution_time = " +
	strconv.Itoa(int(QueryTimeout.Seconds())) + ", max_memory_usage = " + strconv.Itoa(chReaderMemory) +
	", max_threads = 2, max_result_rows = " + strconv.Itoa(QueryMaxRows+1) + ", max_block_size = " + strconv.Itoa(QueryMaxRows+1) +
	", result_overflow_mode = 'break';\n" +
	"GRANT SELECT ON *.* TO " + ReaderRole + ";\n"

// chListTables is every table people made, largest first (at most 100), with
// its columns. ClickHouse counts the rows as it writes them; a view has none.
const chListTables = `SELECT t.database AS db, t.name AS name, ifNull(t.total_bytes, 0) AS sizeBytes, ifNull(t.total_rows, 0) AS rows, c.columns AS columns
FROM system.tables AS t
LEFT JOIN (
  SELECT database, table, arrayMap(x -> CAST((x.2, x.3, x.4), 'Tuple(name String, type String, key Bool)'),
    arraySort(groupArray((position, name, type, is_in_primary_key = 1)))) AS columns
  FROM system.columns GROUP BY database, table
) AS c ON c.database = t.database AND c.table = t.name
WHERE t.database NOT IN ('system', 'INFORMATION_SCHEMA', 'information_schema') AND NOT t.is_temporary
  AND NOT startsWith(t.name, '.inner')
ORDER BY sizeBytes DESC, name LIMIT 100`

// clickHouseInside runs a look inside a ClickHouse part.
// res is the job's result so far, which fail turns into a refusal.
func (r *Reconciler) clickHouseInside(ctx context.Context, j proto.Job, res proto.JobResult, fail func(string, ...any) proto.JobResult) proto.JobResult {
	q := j.DBQuery
	if q.Mode != proto.DBQueryTables && q.Mode != proto.DBQueryRead {
		return fail("A ClickHouse database can only be read here.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	name, err := r.runningContainer(ctx, q.Database.ServiceID)
	if err != nil {
		return fail("The database is not running, so it cannot be looked inside. Start it, then try again.")
	}
	run := execIn(ex, name)
	if se, err := run(ctx, chClient(), strings.NewReader(chReaderSetup), io.Discard); err != nil {
		return fail("Could not prepare the read-only user: %s", chError(se, err))
	}
	if q.Mode == proto.DBQueryRead {
		res.DBQuery = chReadQuery(ctx, run, j.ID, q)
		return res
	}
	var out bytes.Buffer
	if words, err := chAsReader(ctx, run, "ssq-"+safeAppName.ReplaceAllString(j.ID, ""), "JSONEachRow", chListTables, &out); err != nil {
		return fail("Could not list the tables: %s", words)
	}
	tables, err := chTables(&out)
	if err != nil {
		return fail("Could not read the list of tables: %v", err)
	}
	res.DBQuery = &proto.DBQueryResult{Tables: tables}
	return res
}

// chTables reads chListTables' answer. Some versions write whole numbers
// over 32 bits as text; json.Number takes both.
func chTables(r io.Reader) ([]proto.DBTable, error) {
	out := []proto.DBTable{}
	dec := json.NewDecoder(r)
	for {
		var t struct {
			DB, Name        string
			SizeBytes, Rows json.Number
			Columns         []proto.DBColumn
		}
		if err := dec.Decode(&t); errors.Is(err, io.EOF) {
			return out, nil
		} else if err != nil {
			return nil, err
		}
		size, _ := t.SizeBytes.Int64()
		rows, _ := t.Rows.Int64()
		name := t.Name
		if t.DB != "default" {
			name = t.DB + "." + t.Name
		}
		out = append(out, proto.DBTable{Name: name, From: chIdent(t.DB) + "." + chIdent(t.Name), SizeBytes: size, Rows: rows, Columns: t.Columns})
	}
}

// chPlainName is a name ClickHouse takes without quotes.
var chPlainName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// chIdent is a name as SQL takes it, in backquotes when it needs them.
func chIdent(s string) string {
	if chPlainName.MatchString(s) {
		return s
	}
	return "`" + strings.NewReplacer(`\`, `\\`, "`", "\\`").Replace(s) + "`"
}

// chAsReader asks the server as the read-only user, named id so it can be
// found and ended, and writes the answer to w. On a refusal it gives the
// server's own words.
func chAsReader(ctx context.Context, run DBExec, id, format, sql string, w io.Writer) (string, error) {
	// The whole answer is made before any of it is sent, so a question that
	// fails half way says so rather than giving half an answer.
	addr := "http://127.0.0.1:" + strconv.Itoa(proto.ClickHouseHTTPPort) + "/?wait_end_of_query=1&query_id=" + id
	var head bytes.Buffer
	se, err := run(ctx, []string{"wget", "-qO-", "--tries=1", "--timeout=0", "--content-on-error",
		"--header", "X-ClickHouse-User: " + ReaderRole, "--header", "X-ClickHouse-Format: " + format,
		"--post-data", sql, addr}, nil, io.MultiWriter(&headWriter{buf: &head, max: 4 << 10}, w))
	if err == nil || errors.Is(err, errCapped) {
		return "", err
	}
	if s := strings.TrimSpace(head.String()); s != "" {
		return chError(s, err), err
	}
	return chError(se, err), err
}

// headWriter keeps the first max bytes and takes the rest without a word.
type headWriter struct {
	buf *bytes.Buffer
	max int
}

func (h *headWriter) Write(p []byte) (int, error) {
	if left := h.max - h.buf.Len(); left > 0 {
		h.buf.Write(p[:min(left, len(p))])
	}
	return len(p), nil
}

// chReadQuery runs one question as the reader, within the limits.
func chReadQuery(ctx context.Context, run DBExec, id string, q *proto.DBQueryJob) *proto.DBQueryResult {
	out := &proto.DBQueryResult{}
	sql := strings.TrimSpace(q.SQL)
	if sql == "" {
		out.Error = "Type a question in SQL first."
		return out
	}
	maxRows := cmpInt(q.MaxRows, QueryMaxRows)
	qid := "ssq-" + safeAppName.ReplaceAllString(id, "")
	qctx, cancel := context.WithTimeout(ctx, QueryTimeout+2*time.Second)
	defer cancel()
	capped := &capWriter{max: cmpInt(q.MaxBytes, QueryMaxBytes)}
	start := time.Now()
	words, err := chAsReader(qctx, run, qid, "JSONCompactEachRowWithNames", sql, capped)
	out.Ms = time.Since(start).Milliseconds()
	late := qctx.Err() != nil && !errors.Is(err, errCapped)
	if late || errors.Is(err, errCapped) {
		// The question may still be running in the database: end it there.
		end, c2 := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		_, _ = run(end, chClient("-q", "KILL QUERY WHERE query_id = '"+qid+"' ASYNC"), nil, io.Discard)
		c2()
	}
	switch {
	case late, err != nil && strings.Contains(words, "Timeout exceeded"):
		out.Error = "It ran for 30 seconds without an answer, so it was stopped. Nothing was changed."
		return out
	case err != nil && !errors.Is(err, errCapped):
		out.Error = words
		return out
	}
	out.Truncated = capped.over
	data := capped.buf.Bytes()
	if capped.over {
		// Keep whole lines only.
		data = data[:bytes.LastIndexByte(data, '\n')+1]
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	sc.Buffer(nil, len(data)+1)
	for sc.Scan() {
		var rec []json.RawMessage
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			out.Columns, out.Rows, out.RowCount = nil, nil, 0
			out.Error = "The answer could not be read as a table. Leave FORMAT out of the question."
			return out
		}
		row := make([]*string, len(rec))
		for i, v := range rec {
			row[i] = chCell(v)
		}
		if out.Columns == nil {
			out.Columns = make([]string, len(row))
			for i, c := range row {
				if c != nil {
					out.Columns[i] = *c
				}
			}
			continue
		}
		if len(out.Rows) == maxRows {
			out.Truncated = true
			break
		}
		out.Rows = append(out.Rows, row)
	}
	out.RowCount = len(out.Rows)
	return out
}

// chCell is one value as it is shown: text without its quotes, a list or a
// number as ClickHouse writes it, nil for NULL.
func chCell(v json.RawMessage) *string {
	s := string(v)
	if s == "null" {
		return nil
	}
	if strings.HasPrefix(s, `"`) {
		var t string
		if json.Unmarshal(v, &t) == nil {
			s = t
		}
	}
	return &s
}
