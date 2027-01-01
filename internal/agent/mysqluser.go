// Each linked app's own MariaDB or MySQL user (#96, decision 0020 section
// 3). Making, putting back and removing run inside the part as root, signed
// in with the [client] file Stackstead mounts there (proto.MySQLClientFile),
// so root's password never leaves the container; the statements, which hold
// the user's password, go in on stdin, never on a command line (#1442.6).
// The proof signs in as the app would: from a short-lived copy of the
// part's own image on the app's private network, with the password in a
// file inside that copy.
package agent

import (
	"context"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

var (
	// mysqlUserRe is a user name Stackstead makes in MariaDB or MySQL:
	// MySQL keeps 32 characters.
	mysqlUserRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	// mysqlDBRe is a database name written inside backquotes.
	mysqlDBRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_$-]{0,63}$`)
)

// MySQLStartingWords say that a user job found the server not taking
// connections yet.
const MySQLStartingWords = "The database is still starting up, so nothing was tried. Stackstead tries again in a minute."

// mysqlRoot is the client signed in as root over TCP to 127.0.0.1, as the
// health check does: the image's temporary first-start server has
// networking off, so this answers only once the real server runs.
func mysqlRoot(engine string, extra ...string) []string {
	return append([]string{proto.MySQLClient(engine), "--defaults-extra-file=" + proto.MySQLClientFile, "--protocol=TCP",
		"-h", "127.0.0.1", "-P", strconv.Itoa(proto.MySQLPort), proto.MySQLMaxPacket, "-N", "-B"}, extra...)
}

// waitMySQL waits until the server in container name takes root's
// connections over TCP. It reports false when it did not within dbReadyFor.
func waitMySQL(ctx context.Context, ex ContainerExec, name, engine string) bool {
	deadline := time.Now().Add(dbReadyFor)
	for {
		if _, err := ex.ExecIn(ctx, name, mysqlRoot(engine, "-e", "SELECT 1"), nil, io.Discard); err == nil {
			return true
		}
		if time.Now().After(deadline) || ctx.Err() != nil {
			return false
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(dbReadyEvery):
		}
	}
}

// mysqlGrantName is a database name in a GRANT: inside backquotes, with
// "_" written "\_", as there it is a wildcard and `my_app`.* would also
// grant on a database named myXapp.
func mysqlGrantName(db string) string {
	return "`" + strings.ReplaceAll(db, "_", `\_`) + "`"
}

// mysqlUserSQL is the script for a make or ensure of user on dbs (the
// first made, the rest made when missing), with collation for new ones.
// A make's CREATE USER comes first, so a name that is taken makes nothing.
// A make's databases are new (plain CREATE DATABASE) unless kept.
func mysqlUserSQL(op, user, password, collation string, dbs []string, kept bool) string {
	acct := "'" + user + "'@'%'"
	var b strings.Builder
	if op == proto.DBUserMake {
		b.WriteString("CREATE USER " + acct + " IDENTIFIED BY '" + password + "';\n")
	} else {
		b.WriteString("CREATE USER IF NOT EXISTS " + acct + " IDENTIFIED BY '" + password + "';\n")
		b.WriteString("ALTER USER " + acct + " IDENTIFIED BY '" + password + "' ACCOUNT UNLOCK;\n")
	}
	cs := strings.SplitN(collation, "_", 2)[0]
	for _, d := range dbs {
		create := "CREATE DATABASE IF NOT EXISTS `"
		if op == proto.DBUserMake && !kept {
			create = "CREATE DATABASE `"
		}
		b.WriteString(create + d + "` CHARACTER SET " + cs + " COLLATE " + collation + ";\n")
		b.WriteString("GRANT ALL PRIVILEGES ON " + mysqlGrantName(d) + ".* TO " + acct + ";\n")
	}
	return b.String()
}

// mysqlError is the client's own error line, without the "at line N" part.
func mysqlError(stderr string, err error) string {
	for _, l := range strings.Split(strings.TrimSpace(stderr), "\n") {
		if l = strings.TrimSpace(l); strings.HasPrefix(l, "ERROR ") {
			if i := strings.Index(l, ": "); i >= 0 {
				return strings.TrimSpace(l[i+2:])
			}
			return l
		}
	}
	if s := strings.TrimSpace(stderr); s != "" {
		return lastLines(s, 2)
	}
	if err != nil {
		return err.Error()
	}
	return "the database gave no reason"
}

// mysqlTaken says the error is CREATE USER finding the name used (1396).
func mysqlTaken(stderr string) bool {
	return strings.Contains(stderr, "ERROR 1396")
}

// mysqlUser runs a JobDBUser for a MariaDB or MySQL part.
func (r *Reconciler) mysqlUser(ctx context.Context, j proto.Job, res proto.JobResult, fail func(string) proto.JobResult) proto.JobResult {
	u := j.DBUser
	eng := u.Database.Engine
	switch {
	case !mysqlUserRe.MatchString(u.User) || u.User == "root" || strings.HasSuffix(u.User, "_owner"):
		return fail("The user's name is not one Stackstead makes.")
	case u.Op != proto.DBUserDrop && !passwordRe.MatchString(u.Password):
		return fail("The password is not one Stackstead makes.")
	case u.Op != proto.DBUserDrop && len(u.Databases) == 0:
		return fail("The user's link names no database.")
	}
	for _, d := range u.Databases {
		if !mysqlDBRe.MatchString(d) || proto.MySQLSystemDatabase(d) {
			return fail("The database name " + d + " is not one Stackstead writes into commands.")
		}
	}
	if app, _, held := r.underLease(u.Database.ServiceID); held && (u.Op == proto.DBUserMake || u.Op == proto.DBUserEnsure) {
		return fail(app + " is moving; its database users are left as they are until the move ends.")
	}
	switch u.Op {
	case proto.DBUserProve:
		return r.proveMySQLUser(ctx, j, res, fail)
	case proto.DBUserMake, proto.DBUserEnsure, proto.DBUserDrop:
	default:
		return fail("This user job is not done for " + engineWords(eng) + " yet.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail(proto.DBUserNoContainers)
	}
	name, err := r.runningContainer(ctx, u.Database.ServiceID)
	if err != nil {
		return fail(proto.DBUserNotRunning + ", so its users cannot be changed now.")
	}
	if !waitMySQL(ctx, ex, name, eng) {
		res.DBUser.Starting = true
		return fail(MySQLStartingWords)
	}
	hide := func(s string) string {
		if u.Password == "" {
			return s
		}
		return strings.ReplaceAll(s, u.Password, "…")
	}
	if u.Op == proto.DBUserDrop {
		if err := mysqlDropUser(ctx, execIn(ex, name), eng, u.User); err != nil {
			return fail(err.Error())
		}
		return res
	}
	if u.Op == proto.DBUserMake && !u.KeptDatabases {
		// A new link's database must be new: one already there may hold
		// another app's data, or a person's, and is never granted. Its name
		// is taken, as a user's is, and the app's user and database take
		// the next (#96 review).
		there, err := mysqlExisting(ctx, execIn(ex, name), eng, u.Databases)
		if err != nil {
			return fail(err.Error())
		}
		if len(there) > 0 {
			res.OK, res.DBUser.Taken = false, true
			res.Message = "A database named " + there[0] + " already exists."
			return res
		}
	}
	se, err := ex.ExecIn(ctx, name, mysqlRoot(eng), strings.NewReader(mysqlUserSQL(u.Op, u.User, u.Password, proto.MySQLCollation(eng), u.Databases, u.KeptDatabases)), io.Discard)
	if err != nil {
		if u.Op == proto.DBUserMake && mysqlTaken(se) {
			// One Stackstead locked as a definer, granted on no more than
			// these databases, is taken back (#96): its triggers keep
			// running, and the app gets its own data again.
			// Only for kept databases: a new link takes nothing back.
			if ours, err := mysqlLockedOwn(ctx, execIn(ex, name), eng, u.User, u.Databases); err == nil && ours && u.KeptDatabases {
				se, err = ex.ExecIn(ctx, name, mysqlRoot(eng), strings.NewReader(mysqlUserSQL(proto.DBUserEnsure, u.User, u.Password, proto.MySQLCollation(eng), u.Databases, true)), io.Discard)
				if err != nil {
					return fail(hide(mysqlError(se, err)))
				}
				return res
			}
			res.OK, res.DBUser.Taken = false, true
			res.Message = "A user named " + u.User + " already exists in the database."
			return res
		}
		if u.Op == proto.DBUserMake && strings.Contains(se, "ERROR ") {
			// The user is the script's first line, so it was made before what
			// failed: left there, the next try would find its name taken and
			// give the app another (#1463 item 12).
			_, _ = ex.ExecIn(context.WithoutCancel(ctx), name, mysqlRoot(eng), strings.NewReader("DROP USER IF EXISTS '"+u.User+"'@'%';\n"), io.Discard)
		}
		return fail(hide(mysqlError(se, err)))
	}
	return res
}

// mysqlDropUser ends user's sessions and removes it. Its databases stay:
// they hold the app's data. A user that defines views, routines, triggers
// or events is locked instead, with its grants, so they keep running
// (#96): MariaDB would leave them naming a user that is gone, and MySQL
// refuses the DROP (error 4006).
func mysqlDropUser(ctx context.Context, run DBExec, engine, user string) error {
	acct := "'" + user + "'@'%'"
	rows, err := mysqlQuery(ctx, run, engine, definersSQL("COUNT(*)", "d = '"+user+"@%'"))
	if err != nil {
		return &userErr{"What it defines could not be read: " + err.Error()}
	}
	defines := len(rows) == 1 && len(rows[0]) == 1 && rows[0][0] != "0"
	if defines {
		// Locked first, so a session ended next cannot sign in again.
		if se, err := run(ctx, mysqlRoot(engine), strings.NewReader("ALTER USER IF EXISTS "+acct+" ACCOUNT LOCK;\n"), io.Discard); err != nil {
			return &userErr{"The user could not be locked: " + mysqlError(se, err)}
		}
	}
	var out strings.Builder
	q := "SELECT ID FROM information_schema.PROCESSLIST WHERE USER = '" + user + "'"
	if se, err := run(ctx, mysqlRoot(engine, "-e", q), nil, &out); err != nil {
		return &userErr{"Its sessions could not be listed: " + mysqlError(se, err)}
	}
	var b strings.Builder
	for _, id := range strings.Fields(out.String()) {
		if _, err := strconv.ParseUint(id, 10, 64); err == nil {
			// A session may end on its own meanwhile: KILL of one gone is
			// an error the script goes past (--force).
			b.WriteString("KILL " + id + ";\n")
		}
	}
	if b.Len() > 0 {
		_, _ = run(ctx, mysqlRoot(engine, "--force"), strings.NewReader(b.String()), io.Discard)
	}
	if defines {
		return nil
	}
	if se, err := run(ctx, mysqlRoot(engine), strings.NewReader("DROP USER IF EXISTS "+acct+";\n"), io.Discard); err != nil {
		return &userErr{"The user could not be removed: " + mysqlError(se, err)}
	}
	return nil
}

// mysqlExisting is those of dbs the server already has.
func mysqlExisting(ctx context.Context, run DBExec, engine string, dbs []string) ([]string, error) {
	q := make([]string, len(dbs))
	for i, d := range dbs {
		q[i] = "'" + d + "'"
	}
	rows, err := mysqlQuery(ctx, run, engine, "SELECT SCHEMA_NAME FROM information_schema.SCHEMATA WHERE SCHEMA_NAME IN ("+strings.Join(q, ", ")+") ORDER BY 1")
	if err != nil {
		return nil, &userErr{"Its databases could not be listed: " + err.Error()}
	}
	var out []string
	for _, r := range rows {
		if len(r) == 1 {
			out = append(out, r[0])
		}
	}
	return out, nil
}

// mysqlLockedOwn says user is locked and granted nothing but all on some
// of dbs: a user Stackstead locked as a definer (mysqlDropUser, or a
// restore's mysqlLockDefiners), never one a person made for more.
func mysqlLockedOwn(ctx context.Context, run DBExec, engine, user string, dbs []string) (bool, error) {
	acct := "'" + user + "'@'%'"
	var create strings.Builder
	if _, err := run(ctx, mysqlRoot(engine, "-r", "-e", "SHOW CREATE USER "+acct), nil, &create); err != nil {
		return false, err
	}
	if !strings.Contains(create.String(), " ACCOUNT LOCK") {
		return false, nil
	}
	var grants strings.Builder
	if _, err := run(ctx, mysqlRoot(engine, "-r", "-e", "SHOW GRANTS FOR "+acct), nil, &grants); err != nil {
		return false, err
	}
	return mysqlGrantsWithin(grants.String(), user, dbs), nil
}

// mysqlGrantsWithin says every grant line is USAGE on *.*, or ALL on one
// of dbs, to user@%.
func mysqlGrantsWithin(out, user string, dbs []string) bool {
	to := " TO `" + user + "`@`%`"
	allowed := map[string]bool{"GRANT USAGE ON *.*" + to: true}
	for _, d := range dbs {
		allowed["GRANT ALL PRIVILEGES ON "+mysqlGrantName(d)+".*"+to] = true
	}
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		l = strings.TrimSpace(l)
		if l == "" {
			continue
		}
		// MariaDB names the account with quotes, MySQL with backquotes.
		l = strings.ReplaceAll(l, "'"+user+"'@'%'", "`"+user+"`@`%`")
		// MariaDB shows a password's hash on the USAGE line.
		if u, _, ok := strings.Cut(l, " IDENTIFIED BY PASSWORD '"); ok && strings.HasSuffix(l, "'") && strings.HasPrefix(u, "GRANT USAGE ON *.*") {
			l = u
		}
		if !allowed[l] {
			return false
		}
	}
	return true
}

// userErr is a user job's failure in words already.
type userErr struct{ s string }

func (e *userErr) Error() string { return e.s }

// engineWords is the engine's name for people.
func engineWords(engine string) string {
	if engine == proto.EngineMySQL {
		return "MySQL"
	}
	return "MariaDB"
}

// proveMySQLUser signs in with the user from the app's network, as the app
// would, to the first of its databases, and checks who it signed in as.
func (r *Reconciler) proveMySQLUser(ctx context.Context, j proto.Job, res proto.JobResult, fail func(string) proto.JobResult) proto.JobResult {
	u := j.DBUser
	if !hostRe.MatchString(u.Host) {
		return fail("The database's name on the app's network is not one Stackstead makes.")
	}
	r.mu.Lock()
	var app, dbs *proto.DesiredService
	for i := range r.desired.Services {
		s := r.desired.Services[i]
		switch s.ID {
		case u.AppID:
			app = &s
		case u.Database.ServiceID:
			dbs = &s
		}
	}
	r.mu.Unlock()
	switch {
	case app == nil:
		return fail(proto.DBUserAppNotOnServer)
	case dbs == nil || dbs.Image == "":
		return fail(proto.DBUserDatabaseNotOnServer)
	case app.Network == "":
		return fail(proto.DBUserAppNoNetwork)
	}
	eng := u.Database.Engine
	if ex, ok := r.Driver.(ContainerExec); ok {
		if name, err := r.runningContainer(ctx, u.Database.ServiceID); err != nil || !waitMySQL(ctx, ex, name, eng) {
			res.DBUser.Starting = true
			return fail(MySQLStartingWords)
		}
	}
	const cnf = "/tmp/stackstead-signin.cnf"
	db := u.Databases[0]
	probe := proto.DesiredService{ID: app.ID, Name: app.Name + "-signin", Network: app.Network, MemoryBytes: 64 << 20,
		Files: []proto.File{{Path: cnf, Content: []byte(proto.MySQLClientConfig(u.User, u.Password)), Mode: 0o600}}}
	out, code, err := r.Driver.Exec(ctx, dbs.Image, probe, []string{proto.MySQLClient(eng), "--defaults-extra-file=" + cnf,
		"--protocol=TCP", "-h", u.Host, "-P", strconv.Itoa(proto.MySQLPort), "--connect-timeout=10", "-N", "-B",
		"-e", "SELECT CURRENT_USER(), DATABASE()", db}, ProofTimeout)
	out = strings.TrimSpace(strings.ReplaceAll(out, u.Password, "…"))
	switch {
	case err != nil:
		return fail(proto.DBUserCouldNotTry + " " + strings.ReplaceAll(err.Error(), u.Password, "…"))
	case code != 0:
		return fail(mysqlSignInWords(lastLines(out, 2)))
	case !mysqlProofOK(lastLines(out, 1), u.User, db):
		return fail("It signed in, but as " + out + ".")
	}
	return res
}

// mysqlProofOK reads the proof's answer "user@host database".
func mysqlProofOK(out, user, db string) bool {
	f := strings.Fields(out)
	return len(f) == 2 && f[0] == user+"@%" && f[1] == db
}

// mysqlSignInWords say why a sign-in failed, from the client's own words,
// which follow in brackets.
func mysqlSignInWords(out string) string {
	low := strings.ToLower(out)
	var why string
	switch {
	case strings.Contains(low, "access denied") && strings.Contains(low, "to database"):
		why = "The user may not use its database."
	case strings.Contains(low, "access denied"):
		why = "The database did not accept the user or its password."
	case strings.Contains(low, "unknown database"):
		why = "The database itself was not found."
	case strings.Contains(low, "unknown server host"), strings.Contains(low, "name or service not known"):
		why = "The database's name was not found on the app's private network."
	case strings.Contains(low, "can't connect"), strings.Contains(low, "connection refused"), strings.Contains(low, "lost connection"):
		why = "The database did not answer on the app's private network."
	default:
		why = "The client could not sign in."
	}
	if out == "" {
		return why
	}
	return why + " (" + out + ")"
}
