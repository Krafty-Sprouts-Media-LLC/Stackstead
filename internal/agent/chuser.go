// Each linked app's own ClickHouse user and database (#715, decision 0015
// section 3). Making, putting back and removing run inside the part as
// Stackstead's owner user, signed in with the client file Stackstead mounts
// (proto.ClickHouseClientFile), so the owner's password never leaves the
// container; the statements, which hold the app user's password, go in on
// stdin, never on a command line. The proof signs in as the app would: from
// a short-lived copy of the part's own image on the app's private network,
// with the password in a client file inside that copy.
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
	// chUserRe is a user name Stackstead makes in ClickHouse.
	chUserRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	// chDBRe is a database name written inside backquotes.
	chDBRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]{0,63}$`)
)

// ClickHouseStartingWords say that a user job found the server not taking
// connections yet.
const ClickHouseStartingWords = "ClickHouse is still starting up, so nothing was tried. Stackstead tries again in a minute."

// chClient is the client signed in as the owner by the mounted client file.
func chClient(extra ...string) []string {
	return append([]string{"clickhouse-client"}, extra...)
}

// waitClickHouse waits until the server in container name takes the owner's
// connections. It reports false when it did not within dbReadyFor.
func waitClickHouse(ctx context.Context, ex ContainerExec, name string) bool {
	deadline := time.Now().Add(dbReadyFor)
	for {
		if _, err := ex.ExecIn(ctx, name, chClient("-q", "SELECT 1"), nil, io.Discard); err == nil {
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

// chUserSQL is the script for a make or ensure of user on dbs. A make's
// CREATE USER comes first, so a name that is taken makes nothing; its
// databases are new unless kept.
func chUserSQL(op, user, password string, dbs []string, kept bool) string {
	var b strings.Builder
	if op == proto.DBUserMake {
		b.WriteString("CREATE USER " + user + " IDENTIFIED WITH sha256_password BY '" + password + "';\n")
	} else {
		b.WriteString("CREATE USER IF NOT EXISTS " + user + " IDENTIFIED WITH sha256_password BY '" + password + "';\n")
		b.WriteString("ALTER USER " + user + " IDENTIFIED WITH sha256_password BY '" + password + "';\n")
	}
	for _, d := range dbs {
		create := "CREATE DATABASE IF NOT EXISTS `"
		if op == proto.DBUserMake && !kept {
			create = "CREATE DATABASE `"
		}
		b.WriteString(create + d + "`;\n")
		b.WriteString("GRANT ALL ON `" + d + "`.* TO " + user + ";\n")
	}
	return b.String()
}

// chError is the server's own reason, without the client's framing.
func chError(stderr string, err error) string {
	for _, l := range strings.Split(strings.TrimSpace(stderr), "\n") {
		l = strings.TrimSpace(l)
		if i := strings.LastIndex(l, "DB::Exception: "); i >= 0 {
			msg := l[i+len("DB::Exception: "):]
			// Over HTTP the server adds its version after the error's name.
			if j := strings.LastIndex(msg, " (version "); j > 0 {
				msg = msg[:j]
			}
			if j := strings.LastIndex(msg, " ("); j > 0 && strings.HasSuffix(msg, ")") {
				msg = msg[:j]
			}
			return strings.TrimSuffix(strings.TrimSpace(msg), ".")
		}
	}
	if s := strings.TrimSpace(stderr); s != "" {
		return lastLines(s, 2)
	}
	if err != nil {
		return err.Error()
	}
	return "ClickHouse gave no reason"
}

// chTaken says the error is CREATE USER finding the name used.
func chTaken(stderr string) bool {
	return strings.Contains(stderr, "ACCESS_ENTITY_ALREADY_EXISTS")
}

// chQuery runs one query as the owner and returns its rows, tab separated.
func chQuery(ctx context.Context, run DBExec, query string) ([][]string, error) {
	var out strings.Builder
	se, err := run(ctx, chClient("--format", "TabSeparated", "-q", query), nil, &out)
	if err != nil {
		return nil, &userErr{chError(se, err)}
	}
	var rows [][]string
	for _, l := range strings.Split(strings.TrimRight(out.String(), "\n"), "\n") {
		if l != "" {
			rows = append(rows, strings.Split(l, "\t"))
		}
	}
	return rows, nil
}

// clickHouseUser runs a JobDBUser for a ClickHouse part.
func (r *Reconciler) clickHouseUser(ctx context.Context, j proto.Job, res proto.JobResult, fail func(string) proto.JobResult) proto.JobResult {
	u := j.DBUser
	switch {
	case !chUserRe.MatchString(u.User) || u.User == proto.ClickHouseOwner || u.User == "default":
		return fail("The user's name is not one Stackstead makes.")
	case u.Op != proto.DBUserDrop && !passwordRe.MatchString(u.Password):
		return fail("The password is not one Stackstead makes.")
	case u.Op != proto.DBUserDrop && len(u.Databases) == 0:
		return fail("The user's link names no database.")
	}
	for _, d := range u.Databases {
		if !chDBRe.MatchString(d) || proto.ClickHouseSystemDatabase(d) {
			return fail("The database name " + d + " is not one Stackstead writes into commands.")
		}
	}
	if app, _, held := r.underLease(u.Database.ServiceID); held && (u.Op == proto.DBUserMake || u.Op == proto.DBUserEnsure) {
		return fail(app + " is moving; its database users are left as they are until the move ends.")
	}
	switch u.Op {
	case proto.DBUserProve:
		return r.proveClickHouseUser(ctx, j, res, fail)
	case proto.DBUserMake, proto.DBUserEnsure, proto.DBUserDrop:
	default:
		return fail("This user job is not done for ClickHouse yet.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail(proto.DBUserNoContainers)
	}
	name, err := r.runningContainer(ctx, u.Database.ServiceID)
	if err != nil {
		return fail(proto.DBUserNotRunning + ", so its users cannot be changed now.")
	}
	if !waitClickHouse(ctx, ex, name) {
		res.DBUser.Starting = true
		return fail(ClickHouseStartingWords)
	}
	hide := func(s string) string {
		if u.Password == "" {
			return s
		}
		return strings.ReplaceAll(s, u.Password, "…")
	}
	run := execIn(ex, name)
	if u.Op == proto.DBUserDrop {
		// Its sessions end first, then the user goes. Its database stays:
		// it holds the app's data.
		_, _ = run(ctx, chClient("-q", "KILL QUERY WHERE user = '"+u.User+"' ASYNC"), nil, io.Discard)
		if se, err := run(ctx, chClient("-q", "DROP USER IF EXISTS "+u.User), nil, io.Discard); err != nil {
			return fail("The user could not be removed: " + chError(se, err))
		}
		return res
	}
	if u.Op == proto.DBUserMake && !u.KeptDatabases {
		// A new link's database must be new: one already there may hold
		// another app's data, and is never granted. Its name is taken, as a
		// user's is, and the app's user and database take the next.
		q := make([]string, len(u.Databases))
		for i, d := range u.Databases {
			q[i] = "'" + d + "'"
		}
		rows, err := chQuery(ctx, run, "SELECT name FROM system.databases WHERE name IN ("+strings.Join(q, ", ")+") ORDER BY name")
		if err != nil {
			return fail("Its databases could not be listed: " + err.Error())
		}
		if len(rows) > 0 {
			res.OK, res.DBUser.Taken = false, true
			res.Message = "A database named " + rows[0][0] + " already exists."
			return res
		}
	}
	if se, err := run(ctx, chClient(), strings.NewReader(chUserSQL(u.Op, u.User, u.Password, u.Databases, u.KeptDatabases)), io.Discard); err != nil {
		if u.Op == proto.DBUserMake && chTaken(se) {
			res.OK, res.DBUser.Taken = false, true
			res.Message = "A user named " + u.User + " already exists in the database."
			return res
		}
		return fail(hide(chError(se, err)))
	}
	return res
}

// proveClickHouseUser signs in with the user from the app's network, as the
// app would, to the first of its databases, and checks who it signed in as.
func (r *Reconciler) proveClickHouseUser(ctx context.Context, j proto.Job, res proto.JobResult, fail func(string) proto.JobResult) proto.JobResult {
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
	if ex, ok := r.Driver.(ContainerExec); ok {
		if name, err := r.runningContainer(ctx, u.Database.ServiceID); err != nil || !waitClickHouse(ctx, ex, name) {
			res.DBUser.Starting = true
			return fail(ClickHouseStartingWords)
		}
	}
	db := u.Databases[0]
	probe := proto.DesiredService{ID: app.ID, Name: app.Name + "-signin", Network: app.Network, MemoryBytes: 256 << 20,
		Files: []proto.File{{Path: proto.ClickHouseClientFile, Content: []byte(proto.ClickHouseClientConfig(u.User, u.Password)), Mode: 0o600}}}
	out, code, err := r.Driver.Exec(ctx, dbs.Image, probe, []string{"clickhouse-client", "--host", u.Host, "--port", strconv.Itoa(proto.ClickHouseNativePort),
		"--connect_timeout", "10", "--database", db, "--format", "TabSeparated", "-q", "SELECT currentUser(), currentDatabase()"}, ProofTimeout)
	out = strings.TrimSpace(strings.ReplaceAll(out, u.Password, "…"))
	switch {
	case err != nil:
		return fail(proto.DBUserCouldNotTry + " " + strings.ReplaceAll(err.Error(), u.Password, "…"))
	case code != 0:
		return fail(chSignInWords(lastLines(out, 2)))
	case lastLines(out, 1) != u.User+"\t"+db:
		return fail("It signed in, but as " + out + ".")
	}
	return res
}

// chSignInWords say why a sign-in failed, from the client's own words,
// which follow in brackets.
func chSignInWords(out string) string {
	low := strings.ToLower(out)
	var why string
	switch {
	case strings.Contains(low, "authentication_failed"), strings.Contains(low, "authentication failed"):
		why = "The database did not accept the user or its password."
	case strings.Contains(low, "unknown_database"), strings.Contains(low, "database") && strings.Contains(low, "does not exist"):
		why = "The database itself was not found."
	case strings.Contains(low, "access_denied"), strings.Contains(low, "not enough privileges"):
		why = "The user may not use its database."
	case strings.Contains(low, "dns_error"), strings.Contains(low, "not found address"), strings.Contains(low, "host not found"):
		why = "The database's name was not found on the app's private network."
	case strings.Contains(low, "connection refused"), strings.Contains(low, "network_error"), strings.Contains(low, "timeout"):
		why = "The database did not answer on the app's private network."
	default:
		why = "It could not sign in."
	}
	if out == "" {
		return why
	}
	return why + " (" + out + ")"
}
