// Each linked app's own PostgreSQL user (Phase 9 database tools, design
// 5.4), on the database's server. Making, putting back and removing run as
// the database's owner user inside its container; the password goes in as
// a SCRAM verifier made here, so even a statement PostgreSQL writes to its
// log on an error holds no password. The proof signs in as the app would:
// from a short-lived copy of the database's own image on the app's private
// network, with the password in a file inside that copy, never in its
// settings or command.
package agent

import (
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"io"
	"regexp"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Names and passwords a user job accepts as they are: they go into SQL and
// files without quoting beyond what is written here.
var (
	userNameRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,62}$`)
	pgIdentRe  = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,62}$`)
	passwordRe = regexp.MustCompile(`^[A-Za-z0-9]{16,128}$`)
	hostRe     = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
)

// ProofTimeout is how long signing in may take.
const ProofTimeout = 30 * time.Second

// How long a user job waits for PostgreSQL to take connections, and how
// often it asks. A new database's image starts a temporary server that only
// answers on its socket while it sets itself up, and a restart leaves a gap
// too: a user job in that time fails for a reason that is gone a moment
// later (#909). Variables so tests can shorten them.
var (
	dbReadyFor   = 60 * time.Second
	dbReadyEvery = 2 * time.Second
)

// StartingUpWords say that a user job found PostgreSQL not taking
// connections yet.
const StartingUpWords = "PostgreSQL is still starting up, so nothing was tried. Stackstead tries again in a minute."

// waitPostgres waits until PostgreSQL in container name takes connections
// over TCP (127.0.0.1), as the real server does and the image's temporary
// setup server does not. It reports false when it did not within dbReadyFor.
func waitPostgres(ctx context.Context, ex ContainerExec, name, owner, db string) bool {
	deadline := time.Now().Add(dbReadyFor)
	for {
		if _, err := ex.ExecIn(ctx, name, []string{"pg_isready", "-q", "-h", "127.0.0.1", "-p", "5432", "-U", owner, "-d", db}, nil, io.Discard); err == nil {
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

// signInWords say why a sign-in failed, in plain words, from psql's own
// output, which follows in brackets for anyone who wants it.
func signInWords(out string) string {
	low := strings.ToLower(out)
	var why string
	switch {
	case strings.Contains(low, "password authentication failed"):
		why = "The database did not accept the user's password."
	case strings.Contains(low, "role") && strings.Contains(low, "does not exist"):
		why = "The database has no such user."
	case strings.Contains(low, "no pg_hba.conf entry"):
		why = "The database does not let this user in from the app's network."
	case strings.Contains(low, "could not translate host name"), strings.Contains(low, "name or service not known"), strings.Contains(low, "temporary failure in name resolution"):
		why = "The database's name was not found on the app's private network."
	case strings.Contains(low, "connection refused"), strings.Contains(low, "timeout expired"), strings.Contains(low, "no route to host"), strings.Contains(low, "starting up"):
		why = "The database did not answer on the app's private network."
	case strings.Contains(low, "database") && strings.Contains(low, "does not exist"):
		why = "The database itself was not found."
	default:
		why = "psql could not sign in."
	}
	if out == "" {
		return why
	}
	return why + " (" + out + ")"
}

// scramVerifier is what PostgreSQL keeps for password under SCRAM-SHA-256
// (RFC 5802, 7677), so the password itself never reaches the database.
func scramVerifier(password string) (string, error) {
	const iter = 4096
	salt := make([]byte, 16)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	salted, err := pbkdf2.Key(sha256.New, password, salt, iter, sha256.Size)
	if err != nil {
		return "", err
	}
	mac := func(key []byte, msg string) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte(msg))
		return h.Sum(nil)
	}
	stored := sha256.Sum256(mac(salted, "Client Key"))
	b := base64.StdEncoding.EncodeToString
	return fmt.Sprintf("SCRAM-SHA-256$%d:%s$%s:%s", iter, b(salt), b(stored[:]), b(mac(salted, "Server Key"))), nil
}

// DataRole is the role that owns an app's tables: owner plus "_data". The
// owner is the image's bootstrap user, a superuser; each part's user acts as
// this role instead, which is not, so no part is a superuser (#740) while
// every part still works on the same tables.
func DataRole(owner string) string { return owner + "_data" }

// dataRoleSQL makes the data role and gives it what the owner had made in
// db: its tables, views, sequences, functions, types and schemas, and the
// database itself. Run on every make and ensure, so tables a restore brings
// back (owned by the owner again) are moved too; a second run does nothing.
func dataRoleSQL(owner, db string) string {
	d, o := `"`+DataRole(owner)+`"`, owner
	return `/* stackstead */ do $ss$ begin
  if not exists (select 1 from pg_roles where rolname = '` + DataRole(owner) + `') then
    create role ` + d + ` nologin nosuperuser nocreatedb nocreaterole noreplication nobypassrls;
  end if;
end $ss$;
/* stackstead */ do $ss$ declare r record; begin
  for r in select n.nspname, n.oid from pg_namespace n
    where pg_get_userbyid(n.nspowner) = '` + o + `' and n.nspname not in ('information_schema') and n.nspname not like 'pg\_%'
  loop
    execute format('alter schema %I owner to %I', r.nspname, '` + DataRole(owner) + `');
  end loop;
  for r in select n.nspname, c.relname, c.relkind from pg_class c join pg_namespace n on n.oid = c.relnamespace
    where pg_get_userbyid(c.relowner) = '` + o + `' and n.nspname not in ('information_schema') and n.nspname not like 'pg\_%'
      and c.relkind in ('r', 'p', 'v', 'm', 'S', 'f')
      and not exists (select 1 from pg_depend dp where dp.objid = c.oid and dp.classid = 'pg_class'::regclass and dp.deptype in ('a', 'i', 'e'))
  loop
    execute format('alter %s %I.%I owner to %I',
      case r.relkind when 'S' then 'sequence' when 'v' then 'view' when 'm' then 'materialized view' when 'f' then 'foreign table' else 'table' end,
      r.nspname, r.relname, '` + DataRole(owner) + `');
  end loop;
  for r in select p.oid::regprocedure as sig, p.prokind from pg_proc p join pg_namespace n on n.oid = p.pronamespace
    where pg_get_userbyid(p.proowner) = '` + o + `' and n.nspname not in ('information_schema') and n.nspname not like 'pg\_%'
      and not exists (select 1 from pg_depend dp where dp.objid = p.oid and dp.classid = 'pg_proc'::regclass and dp.deptype = 'e')
  loop
    execute format('alter %s %s owner to %I', case r.prokind when 'p' then 'procedure' when 'a' then 'aggregate' else 'function' end, r.sig, '` + DataRole(owner) + `');
  end loop;
  for r in select t.oid::regtype as typ from pg_type t join pg_namespace n on n.oid = t.typnamespace
    where pg_get_userbyid(t.typowner) = '` + o + `' and n.nspname not in ('information_schema') and n.nspname not like 'pg\_%'
      and (t.typtype in ('e', 'd') or (t.typtype = 'c' and (select relkind from pg_class where oid = t.typrelid) = 'c'))
      and not exists (select 1 from pg_depend dp where dp.objid = t.oid and dp.classid = 'pg_type'::regclass and dp.deptype = 'e')
  loop
    execute format('alter type %s owner to %I', r.typ, '` + DataRole(owner) + `');
  end loop;
end $ss$;
/* stackstead */ alter database "` + db + `" owner to ` + d + `;
`
}

// userSQL is the script for a make, ensure or drop of user, as owner, on db.
func userSQL(op, user, owner, db, verifier string) string {
	u, o, d := `"`+user+`"`, `"`+owner+`"`, `"`+DataRole(owner)+`"`
	// Each part's user acts as the data role; one an earlier helper made a
	// member of the owner (a superuser) loses that (#740). The revoke runs
	// only when the membership exists: PostgreSQL 16+ warns about a revoke
	// that finds none, and a user made just now never had it (#1804).
	acts := `/* stackstead */ grant ` + d + ` to ` + u + `;
/* stackstead */ do $ss$ begin
  if exists (select 1 from pg_auth_members m join pg_roles r on r.oid = m.roleid join pg_roles x on x.oid = m.member
    where r.rolname = '` + owner + `' and x.rolname = '` + user + `') then
    execute 'revoke ` + o + ` from ` + u + `';
  end if;
end $ss$;
/* stackstead */ alter role ` + u + ` set role = '` + DataRole(owner) + `';
`
	switch op {
	case proto.DBUserMake:
		return dataRoleSQL(owner, db) + `/* stackstead */ create role ` + u + ` login password '` + verifier + `';
` + acts
	case proto.DBUserEnsure:
		return dataRoleSQL(owner, db) + `/* stackstead */ do $ss$ begin
  if exists (select 1 from pg_roles where rolname = '` + user + `') then
    alter role ` + u + ` with login password '` + verifier + `';
  else
    create role ` + u + ` login password '` + verifier + `';
  end if;
end $ss$;
` + acts
	}
	return `/* stackstead */ do $ss$ begin
  if exists (select 1 from pg_roles where rolname = '` + user + `') then
    perform pg_terminate_backend(pid) from pg_stat_activity where usename = '` + user + `';
    execute 'reassign owned by ` + u + ` to ` + o + `';
    execute 'drop owned by ` + u + `';
    execute 'drop role ` + u + `';
  end if;
end $ss$;
`
}

// dbUser runs a JobDBUser.
func (r *Reconciler) dbUser(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true, DBUser: &proto.DBUserResult{}}
	fail := func(msg string) proto.JobResult {
		res.OK, res.Message, res.DBUser.Error = false, msg, msg
		return res
	}
	u := j.DBUser
	if u != nil && proto.MySQLLike(u.Database.Engine) {
		return r.mysqlUser(ctx, j, res, fail)
	}
	if u == nil || u.Database.Engine != "postgres" {
		return fail("Only a PostgreSQL, MariaDB or MySQL database has users of its own.")
	}
	owner, db := u.Database.PGUser(), u.Database.PGName()
	switch {
	case !userNameRe.MatchString(u.User) || u.User == owner:
		return fail("The user's name is not one Stackstead makes.")
	case !pgIdentRe.MatchString(owner) || !pgIdentRe.MatchString(db):
		return fail("The database's owner user or name has characters Stackstead does not write into commands.")
	case u.Op != proto.DBUserDrop && u.Op != proto.DBUserGive && !passwordRe.MatchString(u.Password):
		return fail("The password is not one Stackstead makes.")
	}
	// Under a move's quiet time the part users stay out of the data role:
	// an ensure would put them back in, whoever sends it.
	if app, _, held := r.underLease(u.Database.ServiceID); held && (u.Op == proto.DBUserMake || u.Op == proto.DBUserEnsure) {
		return fail(app + " is moving; its database users are left as they are until the move ends.")
	}
	switch u.Op {
	case proto.DBUserProve:
		return r.proveUser(ctx, j, res, fail)
	case proto.DBUserProveCopy:
		return r.proveOnCopy(ctx, j, res, fail)
	case proto.DBUserMake, proto.DBUserEnsure, proto.DBUserDrop, proto.DBUserGive:
	default:
		return fail("Unknown user job: " + u.Op + ".")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	name, err := r.runningContainer(ctx, u.Database.ServiceID)
	if err != nil {
		return fail("The database is not running, so its users cannot be changed now.")
	}
	if !waitPostgres(ctx, ex, name, owner, db) {
		res.DBUser.Starting = true
		return fail(StartingUpWords)
	}
	if u.Op == proto.DBUserGive {
		if err := giveToDataRole(ctx, execIn(ex, name), u.User, owner, u.Database.PGAll()); err != nil {
			return fail("What " + u.User + " owns could not be given to the data role " + err.Error())
		}
		return res
	}
	var verifier string
	if u.Op != proto.DBUserDrop {
		if verifier, err = scramVerifier(u.Password); err != nil {
			return fail("Could not prepare the password: " + err.Error())
		}
	}
	// The part's other databases (#733): what the user owns there goes
	// first, as a role that owns anything anywhere cannot be removed.
	if u.Op == proto.DBUserDrop {
		if err := pgUserExtras(ctx, execIn(ex, name), u.Op, u.User, owner, db, u.Database.Also); err != nil {
			return fail(err.Error())
		}
	}
	se, err := ex.ExecIn(ctx, name, []string{"psql", "-X", "-q", "-U", owner, "-d", db, "-v", "ON_ERROR_STOP=1", "-f", "-"},
		strings.NewReader(userSQL(u.Op, u.User, owner, db, verifier)), io.Discard)
	if err != nil {
		words := pgError(se, err)
		if u.Op == proto.DBUserMake && strings.Contains(words, "already exists") {
			res.OK, res.DBUser.Taken = false, true
			res.Message = "A user named " + u.User + " already exists in the database."
			return res
		}
		return fail(strings.ReplaceAll(words, verifier, "…"))
	}
	// And in the other databases, what the owner made there goes to the
	// data role, as in the main one.
	if u.Op != proto.DBUserDrop {
		if err := pgUserExtras(ctx, execIn(ex, name), u.Op, u.User, owner, db, u.Database.Also); err != nil {
			return fail(err.Error())
		}
	}
	return res
}

// dbMake runs a JobDBMake: another database in a running PostgreSQL part.
func (r *Reconciler) dbMake(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(msg string) proto.JobResult {
		res.OK, res.Message = false, msg
		return res
	}
	m := j.DBMake
	if m == nil || m.Database.Engine != "postgres" {
		return fail("Only a PostgreSQL part holds more than one database.")
	}
	// A database made during a move's quiet time would be on A only: the
	// copy B gets was taken before it (#1397 item 3).
	if app, to, held := r.underLease(m.Database.ServiceID); held {
		return fail(app + " is moving to " + to + ". Databases can be added again once the move ends.")
	}
	ex, ok := r.Driver.(ContainerExec)
	if !ok {
		return fail("This helper cannot reach into containers.")
	}
	name, err := r.runningContainer(ctx, m.Database.ServiceID)
	if err != nil {
		return fail("The database is not running, so nothing could be made in it now.")
	}
	owner, db := m.Database.PGUser(), m.Database.PGName()
	if !waitPostgres(ctx, ex, name, owner, db) {
		return fail(StartingUpWords)
	}
	if err := pgMakeDatabase(ctx, execIn(ex, name), owner, db, m.Name); err != nil {
		return fail("The database " + m.Name + " could not be made: " + err.Error())
	}
	return res
}

// proveUser signs in with the user from the app's network, as the app would.
func (r *Reconciler) proveUser(ctx context.Context, j proto.Job, res proto.JobResult, fail func(string) proto.JobResult) proto.JobResult {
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
		return fail("The app is not on this server yet, so it could not sign in. It is tried again after its deploy.")
	case dbs == nil || dbs.Image == "":
		return fail("The database is not on this server yet.")
	case app.Network == "":
		return fail("The app has no private network to sign in from.")
	}
	db := u.Database.PGName()
	if ex, ok := r.Driver.(ContainerExec); ok {
		if name, err := r.runningContainer(ctx, u.Database.ServiceID); err != nil || !waitPostgres(ctx, ex, name, u.Database.PGUser(), db) {
			res.DBUser.Starting = true
			return fail(StartingUpWords)
		}
	}
	pgpass := fmt.Sprintf("%s:5432:%s:%s:%s\n", u.Host, db, u.User, u.Password)
	probe := proto.DesiredService{ID: app.ID, Name: app.Name + "-signin", Network: app.Network, MemoryBytes: 64 << 20,
		Env:   map[string]string{"PGPASSFILE": "/tmp/stackstead.pgpass", "PGCONNECT_TIMEOUT": "10"},
		Files: []proto.File{{Path: "/tmp/stackstead.pgpass", Content: []byte(pgpass), Mode: 0o600}}}
	out, code, err := r.Driver.Exec(ctx, dbs.Image, probe,
		[]string{"psql", "-X", "-w", "-tA", "-F", " ", "-h", u.Host, "-p", "5432", "-U", u.User, "-d", db, "-c", proofSQL}, ProofTimeout)
	out = strings.TrimSpace(strings.ReplaceAll(out, u.Password, "…"))
	switch {
	case err != nil:
		return fail("Could not try signing in: " + strings.ReplaceAll(err.Error(), u.Password, "…"))
	case code != 0:
		return fail(signInWords(lastLines(out, 2)))
	case !proofAnswerOK(out, u.User, u.Database.PGUser()):
		return fail("It signed in, but as " + out + ".")
	}
	return res
}

// proofSQL is what the sign-in proof asks the database: who signed in and who
// the session acts as, one answer separated by a space (psql -F " ").
const proofSQL = "/* stackstead */ select session_user, current_user"

// proofAnswerOK reads the proof's answer "session_user current_user". The
// sign-in must be the app's own user (session_user), and it must act as
// itself, the owner or the data role: since #740 every session of an app's
// user runs "set role" to the data role, so current_user alone is never the
// user and the proof used to fail for every app (#1093).
func proofAnswerOK(out, user, owner string) bool {
	f := strings.Fields(out)
	if len(f) != 2 || f[0] != user {
		return false
	}
	return f[1] == user || f[1] == owner || f[1] == DataRole(owner)
}

// proveOnCopy signs in with the user to a restore's copy from a short-lived
// container on the copy's own network, by the address the app will use
// there, and writes as the data role in a transaction it rolls back (a
// move's step 6, #546): the network path, the address, pg_hba and the
// data role's rights are tried as the app will use them, before any app
// runs there, and nothing is left.
func (r *Reconciler) proveOnCopy(ctx context.Context, j proto.Job, res proto.JobResult, fail func(string) proto.JobResult) proto.JobResult {
	u := j.DBUser
	if !hostRe.MatchString(u.Host) {
		return fail("The database's name on the copy's network is not one Stackstead makes.")
	}
	r.mu.Lock()
	var dbs *proto.DesiredService
	for i := range r.desired.Services {
		if s := r.desired.Services[i]; s.ID == u.Database.ServiceID {
			dbs = &s
		}
	}
	r.mu.Unlock()
	switch {
	case dbs == nil || dbs.Image == "":
		return fail("The database's copy is not on this server.")
	case dbs.Network == "":
		return fail("The database's copy has no network to sign in from.")
	}
	owner, db := u.Database.PGUser(), u.Database.PGName()
	if ex, ok := r.Driver.(ContainerExec); ok {
		if name, err := r.runningContainer(ctx, u.Database.ServiceID); err != nil || !waitPostgres(ctx, ex, name, owner, db) {
			res.DBUser.Starting = true
			return fail(StartingUpWords)
		}
	}
	pgpass := fmt.Sprintf("%s:5432:%s:%s:%s\n", u.Host, db, u.User, u.Password)
	probe := proto.DesiredService{ID: dbs.ID, Name: dbs.Name + "-signin", Network: dbs.Network, MemoryBytes: 64 << 20,
		Env:   map[string]string{"PGPASSFILE": "/tmp/stackstead.pgpass", "PGCONNECT_TIMEOUT": "10"},
		Files: []proto.File{{Path: "/tmp/stackstead.pgpass", Content: []byte(pgpass), Mode: 0o600}}}
	out, code, err := r.Driver.Exec(ctx, dbs.Image, probe,
		[]string{"psql", "-X", "-w", "-q", "-tA", "-v", "ON_ERROR_STOP=1", "-h", u.Host, "-p", "5432", "-U", u.User, "-d", db, "-c", copyProofSQL(owner)}, ProofTimeout)
	out = strings.TrimSpace(strings.ReplaceAll(out, u.Password, "…"))
	switch {
	case err != nil:
		return fail("Could not try signing in: " + strings.ReplaceAll(err.Error(), u.Password, "…"))
	case code != 0:
		return fail(signInWords(lastLines(out, 2)))
	case lastLines(out, 1) != u.User:
		return fail("It signed in, but as " + out + ".")
	}
	return res
}

// copyProofSQL is the copy proof: as the data role, make a table, write a
// row, read who signed in, and roll it all back.
func copyProofSQL(owner string) string {
	return "/* stackstead */ begin; set local role " + DataRole(owner) + "; create temp table stackstead_proof (x int); " +
		"insert into stackstead_proof values (1); select session_user; rollback;"
}
