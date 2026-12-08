package agent

// Database changes for MariaDB and MySQL (decision 0020 section 3): an
// owner's change to rows, tried first in a transaction that is rolled back
// (how many rows it would change), then run for real, as the
// stackstead_changer user. Two things differ from PostgreSQL, both because
// MySQL commits a schema change on its own and a non-InnoDB table cannot
// roll back:
//   - only one INSERT, UPDATE, DELETE or REPLACE runs here: schema
//     statements, several statements and comments (which MySQL can run as
//     code, /*! ... */) are refused before anything reaches the server;
//   - a database with a table that is not InnoDB is refused, naming it.
// The changer may SELECT, INSERT, UPDATE and DELETE in the app's databases
// and nothing else, and signs in only from inside the container.

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mysqlChangerHost is where the changer may sign in from: the client inside
// the container, over TCP as mysqlRoot does.
const mysqlChangerHost = "127.0.0.1"

// mysqlChangerFile holds the changer's password while a change runs.
const mysqlChangerFile = "/tmp/stackstead-changer.cnf"

// mysqlRowsMark carries the rows a change touched, from the client's output.
const mysqlRowsMark = "stackstead-rows:"

var mysqlRowsRe = regexp.MustCompile(mysqlRowsMark + `(-?\d+)`)

// mysqlChangeMode is the session's sql_mode for a change: the server's own,
// without the modes that read quotes otherwise than mysqlChangeGate does.
// ANSI_QUOTES (alone or inside ANSI) makes "..." a name, so a backslash in it
// does not escape; NO_BACKSLASH_ESCAPES ends a string at \'. Either would let
// a statement the gate saw as one run as several (#96 review).
const mysqlChangeMode = "REPLACE(REPLACE(REPLACE(@@sql_mode, 'ANSI_QUOTES', ''), 'NO_BACKSLASH_ESCAPES', ''), 'ANSI', '')"

// mysqlModeRead says whether the session reads quotes as the gate does once
// mysqlChangeMode is set: it is checked before any change runs.
func mysqlModeRead(ctx context.Context, run DBExec, engine string) error {
	rows, err := mysqlQuery(ctx, run, engine, "SET SESSION sql_mode = "+mysqlChangeMode+"; SELECT @@SESSION.sql_mode")
	if err != nil {
		return err
	}
	mode := ""
	if len(rows) == 1 && len(rows[0]) == 1 {
		mode = rows[0][0]
	}
	for _, m := range strings.Split(mode, ",") {
		if m == "ANSI" || m == "ANSI_QUOTES" || m == "NO_BACKSLASH_ESCAPES" {
			return fmt.Errorf("the server's sql_mode keeps %s, which reads quotes differently", m)
		}
	}
	return nil
}

// mysqlPlainName is a database name the changer may be granted.
var mysqlPlainName = regexp.MustCompile(`^[A-Za-z0-9_$-]{1,64}$`)

// mysqlChangeVerbs are the statements Database changes runs.
var mysqlChangeVerbs = []string{"INSERT", "UPDATE", "DELETE", "REPLACE"}

// mysqlChangeGate checks a statement before anything runs. It gives the
// statement without a trailing ";", or the reason it is refused.
func mysqlChangeGate(sql string) (string, string) {
	s := strings.TrimSpace(sql)
	if s == "" {
		return "", "Type a statement in SQL first."
	}
	if i := mysqlOutsideQuotes(s); i != "" {
		return "", i
	}
	one, why := mysqlOneLine(s)
	if why != "" {
		return "", why
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(one), ";"))
	first := strings.ToUpper(leadingWord(s))
	if first == "" {
		first = "it"
	}
	for _, v := range mysqlChangeVerbs {
		if first == v {
			return s, ""
		}
	}
	return "", "Only INSERT, UPDATE, DELETE or REPLACE runs in Database changes: MySQL and MariaDB commit a schema change on their own, so it could not be tried first. Use the terminal for " + first + "."
}

// mysqlOneLine puts a statement on one line. The client reads a line that
// starts with a word of its own (system, source) as its own command, not
// SQL, and a backslash outside quotes too (\! runs a shell): a line break
// outside quotes becomes a space, one inside a string is refused, and so is
// a backslash outside quotes. The client also runs with --binary-mode.
func mysqlOneLine(s string) (string, string) {
	r := []rune(s)
	var quote rune
	for i := 0; i < len(r); i++ {
		c := r[i]
		switch {
		case quote != 0 && c == '\\' && quote != '`':
			i++ // an escaped character inside a string
		case quote != 0 && c == quote && i+1 < len(r) && r[i+1] == quote:
			i++ // a doubled quote
		case quote != 0 && c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"' || c == '`'):
			quote = c
		case c == '\n' || c == '\r':
			if quote != 0 {
				return "", `A string here cannot run over several lines: write its line break as \n.`
			}
			r[i] = ' '
		case quote == 0 && c == '\\':
			return "", "A backslash outside quotes is the client's own command, not SQL, so it is not run here."
		}
	}
	return string(r), ""
}

// leadingWord is the letters a statement starts with.
func leadingWord(s string) string {
	for i, r := range s {
		if !unicode.IsLetter(r) {
			return s[:i]
		}
	}
	return s
}

// mysqlOutsideQuotes walks a statement and says why it is refused: a ";"
// before its end, or a comment, outside quotes and backquotes. "" is fine.
func mysqlOutsideQuotes(s string) string {
	r := []rune(s)
	var quote rune
	for i := 0; i < len(r); i++ {
		c := r[i]
		if quote != 0 {
			switch {
			case c == '\\' && quote != '`':
				i++ // an escaped character inside a string
			case c == quote && i+1 < len(r) && r[i+1] == quote:
				i++ // a doubled quote
			case c == quote:
				quote = 0
			}
			continue
		}
		switch {
		case c == '\'' || c == '"' || c == '`':
			quote = c
		case c == ';':
			if strings.TrimSpace(string(r[i+1:])) != "" {
				return "Run one statement at a time: each is tried, then run, on its own."
			}
		case c == '#', c == '/' && i+1 < len(r) && r[i+1] == '*', c == '-' && i+1 < len(r) && r[i+1] == '-':
			return "Take the comment out: MySQL and MariaDB can run a comment as code, so changes here have none."
		}
	}
	if quote != 0 {
		return "A quote is not closed."
	}
	return ""
}

// mysqlNotInnoDB names the tables in the app's databases that are not
// InnoDB: a change to them cannot be rolled back, so it could not be tried.
func mysqlNotInnoDB(ctx context.Context, run DBExec, engine string) ([]string, error) {
	rows, err := mysqlQuery(ctx, run, engine, "SELECT TABLE_SCHEMA, TABLE_NAME, ENGINE FROM information_schema.TABLES WHERE TABLE_TYPE = 'BASE TABLE' AND TABLE_SCHEMA NOT IN "+
		mysqlSystemSQL()+" AND (ENGINE IS NULL OR ENGINE <> 'InnoDB') ORDER BY TABLE_SCHEMA, TABLE_NAME")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, x := range rows {
		if len(x) == 3 {
			out = append(out, x[0]+"."+x[1]+" ("+x[2]+")")
		}
	}
	return out, nil
}

// mysqlAppDatabases are the databases a change may touch: every one but the
// server's own.
func mysqlAppDatabases(ctx context.Context, run DBExec, engine string) ([]string, error) {
	rows, err := mysqlQuery(ctx, run, engine, "SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME NOT IN "+mysqlSystemSQL()+" ORDER BY 1")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, x := range rows {
		if len(x) == 1 {
			out = append(out, x[0])
		}
	}
	return out, nil
}

// prepareMySQLChanger makes the changer with a new password and its grants,
// as root, and writes the password where only the client reads it.
func prepareMySQLChanger(ctx context.Context, run DBExec, engine string, dbs []string) error {
	pw := make([]byte, 24)
	if _, err := rand.Read(pw); err != nil {
		return err
	}
	pass := hex.EncodeToString(pw)
	user := "'" + ChangerRole + "'@'" + mysqlChangerHost + "'"
	var sql strings.Builder
	fmt.Fprintf(&sql, "CREATE USER IF NOT EXISTS %s IDENTIFIED BY '%s';\nALTER USER %s IDENTIFIED BY '%s';\n", user, pass, user, pass)
	// Whatever it was given before goes: only the app's databases, only rows.
	fmt.Fprintf(&sql, "REVOKE ALL PRIVILEGES, GRANT OPTION FROM %s;\n", user)
	for _, db := range dbs {
		// Only a plain name goes into root's GRANT: any other is left out,
		// so the changer cannot reach it.
		if !mysqlPlainName.MatchString(db) {
			continue
		}
		fmt.Fprintf(&sql, "GRANT SELECT, INSERT, UPDATE, DELETE ON %s.* TO %s;\n", mysqlGrantName(db), user)
	}
	if se, err := run(ctx, mysqlRoot(engine), strings.NewReader(sql.String()), io.Discard); err != nil {
		return errors.New(mysqlError(se, err))
	}
	cnf := "[client]\nuser=" + ChangerRole + "\npassword=" + pass + "\n"
	if se, err := run(ctx, []string{"sh", "-c", "umask 077 && cat > " + mysqlChangerFile}, strings.NewReader(cnf), io.Discard); err != nil {
		return fmt.Errorf("could not write its password: %s", strings.TrimSpace(se+" "+err.Error()))
	}
	return nil
}

// mysqlChangeSQL is what the client runs: the limits, the statement in a
// transaction, the rows it touched, then ROLLBACK for a try or COMMIT. The
// client stops at the first error, so a failed statement never reaches the
// COMMIT, and its transaction ends with the connection.
func mysqlChangeSQL(engine, stmt string, try bool, timeout time.Duration) string {
	var b strings.Builder
	fmt.Fprintf(&b, "SET SESSION innodb_lock_wait_timeout = %d;\n", int(ChangeLockWait/time.Second))
	if engine == proto.EngineMariaDB {
		fmt.Fprintf(&b, "SET SESSION max_statement_time = %d;\n", int(timeout/time.Second))
	}
	// Backslash escapes on, as mysqlChangeGate reads quotes: a server set to
	// NO_BACKSLASH_ESCAPES would end a string where the gate does not.
	b.WriteString("SET SESSION sql_mode = " + mysqlChangeMode + ";\n")
	b.WriteString("START TRANSACTION;\n")
	b.WriteString(stmt + ";\n")
	b.WriteString("SELECT CONCAT('" + mysqlRowsMark + "', ROW_COUNT());\n")
	if try {
		b.WriteString("ROLLBACK;\n")
	} else {
		b.WriteString("COMMIT;\n")
	}
	return b.String()
}

// mysqlChangeQuery tries or runs one change in a MariaDB or MySQL part.
func mysqlChangeQuery(ctx context.Context, ex ContainerExec, name, engine, sql string, try bool, timeout time.Duration) *proto.DBQueryResult {
	out := &proto.DBQueryResult{}
	stmt, why := mysqlChangeGate(sql)
	if why != "" {
		out.Error = why
		return out
	}
	if timeout < time.Second {
		out.Error = "The time allowed for changes is over. Nothing was run."
		return out
	}
	run := execIn(ex, name)
	if err := mysqlModeRead(ctx, run, engine); err != nil {
		out.Error = "Could not set how quotes are read, so nothing was run: " + err.Error()
		return out
	}
	bad, err := mysqlNotInnoDB(ctx, run, engine)
	if err != nil {
		out.Error = "Could not read the tables' engines, so nothing was run: " + err.Error()
		return out
	}
	if len(bad) > 0 {
		out.Error = "Database changes run only where every table is InnoDB, so a change can be tried and rolled back. Not InnoDB: " + strings.Join(bad, ", ") + ". Nothing was run."
		return out
	}
	dbs, err := mysqlAppDatabases(ctx, run, engine)
	if err != nil {
		out.Error = "Could not read the databases, so nothing was run: " + err.Error()
		return out
	}
	if err := prepareMySQLChanger(ctx, run, engine, dbs); err != nil {
		out.Error = "Could not prepare the user changes run as, so nothing was run: " + err.Error()
		return out
	}
	defer func() {
		end, c := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		_, _ = run(end, []string{"rm", "-f", mysqlChangerFile}, nil, io.Discard)
		c()
	}()
	qctx, cancel := context.WithTimeout(ctx, timeout+5*time.Second)
	defer cancel()
	client := []string{proto.MySQLClient(engine), "--defaults-extra-file=" + mysqlChangerFile, "--protocol=TCP",
		"-h", "127.0.0.1", "-P", strconv.Itoa(proto.MySQLPort), "--binary-mode", "-N", "-B"}
	if len(dbs) > 0 {
		client = append(client, dbs[0])
	}
	var stdout bytes.Buffer
	start := time.Now()
	se, err := run(qctx, client, strings.NewReader(mysqlChangeSQL(engine, stmt, try, timeout)), &stdout)
	out.Ms = time.Since(start).Milliseconds()
	lost := qctx.Err() != nil
	if lost {
		end, c := context.WithTimeout(context.WithoutCancel(ctx), 10*time.Second)
		_ = stopMySQLChanges(end, run, engine)
		c()
	}
	// The last mark is the client's own: a value a statement returns
	// (MariaDB's RETURNING) could carry the same words earlier.
	var m []string
	if all := mysqlRowsRe.FindAllStringSubmatch(stdout.String(), -1); len(all) > 0 {
		m = all[len(all)-1]
	}
	switch {
	case !lost && err == nil && m != nil:
		out.Affected, _ = strconv.ParseInt(m[1], 10, 64)
	case try && lost:
		out.Error = "It ran past the time allowed, so it was stopped and rolled back."
	case try:
		out.Error = strings.TrimSuffix(mysqlError(se, err), ".") + ". It was rolled back."
	case !lost && err != nil && m == nil:
		// The server refused it or stopped it before the COMMIT.
		out.Error = strings.TrimSuffix(mysqlError(se, err), ".") + ". It was rolled back, so no rows were changed."
	case lost:
		out.Error = "It ran past the time allowed and was stopped. It is not known whether it finished first: look at the data before running it again. The backup taken before changes is there to go back to."
	default:
		out.Error = "The connection to the database was lost, so it is not known whether the change was kept: look at the data before running it again. The backup taken before changes is there to go back to."
	}
	return out
}

// stopMySQLChanges ends every connection of the changer still open.
func stopMySQLChanges(ctx context.Context, run DBExec, engine string) error {
	rows, err := mysqlQuery(ctx, run, engine, "SELECT ID FROM information_schema.PROCESSLIST WHERE USER = '"+ChangerRole+"'")
	if err != nil {
		return err
	}
	for _, x := range rows {
		if len(x) == 1 {
			if _, err := strconv.ParseInt(x[0], 10, 64); err == nil {
				_, _ = mysqlQuery(ctx, run, engine, "KILL "+x[0])
			}
		}
	}
	return nil
}
