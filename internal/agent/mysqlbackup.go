// A MariaDB or MySQL part's backup and restore (#96, decision 0020 section
// 2). The backup is one dump of every database but the server's own,
// streamed from the running part into restic as database.sql, taken in one
// transaction with no global lock, and counted as it streams: the counts
// come from the backup itself, so writes during the dump never make them
// disagree. A restore loads it into a fresh copy as root, makes the apps'
// users again (a dump holds none), and reads every table end to end.
package agent

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mysqlDumpFile is a MariaDB or MySQL backup's file in its restore point.
const mysqlDumpFile = "database.sql"

// mysqlNoDatabases is the whole dump of a part with no database of its own
// yet: a restore of it loads nothing, and works.
const mysqlNoDatabases = "-- Stackstead: this part had no databases of its own.\n-- Dump completed\n"

// mysqlSystemSQL is the server's own databases, for a NOT IN.
func mysqlSystemSQL() string {
	q := make([]string, 0, len(proto.MySQLSystemDatabases))
	for _, d := range proto.MySQLSystemDatabases {
		q = append(q, "'"+d+"'")
	}
	return "(" + strings.Join(q, ", ") + ")"
}

// mysqlQuery runs one statement as root and gives its rows, tab-separated.
func mysqlQuery(ctx context.Context, run DBExec, engine, sql string) ([][]string, error) {
	var out bytes.Buffer
	if se, err := run(ctx, mysqlRoot(engine), strings.NewReader(sql+";\n"), &out); err != nil {
		return nil, errors.New(mysqlError(se, err))
	}
	var rows [][]string
	sc := bufio.NewScanner(&out)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		if l := sc.Text(); l != "" {
			fields := strings.Split(l, "\t")
			for i, f := range fields {
				fields[i] = mysqlUnescape(f)
			}
			rows = append(rows, fields)
		}
	}
	return rows, sc.Err()
}

// mysqlUserDatabases are the part's databases but the server's own, by name.
func mysqlUserDatabases(ctx context.Context, run DBExec, engine string) ([]string, error) {
	rows, err := mysqlQuery(ctx, run, engine, "SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME NOT IN "+mysqlSystemSQL()+" ORDER BY SCHEMA_NAME")
	if err != nil {
		return nil, err
	}
	var out []string
	for _, r := range rows {
		if !mysqlDBRe.MatchString(r[0]) {
			// Not left out: a restore replaces the whole part, so a point
			// without it would delete it. Refused, with the way out
			// (#1463 item 1, owner 2026-12-08: odd names are not allowed).
			return nil, errOddDatabase{r[0]}
		}
		out = append(out, r[0])
	}
	return out, nil
}

// mysqlDumpCmd is the dump of dbs, as root, in one transaction.
func mysqlDumpCmd(engine string, dbs []string) []string {
	cmd := []string{proto.MySQLDump(engine), "--defaults-extra-file=" + proto.MySQLClientFile, "--protocol=TCP",
		"-h", "127.0.0.1", "-P", strconv.Itoa(proto.MySQLPort), proto.MySQLMaxPacket,
		"--single-transaction", "--routines", "--events", "--triggers", "--hex-blob", "--default-character-set=utf8mb4"}
	if engine == proto.EngineMySQL {
		cmd = append(cmd, "--set-gtid-purged=OFF")
	}
	return append(append(cmd, "--databases"), dbs...)
}

// The lines a dump starts each object with (mariadb-dump and mysqldump
// write each at the start of a line; row data is on INSERT lines).
var (
	dumpUse      = regexp.MustCompile("^USE `([^`]+)`;")
	dumpTable    = regexp.MustCompile("^CREATE TABLE `([^`]+)`")
	dumpEngine   = regexp.MustCompile(`^\) ENGINE=(\w+)`)
	dumpView     = regexp.MustCompile("^/\\*!50001 VIEW `")
	dumpRoutine  = regexp.MustCompile(`^CREATE (?:DEFINER=\S+ )?(?:AGGREGATE )?(FUNCTION|PROCEDURE) `)
	dumpTrigger  = regexp.MustCompile(`^/\*!50003 CREATE\*/ (?:/\*!50017 DEFINER=[^*]*\*/ )?/\*!50003 TRIGGER `)
	dumpEvent    = regexp.MustCompile(`^/\*!50106 CREATE\*/ (?:/\*!50117 DEFINER=[^*]*\*/ )?/\*!50106 EVENT `)
	dumpComplete = []byte("-- Dump completed")
)

// dumpCounter counts what a dump makes, per database, as it passes. It
// keeps only the start of each line, so a long INSERT costs nothing.
type dumpCounter struct {
	head     []byte // the start of the line being read
	atStart  bool
	db       *proto.DBObjects
	dbs      []*proto.DBObjects
	table    string // the CREATE TABLE whose ENGINE line is still to come
	complete bool
	// Routines, triggers and events come between "DELIMITER ;;" and
	// "DELIMITER ;", each statement ending ";;". Only a statement's first
	// line is read there: a body line that looks like CREATE TABLE is not
	// one.
	delim bool
	mid   bool    // inside a ";;" statement, past its first line
	tail  [2]byte // the last two bytes of the line being read, not blanks
}

func newDumpCounter() *dumpCounter { return &dumpCounter{atStart: true} }

const dumpHead = 512

func (c *dumpCounter) Write(p []byte) (int, error) {
	n := len(p)
	for len(p) > 0 {
		i := bytes.IndexByte(p, '\n')
		chunk := p
		if i >= 0 {
			chunk = p[:i]
		}
		if room := dumpHead - len(c.head); room > 0 {
			c.head = append(c.head, chunk[:min(room, len(chunk))]...)
		}
		for _, b := range bytes.TrimRight(chunk, " \t\r") {
			c.tail = [2]byte{c.tail[1], b}
		}
		if i < 0 {
			break
		}
		c.line(c.head, c.tail == [2]byte{';', ';'})
		c.head, c.tail = c.head[:0], [2]byte{}
		p = p[i+1:]
	}
	return n, nil
}

func (c *dumpCounter) line(l []byte, endsBlock bool) {
	if c.delim {
		switch {
		case c.mid:
			c.mid = !endsBlock
			return
		case len(bytes.TrimSpace(l)) == 0:
			return
		case string(bytes.TrimRight(l, " \t\r")) == "DELIMITER ;":
			c.delim = false
			return
		}
		c.mid = !endsBlock
	} else if string(bytes.TrimRight(l, " \t\r")) == "DELIMITER ;;" {
		c.delim, c.mid = true, false
		return
	}
	if bytes.HasPrefix(l, dumpComplete) {
		c.complete = true
		return
	}
	if len(l) == 0 || (l[0] != 'U' && l[0] != 'C' && l[0] != ')' && l[0] != '/') {
		return
	}
	s := string(l)
	if m := dumpUse.FindStringSubmatch(s); m != nil {
		i := slices.IndexFunc(c.dbs, func(d *proto.DBObjects) bool { return d.Database == m[1] })
		if i < 0 {
			c.dbs = append(c.dbs, &proto.DBObjects{Database: m[1]})
			i = len(c.dbs) - 1
		}
		c.db = c.dbs[i]
		return
	}
	if c.db == nil {
		return
	}
	switch {
	case dumpTable.MatchString(s):
		c.db.Tables++
		c.table = dumpTable.FindStringSubmatch(s)[1]
	case c.table != "" && dumpEngine.MatchString(s):
		if e := dumpEngine.FindStringSubmatch(s)[1]; !strings.EqualFold(e, "InnoDB") {
			c.db.NotTransactional = append(c.db.NotTransactional, c.table)
		}
		c.table = ""
	case dumpView.MatchString(s):
		c.db.Views++
	case dumpTrigger.MatchString(s):
		c.db.Triggers++
	case dumpEvent.MatchString(s):
		c.db.Events++
	default:
		if m := dumpRoutine.FindStringSubmatch(s); m != nil {
			if m[1] == "FUNCTION" {
				c.db.Functions++
			} else {
				c.db.Procedures++
			}
		}
	}
}

// saved is what the dump held.
func (c *dumpCounter) saved() *proto.BackupSaved {
	s := &proto.BackupSaved{Objects: []proto.DBObjects{}}
	for _, d := range c.dbs {
		s.Tables += d.Tables
		s.Objects = append(s.Objects, *d)
	}
	return s
}

// backupMySQLPart finds the running part and backs it up.
func (r *Reconciler) backupMySQLPart(ctx context.Context, b *proto.BackupJob, pw []byte, base []string, out io.Writer) (*proto.BackupSaved, []string, error) {
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return nil, nil, errors.New("this helper cannot reach into containers")
	}
	name, err := r.runningContainer(ctx, b.Database.ServiceID)
	if err != nil {
		return nil, nil, errors.New("the database is not running, so it can't be dumped")
	}
	if !waitMySQL(ctx, ex, name, b.Database.Engine) {
		return nil, nil, errors.New("the database did not take connections, so it can't be dumped")
	}
	return r.backupMySQL(ctx, b, pw, base, execIn(ex, name), out)
}

// backupMySQL streams the part's dump into restic and counts it. A dump
// that fails, or ends without its "Dump completed" line, fails the backup
// and leaves no restore point: restic is told the input broke. A table
// changed under the dump (error 1412) is tried once more (#1442.2).
func (r *Reconciler) backupMySQL(ctx context.Context, b *proto.BackupJob, pw []byte, base []string, run DBExec, out io.Writer) (*proto.BackupSaved, []string, error) {
	eng := b.Database.Engine
	dbs, err := mysqlUserDatabases(ctx, run, eng)
	var odd errOddDatabase
	if errors.As(err, &odd) {
		return nil, nil, err
	}
	if err != nil {
		return nil, nil, fmt.Errorf("the databases could not be listed: %w", err)
	}
	for try := 0; ; try++ {
		c := newDumpCounter()
		pr, pwr := io.Pipe()
		go func() {
			if len(dbs) == 0 {
				_, _ = io.WriteString(io.MultiWriter(pwr, c), mysqlNoDatabases)
				_ = pwr.Close()
				return
			}
			var tail bytes.Buffer
			se, err := run(ctx, mysqlDumpCmd(eng, dbs), nil, io.MultiWriter(pwr, c))
			switch {
			case err != nil:
				tail.WriteString(mysqlError(se, err))
				_ = pwr.CloseWithError(errors.New(tail.String()))
			case !c.complete:
				_ = pwr.CloseWithError(errors.New("the dump ended before it was complete"))
			default:
				_ = pwr.Close()
			}
		}()
		_, err = r.Restic.Run(ctx, b.Repo, pw, append(base, "--stdin", "--stdin-filename", mysqlDumpFile), nil, pr, out)
		_ = pr.CloseWithError(io.ErrClosedPipe)
		if err != nil && try == 0 && strings.Contains(err.Error(), "1412") {
			continue
		}
		if err != nil {
			return nil, nil, err
		}
		return c.saved(), dbs, nil
	}
}

// restoreMySQL loads a dump into the copy as root, makes the apps' users
// again, and checks what came back: counts, every table read end to end,
// every view read, every definer a user of the copy, and each app's user
// signing in and reading its own tables (#1442.10).
func (r *Reconciler) restoreMySQL(ctx context.Context, res proto.JobResult, b *proto.BackupJob, pw []byte) proto.JobResult {
	fail := func(format string, args ...any) proto.JobResult {
		res.OK, res.Message = false, fmt.Sprintf(format, args...)
		return res
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	eng := b.Into.Database.Engine
	name, err := r.runningContainer(ctx, b.Into.Database.ServiceID)
	if err != nil {
		return fail("The database copy is not running.")
	}
	if !waitMySQL(ctx, ex, name, eng) {
		return fail("The database copy did not take connections.")
	}
	for _, u := range b.Into.Users {
		if !mysqlUserRe.MatchString(u.Name) || !passwordRe.MatchString(u.Password) || len(u.Databases) == 0 {
			return fail("The user %s is not one Stackstead makes.", u.Name)
		}
		for _, d := range u.Databases {
			if !mysqlDBRe.MatchString(d) || proto.MySQLSystemDatabase(d) {
				return fail("The database name %s is not one Stackstead writes into commands.", d)
			}
		}
	}
	run := execIn(ex, name)
	// A row near the server's packet limit is twice that in the dump
	// (--hex-blob): the server takes the loader's limit while it loads,
	// and its own again after (#96 review).
	setPacket := func(ctx context.Context, n int) error {
		se, err := run(ctx, mysqlRoot(eng), strings.NewReader("SET GLOBAL max_allowed_packet = "+strconv.Itoa(n)+";\n"), io.Discard)
		if err != nil {
			return errors.New(mysqlError(se, err))
		}
		return nil
	}
	before, err := mysqlQuery(ctx, run, eng, "SELECT @@GLOBAL.max_allowed_packet")
	if err != nil || len(before) != 1 || len(before[0]) != 1 {
		return fail("The copy could not be readied for the dump: %v", err)
	}
	was, err := strconv.Atoi(before[0][0])
	if err != nil {
		return fail("The copy could not be readied for the dump: %v", err)
	}
	if err := setPacket(ctx, proto.MySQLMaxPacketBytes); err != nil {
		return fail("The copy could not be readied for the dump: %s", err)
	}
	// Put back even when the job was cancelled (#1463 item 18): the copy
	// must not be left at the loader's 1 GB.
	defer func() {
		back, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Second)
		defer cancel()
		_ = setPacket(back, was)
	}()
	// Load. A load that fails stops reading the dump, whose stream then
	// breaks: that is not the cause. Any other dump error is.
	{
		pr, pwr := io.Pipe()
		done := make(chan error, 1)
		go func() {
			_, err := r.Restic.Run(ctx, b.Repo, pw, []string{"dump", b.SnapshotID, mysqlDumpFile}, nil, nil, pwr)
			_ = pwr.CloseWithError(err)
			done <- err
		}()
		stderr, err := run(ctx, mysqlRoot(eng), pr, io.Discard)
		_ = pr.CloseWithError(io.ErrClosedPipe)
		dumpErr := <-done
		if dumpErr != nil && (err == nil || !pipeClosed(dumpErr.Error())) {
			return fail("Could not read the dump: %s", resticMessage(dumpErr))
		}
		if err != nil {
			return fail("The dump did not load: %s", mysqlError(stderr, err))
		}
	}
	// The apps' users, as they were: a dump holds no users.
	for _, u := range b.Into.Users {
		se, err := run(ctx, mysqlRoot(eng), strings.NewReader(mysqlUserSQL(proto.DBUserEnsure, u.Name, u.Password, proto.MySQLCollation(eng), u.Databases, true)), io.Discard)
		if err != nil {
			return fail("The database loaded, but its user %s could not be made again: %s", u.Name, strings.ReplaceAll(mysqlError(se, err), u.Password, "…"))
		}
	}
	// Users Stackstead locked because they define objects (an unlinked
	// app's, a password changed) are not in its list or the dump: they are
	// made again, locked, so what they defined runs as before (#96).
	if err := mysqlLockDefiners(ctx, run, eng); err != nil {
		return fail("The database loaded, but %v", err)
	}
	saved, counts, err := mysqlCheck(ctx, run, eng)
	if err != nil {
		return fail("The database loaded, but %v", err)
	}
	res.Backup.Saved, res.Backup.Tables = saved, counts
	for _, o := range saved.Objects {
		res.Backup.Databases = append(res.Backup.Databases, o.Database)
	}
	for _, u := range b.Into.Users {
		if err := mysqlUserReads(ctx, run, eng, u); err != nil {
			return fail("The database loaded, but %s could not read its tables: %v", u.Name, err)
		}
	}
	return res
}

// mysqlObjectsSQL selects each database but the server's own with its
// tables, views, procedures, functions, triggers and events.
func mysqlObjectsSQL() string {
	sys := mysqlSystemSQL()
	return `SELECT s.SCHEMA_NAME,
  (SELECT COUNT(*) FROM information_schema.TABLES t WHERE t.TABLE_SCHEMA = s.SCHEMA_NAME AND t.TABLE_TYPE IN ('BASE TABLE', 'SYSTEM VERSIONED')),
  (SELECT COUNT(*) FROM information_schema.VIEWS v WHERE v.TABLE_SCHEMA = s.SCHEMA_NAME),
  (SELECT COUNT(*) FROM information_schema.ROUTINES p WHERE p.ROUTINE_SCHEMA = s.SCHEMA_NAME AND p.ROUTINE_TYPE = 'PROCEDURE'),
  (SELECT COUNT(*) FROM information_schema.ROUTINES f WHERE f.ROUTINE_SCHEMA = s.SCHEMA_NAME AND f.ROUTINE_TYPE = 'FUNCTION'),
  (SELECT COUNT(*) FROM information_schema.TRIGGERS g WHERE g.TRIGGER_SCHEMA = s.SCHEMA_NAME),
  (SELECT COUNT(*) FROM information_schema.EVENTS e WHERE e.EVENT_SCHEMA = s.SCHEMA_NAME)
FROM information_schema.SCHEMATA s WHERE s.SCHEMA_NAME NOT IN ` + sys + ` ORDER BY s.SCHEMA_NAME`
}

// mysqlCheck reads what a loaded part holds, per database, and reads every
// table end to end (its rows are the counts), every view, and every
// definer: one that is not a user of the copy fails it.
func mysqlCheck(ctx context.Context, run DBExec, engine string) (*proto.BackupSaved, []proto.Count, error) {
	sys := mysqlSystemSQL()
	rows, err := mysqlQuery(ctx, run, engine, mysqlObjectsSQL())
	if err != nil {
		return nil, nil, fmt.Errorf("it could not be counted: %w", err)
	}
	saved := &proto.BackupSaved{Objects: []proto.DBObjects{}}
	for _, r := range rows {
		if len(r) != 7 {
			continue
		}
		n := make([]int64, 6)
		for i := range n {
			n[i], _ = strconv.ParseInt(r[i+1], 10, 64)
		}
		saved.Objects = append(saved.Objects, proto.DBObjects{Database: r[0], Tables: n[0], Views: n[1], Procedures: n[2], Functions: n[3], Triggers: n[4], Events: n[5]})
		saved.Tables += n[0]
	}
	missing, err := mysqlQuery(ctx, run, engine, missingDefinersSQL("DISTINCT d"))
	if err != nil {
		return nil, nil, fmt.Errorf("its definers could not be read: %w", err)
	}
	if len(missing) > 0 {
		var names []string
		for _, m := range missing {
			names = append(names, m[0])
		}
		return nil, nil, fmt.Errorf("its views, routines, triggers or events run as %s, which %s not a user of it", strings.Join(names, ", "),
			map[bool]string{true: "is", false: "are"}[len(names) == 1])
	}
	tables, err := mysqlQuery(ctx, run, engine, `SELECT TABLE_SCHEMA, TABLE_NAME, TABLE_TYPE, COALESCE(ENGINE, '') FROM information_schema.TABLES
WHERE TABLE_SCHEMA NOT IN `+sys+` AND TABLE_TYPE IN ('BASE TABLE', 'SYSTEM VERSIONED', 'VIEW') ORDER BY TABLE_SCHEMA, TABLE_NAME`)
	if err != nil {
		return nil, nil, fmt.Errorf("its tables could not be listed: %w", err)
	}
	var counts []proto.Count
	for _, t := range tables {
		if len(t) != 4 {
			continue
		}
		ident := "`" + strings.ReplaceAll(t[0], "`", "``") + "`.`" + strings.ReplaceAll(t[1], "`", "``") + "`"
		if t[2] == "VIEW" {
			if _, err := mysqlQuery(ctx, run, engine, "SELECT * FROM "+ident+" LIMIT 0"); err != nil {
				return nil, nil, fmt.Errorf("the view %s.%s does not read: %w", t[0], t[1], err)
			}
			continue
		}
		c, err := mysqlQuery(ctx, run, engine, "SELECT COUNT(*) FROM "+ident)
		if err != nil || len(c) != 1 {
			return nil, nil, fmt.Errorf("the table %s.%s does not read: %v", t[0], t[1], err)
		}
		v, _ := strconv.ParseInt(c[0][0], 10, 64)
		counts = append(counts, proto.Count{Name: t[0] + "/" + t[1], N: v})
		if !strings.EqualFold(t[3], "InnoDB") {
			for i := range saved.Objects {
				if saved.Objects[i].Database == t[0] {
					saved.Objects[i].NotTransactional = append(saved.Objects[i].NotTransactional, t[1])
				}
			}
		}
	}
	return saved, counts, nil
}

// mysqlUserReads signs in as an app's user, over TCP inside the copy as
// the app does from its network, and reads every table of its databases.
func mysqlUserReads(ctx context.Context, run DBExec, engine string, u proto.MySQLUser) error {
	// The client file goes in through stdin to a file only root reads, and
	// is removed after: the password is never on a command line.
	file := "/tmp/stackstead-" + u.Name + ".cnf"
	in := proto.MySQLClientConfig(u.Name, u.Password)
	script := `umask 077; trap 'rm -f "$1"' EXIT; cat > "$1"; ` + proto.MySQLClient(engine) + ` --defaults-extra-file="$1" --protocol=TCP -h 127.0.0.1 -P ` +
		strconv.Itoa(proto.MySQLPort) + ` -N -B -e "$2"`
	var sql strings.Builder
	sql.WriteString("SELECT CURRENT_USER();")
	for _, d := range u.Databases {
		sql.WriteString(" SELECT CONCAT('SELECT COUNT(*) FROM `', REPLACE(TABLE_SCHEMA, '`', '``'), '`.`', REPLACE(TABLE_NAME, '`', '``'), '`;') FROM information_schema.TABLES WHERE TABLE_SCHEMA = '" + d + "' AND TABLE_TYPE <> 'VIEW';")
	}
	var out bytes.Buffer
	se, err := run(ctx, []string{"sh", "-c", script, "sh", file, sql.String()}, strings.NewReader(in), &out)
	if err != nil {
		return errors.New(strings.ReplaceAll(mysqlSignInWords(mysqlError(se, err)), u.Password, "…"))
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) == 0 || lines[0] != u.Name+"@%" {
		return fmt.Errorf("it signed in as %q", lines[0])
	}
	reads := strings.Join(lines[1:], "\n")
	if reads == "" {
		return nil
	}
	out.Reset()
	se, err = run(ctx, []string{"sh", "-c", script, "sh", file, reads}, strings.NewReader(in), &out)
	if err != nil {
		return errors.New(strings.ReplaceAll(mysqlError(se, err), u.Password, "…"))
	}
	return nil
}

// missingDefinersSQL selects what of the definers that are not users of the
// part: "DISTINCT d" for the definers, "DISTINCT d, s" with their database.
func missingDefinersSQL(what string) string {
	return definersSQL(what, "d NOT IN (SELECT CONCAT(User, '@', Host) FROM mysql.user)") + " ORDER BY 1"
}

// definersSQL selects what from the definers (d) and their databases (s)
// of every view, routine, trigger and event outside the system databases,
// where cond holds.
func definersSQL(what, cond string) string {
	sys := mysqlSystemSQL()
	return `SELECT ` + what + ` FROM (
  SELECT DEFINER d, TABLE_SCHEMA s FROM information_schema.VIEWS WHERE TABLE_SCHEMA NOT IN ` + sys + `
  UNION ALL SELECT DEFINER, ROUTINE_SCHEMA FROM information_schema.ROUTINES WHERE ROUTINE_SCHEMA NOT IN ` + sys + `
  UNION ALL SELECT DEFINER, TRIGGER_SCHEMA FROM information_schema.TRIGGERS WHERE TRIGGER_SCHEMA NOT IN ` + sys + `
  UNION ALL SELECT DEFINER, EVENT_SCHEMA FROM information_schema.EVENTS WHERE EVENT_SCHEMA NOT IN ` + sys + `
) x WHERE ` + cond
}

var (
	definerUserRe = regexp.MustCompile(`^[A-Za-z0-9_.$-]{1,32}$`)
	definerHostRe = regexp.MustCompile(`^[A-Za-z0-9_.%:-]{1,255}$`)
)

// mysqlLockDefiners makes each missing definer a locked user, granted on
// the database its objects are in. One whose name Stackstead would not
// write into SQL is left, and the check after names it.
func mysqlLockDefiners(ctx context.Context, run DBExec, engine string) error {
	rows, err := mysqlQuery(ctx, run, engine, missingDefinersSQL("DISTINCT d, s"))
	if err != nil {
		return fmt.Errorf("its definers could not be read: %w", err)
	}
	var b strings.Builder
	for _, r := range rows {
		if len(r) != 2 {
			continue
		}
		i := strings.LastIndexByte(r[0], '@')
		if i < 0 {
			continue
		}
		user, host := r[0][:i], r[0][i+1:]
		if !definerUserRe.MatchString(user) || !definerHostRe.MatchString(host) || !mysqlDBRe.MatchString(r[1]) {
			continue
		}
		acct := "'" + user + "'@'" + host + "'"
		b.WriteString("CREATE USER IF NOT EXISTS " + acct + " ACCOUNT LOCK;\n")
		b.WriteString("GRANT ALL PRIVILEGES ON " + mysqlGrantName(r[1]) + ".* TO " + acct + ";\n")
	}
	if b.Len() == 0 {
		return nil
	}
	if se, err := run(ctx, mysqlRoot(engine), strings.NewReader(b.String()), io.Discard); err != nil {
		return fmt.Errorf("its definers could not be made: %s", mysqlError(se, err))
	}
	return nil
}

// errOddDatabase is a database whose name Stackstead does not write into
// commands. No backup of the part is made until it is renamed or removed.
type errOddDatabase struct{ name string }

func (e errOddDatabase) Error() string {
	return fmt.Sprintf("the database %q has a name Stackstead cannot back up safely: names may hold only letters, digits, _, $ and -, "+
		"up to 64, and not start with - or $. No database of this part is backed up until it is renamed or removed. "+
		"To rename it, copy it whole into a database with a plain name: dump it (mariadb-dump or mysqldump, with --routines --triggers --events), "+
		"load the dump into the new database, point the app at it, check it, and only then drop the old one", e.name)
}

// mysqlUnescape undoes what the client's batch mode (-B without -r) does to
// a value so tabs and lines keep their meaning: \ \t \n \0 (#1463 item 2).
// A table named with a backslash, tab or newline is then the name the
// server has, and a good restore's check finds it.
func mysqlUnescape(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch s[i] {
		case 't':
			b.WriteByte('\t')
		case 'n':
			b.WriteByte('\n')
		case '0':
			b.WriteByte(0)
		default:
			b.WriteByte(s[i]) // \ and anything else: the character itself
		}
	}
	return b.String()
}
