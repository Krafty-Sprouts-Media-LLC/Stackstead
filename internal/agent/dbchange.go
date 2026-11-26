// An owner's change to a database (Phase 9 database tools, design 5.3): one
// statement, run as the database's owner user, tried first inside a
// transaction that is always rolled back, then run for real. The statement
// goes inside a PL/pgSQL EXECUTE, which runs exactly what it is given and
// refuses COMMIT and ROLLBACK, so a try cannot keep what it did. The row
// count comes back in the error that ends the try (and rolls it back), or in
// a notice after the real run. psql's own backslash commands are refused, as
// for questions: psql -c never reads them inside a statement, only at its
// start.
package agent

import (
	"context"
	"crypto/rand"
	"encoding/hex"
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

// changeQuery tries (rolled back) or runs one change as the owner user.
func changeQuery(ctx context.Context, ex ContainerExec, name, owner, db, id, sql string, try bool) *proto.DBQueryResult {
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
	app := "ssc-" + safeAppName.ReplaceAllString(id, "")
	qctx, cancel := context.WithTimeout(ctx, ChangeTimeout+5*time.Second)
	defer cancel()
	start := time.Now()
	se, err := ex.ExecIn(qctx, name, []string{"psql", "-X", "-q", "-d", "dbname=" + db + " user=" + owner + " application_name=" + app,
		"-v", "ON_ERROR_STOP=1",
		"-c", "set statement_timeout = '" + strconv.Itoa(int(ChangeTimeout/time.Millisecond)) + "ms'",
		"-c", "set lock_timeout = '" + strconv.Itoa(int(ChangeLockWait/time.Millisecond)) + "ms'",
		"-c", changeBlock(sql, try)}, nil, io.Discard)
	out.Ms = time.Since(start).Milliseconds()
	if qctx.Err() != nil {
		end, c2 := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		_, _ = ex.ExecIn(end, name, []string{"psql", "-X", "-q", "-U", owner, "-d", db, "-c",
			"/* stackstead */ select pg_terminate_backend(pid) from pg_stat_activity where application_name = '" + app + "'"}, nil, io.Discard)
		c2()
		out.Error = "It ran for over two minutes, so it was stopped and rolled back. Nothing was changed."
		return out
	}
	m := rowsMark.FindStringSubmatch(se)
	switch {
	case m != nil && (try == (err != nil)):
		out.Affected, _ = strconv.ParseInt(m[1], 10, 64)
	case err != nil:
		out.Error = strings.TrimSpace(strings.TrimSuffix(pgError(changeWords(se), err), ";"))
		if try {
			out.Error += " Nothing was changed."
		} else {
			out.Error += " It was rolled back, so nothing was changed."
		}
	default:
		out.Error = "The database did not say how many rows changed."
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
