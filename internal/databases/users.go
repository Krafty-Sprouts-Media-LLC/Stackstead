// Each linked app its own PostgreSQL user, and the proof (Phase 9 database
// tools, design 5.4). Every minute the control server:
//
//   - makes a user for each app linked to a running PostgreSQL database that
//     has none (named by UserName, a made password sealed like the other
//     secrets), unless the app set its own address: then nothing is made or
//     moved;
//   - proves each user once an hour: the helper signs in with it from the
//     app's own private network. A failure puts the user back (made again,
//     its password set) and tries once more; if it still fails, an alert
//     says the app cannot reach its database, and it clears when a proof
//     passes;
//   - removes the user of a link that went away, once the app no longer
//     runs with it (its next deploy, or it stopped or was deleted).
//
// An app's address carries its own user once that user was made and proved,
// and, for a deploy, once it was made unless its proof failed for a real
// reason (see ownUser); until then, and for its running copies until their
// next deploy, the shared owner user keeps working. Stackstead's own work (backups,
// snapshots, restores, the tunnel, Look inside) keeps the owner user.
package databases

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// KindSignIn is the alert of an app that cannot sign in to its database.
const KindSignIn = alerts.KindDatabaseSignIn

// ProveEvery is how often each user's sign-in is proved.
const ProveEvery = time.Hour

// proveAgainAfter is how soon a failed proof is tried again.
const proveAgainAfter = 5 * time.Minute

// userJobWait is how long one user job may take on the server.
const userJobWait = 2 * time.Minute

func userAAD(id uuid.UUID) string { return "database_users:" + id.String() }

// AppUser is a user Stackstead made for an app in a database. Its password
// is never part of it.
type AppUser struct {
	ID         uuid.UUID  `json:"id"`
	DatabaseID uuid.UUID  `json:"databaseId"`
	ServiceID  *uuid.UUID `json:"serviceId"`
	Name       string     `json:"name"`
	Active     bool       `json:"active"`
	MadeAt     *time.Time `json:"madeAt"`
	ProofAt    *time.Time `json:"proofAt"`
	ProvedAt   *time.Time `json:"provedAt"`
	ProofError string     `json:"proofError,omitempty"`
	UnlinkedAt *time.Time `json:"unlinkedAt"`
}

const userCols = `id, database_id, service_id, name, active, made_at, proof_at, proved_at, proof_error, unlinked_at`

func scanUser(r pgx.Row) (AppUser, error) {
	var u AppUser
	err := r.Scan(&u.ID, &u.DatabaseID, &u.ServiceID, &u.Name, &u.Active, &u.MadeAt, &u.ProofAt, &u.ProvedAt, &u.ProofError, &u.UnlinkedAt)
	return u, err
}

// UsersOf lists the users Stackstead made in a database, by name.
func UsersOf(ctx context.Context, q db.Querier, wsID, databaseID uuid.UUID) ([]AppUser, error) {
	rows, err := q.Query(ctx, `select `+userCols+` from database_users where workspace_id = $1 and database_id = $2 order by name`, wsID, databaseID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AppUser, error) { return scanUser(r) })
}

// ownUser is the user an app's address carries for a database, with its
// password: the app's own once made and proved, else ok is false and the
// owner user is used. proved says the own user has signed in from the app's
// network; a deploy's trusted user may not have (#1869).
//
// A deploy (ctx marks it with TrustForDeploy) also takes a user that is made
// but not proved, as the proof cannot pass before the app's first switch
// (#1825), unless its proof failed for a real reason: the owner would have
// worked where such a user fails (#1868). What it takes:
//   - a user never tried, or whose only proof error says the proof tested
//     nothing (proto.DBUserProofUntested: the app or database not on the
//     server yet, no private network, the helper's command failing): it is
//     not broken.
//     That holds for every deploy until the minute's loop proves it, so a
//     redeploy in that window keeps the app's own user too (#1867);
//   - for a part never deployed, any unproved user: the minute's loop made
//     it while the app was not on the server, so no proof could pass.
func ownUser(ctx context.Context, q db.Querier, box *secrets.Box, wsID, databaseID, appID uuid.UUID) (name, password string, ok, proved bool, err error) {
	var id uuid.UUID
	var sealed []byte
	inDeploy := TrustsForDeploy(ctx)
	err = q.QueryRow(ctx, `select id, name, password_sealed, proved_at is not null from database_users where workspace_id = $1 and database_id = $2
		and service_id = $3 and active and made_at is not null and unlinked_at is null
		and (proved_at is not null or ($4 and (proof_error = '' or proof_error like any ($5)
			or exists (select 1 from services a where a.id = $3 and a.live_settings is null))))`,
		wsID, databaseID, appID, inDeploy, untestedLike()).Scan(&id, &name, &sealed, &proved)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", "", false, false, nil
	}
	if err != nil {
		return "", "", false, false, err
	}
	pw, err := box.Open(sealed, userAAD(id))
	if err != nil {
		return "", "", false, false, err
	}
	return name, string(pw), true, proved, nil
}

// untestedLike is proto.DBUserProofUntested as patterns for a SQL like.
func untestedLike() []string {
	var out []string
	for _, p := range proto.DBUserProofUntestedPrefixes() {
		out = append(out, strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(p)+"%")
	}
	return out
}

type trustKey struct{}

// TrustForDeploy marks ctx as a deploy's: for it, an app's PostgreSQL user
// that is made but not proved counts as the app's own, unless its proof
// failed for a real reason (see ownUser). The agent proves from the app's
// network, which exists only once the app is in the server's desired list, at
// its first switch; the deploy's release step and start come before (#1825).
// The minute's loop proves the user after the switch.
func TrustForDeploy(ctx context.Context) context.Context {
	return context.WithValue(ctx, trustKey{}, true)
}

// TrustsForDeploy says whether TrustForDeploy marked ctx.
func TrustsForDeploy(ctx context.Context) bool {
	v, _ := ctx.Value(trustKey{}).(bool)
	return v
}

// SetsOwnAddress reports whether an app set the variable key itself (for
// the app, or for every part of its environment): then Stackstead fills in
// nothing there and makes no user for it.
func SetsOwnAddress(ctx context.Context, q db.Querier, wsID, appID uuid.UUID, key string) (bool, error) {
	var own bool
	err := q.QueryRow(ctx, `select exists (select 1 from variables v join services s on s.environment_id = v.environment_id
		where s.id = $2 and v.workspace_id = $1 and v.name = $3 and (v.service_id = s.id or v.service_id is null)
		and (v.next is not null or v.live is not null))`, wsID, appID, key).Scan(&own)
	return own, err
}

// OwnAddress says whether app sets its own address for the database (the
// variable Stackstead would fill): Stackstead then leaves its user alone
// and cannot tell which user it signs in as.
func OwnAddress(ctx context.Context, q db.Querier, wsID, databaseID, appID uuid.UUID) (bool, error) {
	key, err := addressKey(ctx, q, wsID, databaseID, appID)
	if err != nil {
		return false, err
	}
	return SetsOwnAddress(ctx, q, wsID, appID, key)
}

// addressKey is the variable a database's address goes in for an app: the
// first linked PostgreSQL, MariaDB or MySQL gets DATABASE_URL, the others
// DATABASE_URL_<NAME>; a ClickHouse the same with CLICKHOUSE_URL (as
// Automatic fills them in).
func addressKey(ctx context.Context, q db.Querier, wsID, databaseID, appID uuid.UUID) (string, error) {
	var engine string
	err := q.QueryRow(ctx, `select coalesce(settings->'database'->>'engine', '') from services where id = $1 and workspace_id = $2`, databaseID, wsID).Scan(&engine)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	base := cmpOr(baseVariable(engine), "DATABASE_URL")
	var same []string // the engines whose addresses go in the same variable
	for _, e := range userEngines {
		if baseVariable(e) == base {
			same = append(same, e)
		}
	}
	rows, err := q.Query(ctx, `select d.id, d.name from database_links l join services d on d.id = l.database_id
		where l.service_id = $1 and d.workspace_id = $2 and d.settings->'database'->>'engine' = any($3)
		order by l.created_at, d.name`, appID, wsID, same)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	first := true
	for rows.Next() {
		var id uuid.UUID
		var name string
		if err := rows.Scan(&id, &name); err != nil {
			return "", err
		}
		if id == databaseID {
			if first {
				return base, nil
			}
			return base + "_" + strings.ToUpper(strings.ReplaceAll(name, "-", "_")), nil
		}
		first = false
	}
	return base, rows.Err()
}

// Jobs sends a job to a server's helper and waits for its answer.
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// Alerter opens and resolves alerts.
type Alerter interface {
	Raise(ctx context.Context, a alerts.Alert) error
	Clear(ctx context.Context, ws *uuid.UUID, kind string, subject uuid.UUID) error
}

// Users makes, proves and removes apps' own users.
type Users struct {
	Pool   *pgxpool.Pool
	Box    *secrets.Box
	Reg    *actions.Registry
	Jobs   Jobs
	Alerts Alerter
	// Restart deploys an app's part again with its variables read again,
	// for a password change.
	Restart Restarter
	Now     func() time.Time
	Logf    func(string, ...any)

	makersMu sync.Mutex
	makers   map[string]chan struct{} // closed when that maker is done
}

func (u *Users) now() time.Time {
	if u.Now != nil {
		return u.Now()
	}
	return time.Now()
}

func (u *Users) logf(format string, args ...any) {
	if u.Logf != nil {
		u.Logf(format, args...)
	}
}

// Run does Tick every minute until ctx ends.
func (u *Users) Run(ctx context.Context) {
	t := time.NewTicker(time.Minute)
	defer t.Stop()
	for {
		if err := u.Tick(ctx); err != nil && ctx.Err() == nil {
			u.logf("database users: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick makes the users that are missing, proves the ones due, and removes
// the ones no longer used.
func (u *Users) Tick(ctx context.Context) error {
	return errors.Join(u.makeMissing(ctx), u.proveDue(ctx), u.removeUnused(ctx))
}

// target is a database and app pair, with what a job needs.
type target struct {
	ws, dbID, appID, server uuid.UUID
	project                 uuid.UUID
	appName, partName       string
	dbName                  string
	ref                     proto.DBRef
}

func (u *Users) system(ws uuid.UUID, in any) actions.Call {
	return actions.Call{Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead", Role: tenancy.RoleOwner}, WorkspaceID: ws, Input: raw(in)}
}

// targetOf reads what a job on databaseID for appID needs.
func (u *Users) targetOf(ctx context.Context, ws, databaseID, appID uuid.UUID) (target, error) {
	t := target{ws: ws, dbID: databaseID, appID: appID}
	var raw []byte
	err := u.Pool.QueryRow(ctx, `select d.name, d.settings->'database', e.server_id, p.id, p.name, coalesce(s.name, '')
		from services d join environments e on e.id = d.environment_id join projects p on p.id = e.project_id
		left join services s on s.id = $3
		where d.workspace_id = $1 and d.id = $2`, ws, databaseID, appID).Scan(&t.dbName, &raw, &t.server, &t.project, &t.appName, &t.partName)
	if err != nil {
		return t, err
	}
	var d Settings
	if err := json.Unmarshal(raw, &d); err != nil {
		return t, err
	}
	t.ref = *Ref(databaseID.String(), d)
	return t, nil
}

// userName is the name a new user of t takes: within MySQL's length and
// rules for MariaDB and MySQL (#96), PostgreSQL's otherwise.
func (t target) userName(taken func(string) bool) string {
	if OwnDatabaseEach(t.ref.Engine) {
		return MySQLUserName(t.appName, t.partName, taken)
	}
	return UserName(t.appName, t.partName, taken)
}

// job runs one user job and gives its answer, or the reason it failed.
func (u *Users) job(ctx context.Context, t target, j proto.DBUserJob) (proto.DBUserResult, error) {
	// No user job reaches a database a move has locked (#546), whoever
	// asks: a make or an ensure would give a part back the writes the
	// quiet time took. The move sends its own to the new server.
	if l, err := moves.OfServices(ctx, u.Pool, t.dbID); err != nil {
		return proto.DBUserResult{}, err
	} else if l != nil {
		return proto.DBUserResult{}, heldError(l.Say(HeldWords))
	}
	j.Database = t.ref
	// A MariaDB or MySQL user is granted on the databases its link holds
	// (#96, section 3); a new link's is named for its user.
	if OwnDatabaseEach(t.ref.Engine) && len(j.Databases) == 0 && t.appID != uuid.Nil && j.Op != proto.DBUserDrop {
		dbs, err := linkDatabases(ctx, u.Pool, t.dbID, t.appID)
		if err != nil {
			return proto.DBUserResult{}, err
		}
		if len(dbs) == 0 {
			if _, err := u.Pool.Exec(ctx, `update database_links l set databases = array[x.name] from database_users x
				where l.database_id = $1 and l.service_id = $2 and l.databases = '{}' and x.database_id = l.database_id
				and x.service_id = l.service_id and x.active`, t.dbID, t.appID); err != nil {
				return proto.DBUserResult{}, err
			}
			if dbs, err = linkDatabases(ctx, u.Pool, t.dbID, t.appID); err != nil {
				return proto.DBUserResult{}, err
			}
		}
		if len(dbs) == 0 {
			return proto.DBUserResult{}, errors.New("the app's link holds no database")
		}
		j.Databases = dbs
		// Kept when the link keeps them (a revive), or when the caller
		// says so (a password change's second user, on the app's own).
		var kept bool
		if err := u.Pool.QueryRow(ctx, `select databases_kept from database_links where database_id = $1 and service_id = $2`,
			t.dbID, t.appID).Scan(&kept); err != nil {
			return proto.DBUserResult{}, err
		}
		j.KeptDatabases = j.KeptDatabases || kept
	}
	jctx, cancel := context.WithTimeout(ctx, userJobWait+30*time.Second)
	defer cancel()
	res, err := u.Jobs.RunJob(jctx, t.server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBUser, DBUser: &j, Timeout: userJobWait}, nil)
	if err != nil {
		return proto.DBUserResult{}, errors.New("the server is not connected")
	}
	out := proto.DBUserResult{}
	if res.DBUser != nil {
		out = *res.DBUser
	}
	if !res.OK {
		if out.Starting {
			return out, errStarting
		}
		msg := cmpOr(out.Error, res.Message, "the helper could not do it; update the helper")
		return out, errors.New(strings.TrimSuffix(msg, "."))
	}
	return out, nil
}

// HeldWords say why a moving database's users are left alone.
const HeldWords = "Its database users are left as they are until the move ends."

// heldError is a user job not sent because a move has locked the database's
// environment. Like errStarting nothing was tried, so the loops try again
// later; its words say why.
type heldError string

func (e heldError) Error() string        { return string(e) }
func (e heldError) Is(target error) bool { return target == errStarting }

// errStarting is a job that found PostgreSQL not taking connections yet (a
// first start or a restart). Nothing was tried, so it is not a failure of
// the user: it is tried again on the next minute (#909).
var errStarting = errors.New("PostgreSQL is still starting up")

// raw is v as JSON, for an action's input.
func raw(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}

func cmpOr(s ...string) string {
	for _, x := range s {
		if x != "" {
			return x
		}
	}
	return ""
}

// password opens a user's password.
func (u *Users) password(ctx context.Context, id uuid.UUID) (string, error) {
	var sealed []byte
	if err := u.Pool.QueryRow(ctx, `select password_sealed from database_users where id = $1`, id).Scan(&sealed); err != nil {
		return "", err
	}
	pw, err := u.Box.Open(sealed, userAAD(id))
	return string(pw), err
}

// makeMissing makes a user for each linked app of a running database that
// has none, and finishes ones whose making did not finish.
func (u *Users) makeMissing(ctx context.Context) error {
	rows, err := u.Pool.Query(ctx, `select d.workspace_id, l.database_id, l.service_id from database_links l
		join services d on d.id = l.database_id join services s on s.id = l.service_id
		where d.settings->'database'->>'engine' = any($2) and d.status = 'running'
		and not exists (select 1 from database_users x where x.database_id = l.database_id and x.service_id = l.service_id
			and x.active and (x.made_at is not null or x.proof_at > $1))
		and `+moves.NotMovingSQL("d.environment_id")+` -- held until the move ends (#546)
		order by l.created_at`, u.now().Add(-proveAgainAfter), userEngines)
	if err != nil {
		return err
	}
	type pair struct{ ws, db, app uuid.UUID }
	var all []pair
	for rows.Next() {
		var p pair
		if err := rows.Scan(&p.ws, &p.db, &p.app); err != nil {
			rows.Close()
			return err
		}
		all = append(all, p)
	}
	rows.Close()
	var errs []error
	for _, p := range all {
		to, err := u.makeOne(ctx, p.ws, p.db, p.app, true)
		if err != nil {
			errs = append(errs, err)
		}
		// Said even when the proof after it failed: the user was made under
		// the new name, and later minutes find it made (#1660 review).
		if to != "" {
			// Made under another name than the app's address holds: the app
			// signs in only after a deploy, and that is said (#1463 item 11).
			u.sayNamedAgain(ctx, p.ws, p.db, p.app, to)
		}
	}
	return errors.Join(errs...)
}

// sayNamedAgain records in Activity that an app's user in a MariaDB or MySQL
// part was made as to, because the name its address holds was taken, so the
// app needs a deploy to sign in.
func (u *Users) sayNamedAgain(ctx context.Context, ws, dbID, appID uuid.UUID, to string) {
	var part, app string
	_ = u.Pool.QueryRow(ctx, `select (select name from services where id = $1), (select name from services where id = $2)`, dbID, appID).Scan(&part, &app)
	w := ws
	if err := activity.Insert(ctx, u.Pool, activity.Entry{WorkspaceID: &w, ActorKind: "system", ActorLabel: "Stackstead",
		Action: "database.user.made", TargetKind: "service", TargetID: appID.String(),
		Summary: part + " already had a user by the name " + app + "'s address holds, one Stackstead did not make, so " + app + "'s user there is named " + to + ". Deploy " + app + " so its address names it."}); err != nil {
		u.logf("databases: could not say %s's user was named %s: %v", app, to, err)
	}
}

// activeUserIndex is the unique index that lets an app have one active user
// in a database: a clash on it means another caller already holds the row.
const activeUserIndex = "database_users_active"

// maxNameTries is how many names a make tries when the database already
// has users by those names (ones Stackstead did not make).
const maxNameTries = 5

// makeOne makes app's user in a database. It says the name the user was
// given when the pending one's was taken in the database, as a MariaDB or
// MySQL app's address names its user before it is made (#96): that app
// needs a deploy before it can sign in. prove signs in with it after; a
// deploy, which makes it before the app runs, leaves that to the loop.
func (u *Users) makeOne(ctx context.Context, ws, dbID, appID uuid.UUID, prove bool) (renamed string, err error) {
	// One maker at a time for an app in a database: a deploy and the
	// minute's loop may both come for the same pending user, and the one
	// that came second would find the name "taken" by the first and rename
	// the user and its database (#96 review). The second waits, then finds
	// the user made and has nothing to do.
	unlock, err := u.lockMaker(ctx, dbID, appID)
	if err != nil {
		return "", err
	}
	defer unlock()
	t, err := u.targetOf(ctx, ws, dbID, appID)
	if err != nil {
		return "", err
	}
	key, err := addressKey(ctx, u.Pool, ws, dbID, appID)
	if err != nil {
		return "", err
	}
	if own, err := SetsOwnAddress(ctx, u.Pool, ws, appID, key); err != nil || own {
		return "", err // Review Focus 3: an app with its own address is left alone
	}
	// The pending row: made here, finished by database.user.made.
	var id uuid.UUID
	var name string
	err = u.Pool.QueryRow(ctx, `select id, name from database_users where database_id = $1 and service_id = $2 and active and made_at is null`,
		dbID, appID).Scan(&id, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		// Two apps may pick the same name at the same moment (my-shop and
		// my_shop both become my_shop). The loser of that race has no row, so
		// it picks again, now seeing the winner's name (#957).
		for try := 0; ; try++ {
			id, name, err = u.pending(ctx, t, nil)
			var pe *pgconn.PgError
			if !errors.As(err, &pe) || pe.Code != "23505" || pe.ConstraintName == activeUserIndex || try == maxNameTries {
				break
			}
		}
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && pe.Code == "23505" && pe.ConstraintName == activeUserIndex {
		// Try again and the once-a-minute loop met here: the other one has
		// the row and makes the user, so this one has nothing to do (#931).
		// Only this clash means that: a clash on (database_id, name) means
		// this app has no row yet, so it is an error, never "fine" (#957).
		return "", nil
	}
	if err != nil {
		return "", err
	}
	pw, err := u.password(ctx, id)
	if err != nil {
		return "", err
	}
	for try := 0; ; try++ {
		res, err := u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserMake, User: name, Password: pw})
		if err == nil {
			break
		}
		if errors.Is(err, errStarting) {
			return "", nil // nothing was tried; the next minute tries again
		}
		if !res.Taken || try == maxNameTries {
			// Tried again in 5 minutes; the app keeps the shared user.
			_, _ = u.Pool.Exec(ctx, `update database_users set proof_at = $2, proof_error = $3 where id = $1`, id, u.now(), err.Error())
			return "", fmt.Errorf("making %s in %s: %w", name, t.dbName, err)
		}
		// The database already has a user by that name: take the next.
		old := name
		var done bool
		if name, done, err = u.rename(ctx, t, id, map[string]bool{old: true}); err != nil || done {
			return "", err
		}
		if OwnDatabaseEach(t.ref.Engine) {
			renamed = name
		}
	}
	if _, err := u.Reg.Execute(ctx, "database.user.made", u.system(ws, map[string]any{"userId": id})); err != nil {
		return "", err
	}
	if !prove {
		return renamed, nil
	}
	return renamed, u.prove(ctx, t, id, name, pw)
}

// NamedAgainError says a MariaDB or MySQL app's user was made under
// another name than its address holds, so the app needs a deploy.
type NamedAgainError struct{ Words string }

func (e *NamedAgainError) Error() string { return e.Words }

// MakeForApp makes app's users that are not made yet, now: a deploy runs it
// before the app's release step and start, as the app's address names its
// user from the start and the app could not sign in until the minute's loop
// made it (#96). A MariaDB, MySQL or ClickHouse part not running yet is left to that
// loop. A user that had to take another name fails it: the app's address
// must name the new one, so it needs another deploy.
//
// A PostgreSQL part with no proved user for the app gets one made here too,
// if it has none made (#1825). It is not proved: the agent proves from the
// app's network, which exists only once the app is in the server's desired
// list, at its first switch. The deploy trusts the user it made for its
// release step and start (TrustForDeploy); the minute's loop proves it after
// the switch. A make that fails is an error the deploy warns about: the app
// then keeps the owner's address, as before.
//
// refresh says the app's address now names a user it did not when the deploy
// planned it: a PostgreSQL user a deploy trusts (see ownUser) that a plan made
// without the deploy's trust does not take. Only then does the deploy read the
// address again (#1871).
func (u *Users) MakeForApp(ctx context.Context, ws, appID uuid.UUID, deploying ...uuid.UUID) (refresh bool, err error) {
	rows, err := u.Pool.Query(ctx, `select x.database_id, d.name, x.name from database_users x
		join services d on d.id = x.database_id
		join database_links l on l.database_id = x.database_id and l.service_id = x.service_id
		where x.workspace_id = $1 and x.service_id = $2 and x.active and x.made_at is null
		and d.settings->'database'->>'engine' = any($3)
		and `+moves.NotMovingSQL("d.environment_id")+`
		order by d.name`, ws, appID, ownDatabaseEngines)
	if err != nil {
		return false, err
	}
	type pend struct {
		db         uuid.UUID
		part, user string
	}
	var all []pend
	for rows.Next() {
		var p pend
		if err := rows.Scan(&p.db, &p.part, &p.user); err != nil {
			rows.Close()
			return false, err
		}
		all = append(all, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return false, err
	}
	var errs []error
	for _, p := range all {
		to, err := u.makeOne(ctx, ws, p.db, appID, false)
		switch {
		case err != nil:
			errs = append(errs, fmt.Errorf("%s: %w", p.part, err))
		case to != "":
			errs = append(errs, &NamedAgainError{p.part + " already had a user named " + p.user + " that Stackstead did not make, so the app's user there is named " + to + ". Deploy again so the app's address names it."})
		}
	}
	if err := u.makePostgresForApp(ctx, ws, appID, deploying); err != nil {
		errs = append(errs, err)
	}
	refresh, err = u.postgresTrusted(ctx, ws, appID)
	if err != nil {
		errs = append(errs, err)
	}
	return refresh, errors.Join(errs...)
}

// postgresTrusted says whether a deploy of app takes the app's own user in
// some linked PostgreSQL. The plan was made without the deploy's trust, and
// the minute's loop may have proved the user since, so whether the plan holds
// the owner or the user is not known here: the address is read again for any
// such part and swapped only where it differs (#1871). A part with no
// PostgreSQL link, or none with a user to take, is left as planned.
func (u *Users) postgresTrusted(ctx context.Context, ws, appID uuid.UUID) (bool, error) {
	rows, err := u.Pool.Query(ctx, `select l.database_id from database_links l join services d on d.id = l.database_id
		where l.service_id = $2 and d.workspace_id = $1 and d.settings->'database'->>'engine' = 'postgres'`, ws, appID)
	if err != nil {
		return false, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return false, err
	}
	deploy := TrustForDeploy(ctx)
	for _, id := range ids {
		if _, _, ok, _, err := ownUser(deploy, u.Pool, u.Box, ws, id, appID); err != nil {
			return false, err
		} else if ok {
			return true, nil
		}
	}
	return false, nil
}

// makePostgresForApp makes app's own user in each linked PostgreSQL part
// that has none made, without proving it (#1825). An app that sets its own
// address is left alone, as everywhere, and so is a paused database that this
// deploy does not start again (deploying; defensive, as a deploy refuses a
// stopped database and starting one clears both pauses). A part whose user could not be made
// (still starting up after the helper's wait) is an error.
func (u *Users) makePostgresForApp(ctx context.Context, ws, appID uuid.UUID, deploying []uuid.UUID) error {
	rows, err := u.Pool.Query(ctx, `select l.database_id, d.name from database_links l
		join services d on d.id = l.database_id
		where l.service_id = $2 and d.workspace_id = $1 and d.settings->'database'->>'engine' = 'postgres'
		-- A paused database is left out of what its server runs, so there is
		-- nothing to make a user in; the minute's loop makes it once the
		-- database runs (#1872). Not skipped: one never deployed (it deploys
		-- with the app, #1825) and one this deploy itself starts again.
		and (d.live_settings is null or d.id = any($3) or (d.status = 'running' and not coalesce((d.live_settings->>'paused')::boolean, false)))
		and not exists (select 1 from database_users x where x.database_id = l.database_id and x.service_id = l.service_id
			and x.active and x.made_at is not null and x.unlinked_at is null)
		and `+moves.NotMovingSQL("d.environment_id")+`
		order by l.created_at, d.name`, ws, appID, deploying)
	if err != nil {
		return err
	}
	type pend struct {
		db   uuid.UUID
		part string
	}
	var all []pend
	for rows.Next() {
		var p pend
		if err := rows.Scan(&p.db, &p.part); err != nil {
			rows.Close()
			return err
		}
		all = append(all, p)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, p := range all {
		if own, err := OwnAddress(ctx, u.Pool, ws, p.db, appID); err != nil {
			return err
		} else if own {
			continue
		}
		if _, err := u.makeOne(ctx, ws, p.db, appID, false); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", p.part, err))
			continue
		}
		var made bool
		if err := u.Pool.QueryRow(ctx, `select exists (select 1 from database_users where database_id = $1 and service_id = $2
			and active and made_at is not null and unlinked_at is null)`, p.db, appID).Scan(&made); err != nil {
			return err
		}
		if !made {
			errs = append(errs, fmt.Errorf("%s is still starting up, so the app's own user is not made yet", p.part))
		}
	}
	return errors.Join(errs...)
}

// pending records a user to make, named for its app and part.
func (u *Users) pending(ctx context.Context, t target, also map[string]bool) (uuid.UUID, string, error) {
	taken, err := u.takenIn(ctx, t, also)
	if err != nil {
		return uuid.Nil, "", err
	}
	name := t.userName(taken)
	id := uuid.Must(uuid.NewV7())
	sealed, err := u.Box.Seal([]byte(Password()), userAAD(id))
	if err != nil {
		return uuid.Nil, "", err
	}
	_, err = u.Pool.Exec(ctx, `insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed)
		values ($1, $2, $3, $4, $5, $6)`, id, t.ws, t.dbID, t.appID, name, sealed)
	return id, name, err
}

// takenIn is the names a new user in t's database may not take: Stackstead's
// users there, the owner user, the read-only user, and also.
func (u *Users) takenIn(ctx context.Context, t target, also map[string]bool) (func(string) bool, error) {
	rows, err := u.Pool.Query(ctx, `select name from database_users where database_id = $1`, t.dbID)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	used := map[string]bool{t.ref.User: true, "stackstead_reader": true}
	for _, n := range names {
		used[n] = true
		used[otherName(n)] = true // the turn-taking partner (password changes)
	}
	return func(n string) bool { return used[n] || also[n] || used[otherName(n)] }, nil
}

// rename gives a pending user the next free name, and a MariaDB or MySQL
// link's database named for it the same, in one transaction. done says the
// user was made meanwhile, so there is nothing to rename.
func (u *Users) rename(ctx context.Context, t target, id uuid.UUID, also map[string]bool) (name string, done bool, err error) {
	tx, err := u.Pool.Begin(ctx)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var cur string
	var made *time.Time
	if err := tx.QueryRow(ctx, `select name, made_at from database_users where id = $1 for update`, id).Scan(&cur, &made); err != nil {
		return "", false, err
	}
	if made != nil {
		return "", true, nil
	}
	also[cur] = true
	taken, err := u.takenIn(ctx, t, also)
	if err != nil {
		return "", false, err
	}
	name = t.userName(taken)
	tag, err := tx.Exec(ctx, `update database_users set name = $2 where id = $1 and made_at is null`, id, name)
	if err != nil {
		return "", false, err
	}
	if tag.RowsAffected() != 1 {
		return "", false, fmt.Errorf("the user %s changed while it was being renamed", cur)
	}
	if OwnDatabaseEach(t.ref.Engine) {
		// A new link's database was named for the user and is not made
		// (a make makes nothing when either name is there): it takes the
		// new name too. Kept databases stay as they are.
		if _, err := tx.Exec(ctx, `update database_links set databases = array[$3::text]
			where database_id = $1 and service_id = $2 and databases = array[$4::text] and not databases_kept`, t.dbID, t.appID, name, cur); err != nil {
			return "", false, err
		}
	}
	return name, false, tx.Commit(ctx)
}

// lockMaker holds the lock that lets one caller at a time make app's user
// in a database, until the returned func is called. It is held in this
// process (the control server is one), so a holder keeps no database
// connection while the helper works (#96 review).
func (u *Users) lockMaker(ctx context.Context, dbID, appID uuid.UUID) (func(), error) {
	key := dbID.String() + ":" + appID.String()
	for {
		u.makersMu.Lock()
		if u.makers == nil {
			u.makers = map[string]chan struct{}{}
		}
		held, busy := u.makers[key]
		if !busy {
			done := make(chan struct{})
			u.makers[key] = done
			u.makersMu.Unlock()
			return func() {
				u.makersMu.Lock()
				delete(u.makers, key)
				u.makersMu.Unlock()
				close(done)
			}, nil
		}
		u.makersMu.Unlock()
		select {
		case <-held:
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

// proveDue proves each made user whose proof is due, where its database and
// app run.
func (u *Users) proveDue(ctx context.Context) error {
	now := u.now()
	rows, err := u.Pool.Query(ctx, `select x.workspace_id, x.database_id, x.service_id, x.id, x.name from database_users x
		join services d on d.id = x.database_id join services s on s.id = x.service_id
		where x.active and x.made_at is not null and x.unlinked_at is null and d.status = 'running' and s.status = 'running'
		-- A paused app is left out of what its server runs: a proof could only say
		-- it is not there.
		and not coalesce((s.live_settings->>'paused')::boolean, false)
		and (x.proof_at is null or x.proof_at < $1 or (x.proof_error <> '' and x.proof_at < $2))
		-- A failed proof sends DBUserEnsure, which would give a part back the
		-- writes a move's quiet time took (#546): none while it is open.
		and `+moves.NotMovingSQL("d.environment_id"),
		now.Add(-ProveEvery), now.Add(-proveAgainAfter))
	if err != nil {
		return err
	}
	type due struct {
		ws, db, app, id uuid.UUID
		name            string
	}
	var all []due
	for rows.Next() {
		var d due
		if err := rows.Scan(&d.ws, &d.db, &d.app, &d.id, &d.name); err != nil {
			rows.Close()
			return err
		}
		all = append(all, d)
	}
	rows.Close()
	var errs []error
	for _, d := range all {
		t, err := u.targetOf(ctx, d.ws, d.db, d.app)
		if err == nil {
			var pw string
			if pw, err = u.password(ctx, d.id); err == nil {
				err = u.prove(ctx, t, d.id, d.name, pw)
			}
		}
		if err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// prove signs in with a user from its app's network and records how it
// went. A failure puts the user back as it should be and tries once more
// before it is shown and alerted.
func (u *Users) prove(ctx context.Context, t target, id uuid.UUID, name, pw string) error {
	if err := u.proveAs(ctx, t, id, name, pw, false); err != nil && !errors.Is(err, errStarting) {
		return err
	}
	return nil // starting: nothing was tried, the next minute tries again
}

// proveAs is prove; now says to raise the alert for a failure at once, for a
// person who pressed Try again. Otherwise a first failure is only recorded
// (the part panel says why) and the alert waits for the next try, five
// minutes later: a failure that is gone by then was a start or a restart,
// not an outage (#909).
func (u *Users) proveAs(ctx context.Context, t target, id uuid.UUID, name, pw string, now bool) error {
	j := proto.DBUserJob{Op: proto.DBUserProve, User: name, Password: pw, AppID: t.appID.String(), Host: t.dbName}
	_, err := u.job(ctx, t, j)
	if errors.Is(err, errStarting) {
		return errStarting // nothing was tried
	}
	ensureFailed := false // Ensure could not run, so the proof's last word stands
	untested := err != nil && proto.DBUserProofUntested(err.Error())
	if err != nil && !strings.Contains(err.Error(), "not connected") {
		// A restored or moved database may have lost the user: make it again.
		_, eerr := u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserEnsure, User: name, Password: pw})
		switch {
		case eerr == nil:
			_, err = u.job(ctx, t, j)
		case untested && (errors.Is(eerr, errStarting) || proto.DBUserEnsureCouldNotRun(eerr.Error())):
			// The proof tested nothing and Ensure could not run (the database is
			// stopped or moving, the helper cannot reach into containers): there
			// is nothing to say about the user, and the stored failure, if any,
			// stays as it is (#1883).
			if errors.Is(eerr, errStarting) {
				return errStarting
			}
			return nil
		case untested && !strings.Contains(eerr.Error(), "not connected"):
			err = eerr // the real reason, not that the proof tested nothing
		default:
			ensureFailed = true
		}
	}
	if errors.Is(err, errStarting) {
		return errStarting
	}
	at := u.now()
	if err != nil {
		if strings.Contains(err.Error(), "not connected") {
			return nil // nothing was tried; the server's own alert says it
		}
		msg := strings.ReplaceAll(err.Error(), pw, "…")
		var before string
		if xerr := u.Pool.QueryRow(ctx, `select proof_error from database_users where id = $1`, id).Scan(&before); xerr != nil {
			return xerr
		}
		if untested && ensureFailed && before != "" {
			// Ensure could not run, so the app being absent says nothing new:
			// keep the failure a deploy must not trust. When Ensure worked it
			// set the role and password again, the old failure is stale, and
			// keeping it would never clear for an app that cannot reach its
			// server until a deploy trusts the user.
			msg = before
		}
		if _, xerr := u.Pool.Exec(ctx, `update database_users set proof_at = $2, proof_error = $3 where id = $1`, id, at, msg); xerr != nil {
			return xerr
		}
		// A proof that found the app absent tested nothing: no outage, and its
		// only detail would say so (#1884). A real failure kept in its place
		// (msg = before) still alerts.
		if u.Alerts != nil && (now || before != "") && !notOnServerText(msg) {
			if aerr := u.Alerts.Raise(ctx, signInAlert(t, name, msg)); aerr != nil {
				u.logf("database users: could not raise the sign-in alert: %v", aerr)
			}
		}
		return nil
	}
	if _, xerr := u.Pool.Exec(ctx, `update database_users set proof_at = $2, proved_at = $2, proof_error = '' where id = $1`, id, at); xerr != nil {
		return xerr
	}
	if u.Alerts != nil {
		if aerr := u.Alerts.Clear(ctx, &t.ws, KindSignIn, t.appID); aerr != nil {
			u.logf("database users: could not resolve the sign-in alert: %v", aerr)
		}
	}
	return nil
}

// notOnServerText says a stored or built message is the proof's answer that
// the app is not in its server's desired list.
func notOnServerText(msg string) bool {
	return strings.HasPrefix(msg, strings.TrimSuffix(proto.DBUserAppNotOnServer, "."))
}

// signInAlert says an app cannot sign in to its database: an outage, as
// the app cannot reach its data.
func signInAlert(t target, user, reason string) alerts.Alert {
	who := t.appName + " " + t.partName
	return alerts.Alert{WorkspaceID: &t.ws, Kind: KindSignIn, SubjectKind: "service", SubjectID: t.appID, Name: who, Severity: alerts.Outage,
		Title:   "Cannot sign in to its database: " + who,
		What:    who + " could not sign in to " + t.dbName + " as " + user + ", its own user, from its private network.",
		Matters: "The app cannot read or write its data while this lasts.",
		Todo:    "Stackstead puts the user back and tries again every 5 minutes. To try now, open " + t.dbName + ", Settings, Users, and press Try again.",
		Detail:  reason,
		Link:    "/w/" + t.ws.String() + "/projects/" + t.project.String() + "?part=" + url.QueryEscape(t.dbName),
	}
}

// removeUnused marks users whose link went away, and removes from the
// database the ones no app runs with any more: those, and ones a password
// change left behind.
func (u *Users) removeUnused(ctx context.Context) error {
	if _, err := u.Pool.Exec(ctx, `update database_users x set unlinked_at = now() where x.unlinked_at is null and (x.service_id is null
		or not exists (select 1 from database_links l where l.database_id = x.database_id and l.service_id = x.service_id))`); err != nil {
		return err
	}
	// Gone from the app: deleted, not running, or deployed since the unlink
	// (its new copies have the new address).
	rows, err := u.Pool.Query(ctx, `select x.workspace_id, x.database_id, coalesce(x.service_id, '00000000-0000-0000-0000-000000000000'), x.id, x.name
		from database_users x join services d on d.id = x.database_id left join services s on s.id = x.service_id
		where d.status = 'running' and `+moves.NotMovingSQL("d.environment_id")+` and (
			(x.unlinked_at is not null and (s.id is null or s.status <> 'running' or exists (
				select 1 from deployments p where x.service_id = any(p.service_ids) and p.status = 'succeeded' and p.started_at > x.unlinked_at)))
			-- A user a password change left behind, once nothing runs with it.
			or (not x.active and x.retired_at is not null and (x.changing_since is null or x.changing_since < $1) and (s.status <> 'running' or exists (
				select 1 from deployments p where x.service_id = any(p.service_ids) and p.status = 'succeeded' and p.started_at > x.retired_at)))
		)`, u.now().Add(-ChangingFor))
	if err != nil {
		return err
	}
	type gone struct {
		ws, db, app, id uuid.UUID
		name            string
	}
	var all []gone
	for rows.Next() {
		var g gone
		if err := rows.Scan(&g.ws, &g.db, &g.app, &g.id, &g.name); err != nil {
			rows.Close()
			return err
		}
		all = append(all, g)
	}
	rows.Close()
	var errs []error
	for _, g := range all {
		t, err := u.targetOf(ctx, g.ws, g.db, g.app)
		if err == nil {
			if _, err = u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserDrop, User: g.name}); err == nil {
				_, err = u.Reg.Execute(ctx, "database.user.removed", u.system(g.ws, map[string]any{"userId": g.id}))
			}
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("removing %s: %w", g.name, err))
		}
	}
	return errors.Join(errs...)
}

// registerUserActions adds database.user.made and database.user.removed,
// which Stackstead itself calls once the database has the user, or no
// longer has it, so each is in Activity. No password is in either.
func registerUserActions(reg *actions.Registry) {
	load := func(ctx context.Context, tx pgx.Tx, c actions.Call) (AppUser, string, string, error) {
		var in struct{ UserID uuid.UUID }
		if err := c.Decode(&in); err != nil {
			return AppUser{}, "", "", err
		}
		x, err := scanUser(tx.QueryRow(ctx, `select `+userCols+` from database_users where workspace_id = $1 and id = $2`, c.WorkspaceID, in.UserID))
		if err != nil {
			return x, "", "", err
		}
		var dbName, appName string
		err = tx.QueryRow(ctx, `select d.name, coalesce(s.name, 'a deleted app') from services d left join services s on s.id = $2
			where d.id = $1`, x.DatabaseID, x.ServiceID).Scan(&dbName, &appName)
		return x, dbName, appName, err
	}
	reg.Register(actions.Definition{
		Name: "database.user.made", Risk: actions.RiskSafe, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			if c.Actor.Kind != actions.ActorSystem {
				return actions.Result{}, actions.Invalid("Stackstead makes apps' users itself.")
			}
			x, dbName, appName, err := load(ctx, tx, c)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update database_users set made_at = now() where id = $1`, x.ID); err != nil {
				return actions.Result{}, err
			}
			then := " signs in as it from its next deploy; until then it keeps the shared user."
			var engine string
			if err := tx.QueryRow(ctx, `select coalesce(settings->'database'->>'engine', '') from services where id = $1`, x.DatabaseID).Scan(&engine); err != nil {
				return actions.Result{}, err
			}
			if OwnDatabaseEach(engine) {
				then = " signs in as it; its address has named it from the start." // there is no shared user (#96, #715)
			}
			return actions.Result{Output: map[string]any{"id": x.ID}, Activity: activity.Entry{
				Summary:    "Made " + x.Name + " in " + dbName + ", " + appName + "’s own user. " + appName + then,
				TargetKind: "service", TargetID: x.DatabaseID.String(),
			}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "database.user.removed", Risk: actions.RiskSafe, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			if c.Actor.Kind != actions.ActorSystem {
				return actions.Result{}, actions.Invalid("Stackstead removes apps' users itself.")
			}
			x, dbName, appName, err := load(ctx, tx, c)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `delete from database_users where id = $1`, x.ID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"id": x.ID}, Activity: activity.Entry{
				Summary:    "Removed " + x.Name + " from " + dbName + ": " + appName + " no longer uses it.",
				TargetKind: "service", TargetID: x.DatabaseID.String(),
			}}, nil
		},
	})
}

// usersIn lists the users an upgrade or going back must make again in a
// database: those its apps sign in with.
func (u *Users) usersIn(ctx context.Context, ws, databaseID uuid.UUID) ([]AppUser, error) {
	rows, err := u.Pool.Query(ctx, `select `+userCols+` from database_users
		where workspace_id = $1 and database_id = $2 and made_at is not null and service_id is not null and unlinked_at is null
		order by name`, ws, databaseID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AppUser, error) { return scanUser(r) })
}

// RemakeUsers makes each app's user again in a database that was moved
// (its users are not in a dump), with the password it has.
func (u *Users) RemakeUsers(ctx context.Context, ws, databaseID uuid.UUID) error {
	list, err := u.usersIn(ctx, ws, databaseID)
	if err != nil {
		return err
	}
	for _, x := range list {
		t, err := u.targetOf(ctx, ws, databaseID, *x.ServiceID)
		if err != nil {
			return err
		}
		pw, err := u.password(ctx, x.ID)
		if err != nil {
			return err
		}
		if _, err := u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserEnsure, User: x.Name, Password: pw}); err != nil {
			return fmt.Errorf("%s could not be made again: %s", x.Name, strings.ReplaceAll(err.Error(), pw, "…"))
		}
	}
	return nil
}

// ProveUsers proves each app's user of a database now and says which one
// could not sign in.
func (u *Users) ProveUsers(ctx context.Context, ws, databaseID uuid.UUID) error {
	list, err := u.usersIn(ctx, ws, databaseID)
	if err != nil {
		return err
	}
	for _, x := range list {
		t, err := u.targetOf(ctx, ws, databaseID, *x.ServiceID)
		if err != nil {
			return err
		}
		pw, err := u.password(ctx, x.ID)
		if err != nil {
			return err
		}
		if err := u.prove(ctx, t, x.ID, x.Name, pw); err != nil {
			return err
		}
		var msg string
		if err := u.Pool.QueryRow(ctx, `select proof_error from database_users where id = $1`, x.ID).Scan(&msg); err != nil {
			return err
		}
		if msg != "" {
			return fmt.Errorf("%s could not sign in from %s's network: %s", x.Name, t.partName, msg)
		}
	}
	return nil
}

// UserRetry is what database.user.retry checked: the pair to try again.
type UserRetry struct{ DatabaseID, ServiceID uuid.UUID }

// registerRetryAction adds database.user.retry: a person asks for an app's
// own user to be put back and its sign-in checked now, instead of waiting
// for the next try. The caller runs it with Users.Retry.
func registerRetryAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.user.retry", Risk: actions.RiskSafe, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID, ServiceID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			db, _, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := moves.Refuse(ctx, tx, HeldWords, db.ID); err != nil {
				return actions.Result{}, err
			}
			var app string
			err = tx.QueryRow(ctx, `select s.name from database_links l join services s on s.id = l.service_id
				where l.database_id = $1 and l.service_id = $2 and s.workspace_id = $3`, db.ID, in.ServiceID, c.WorkspaceID).Scan(&app)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, actions.Invalid("That part is not linked to " + db.Name + ".")
			}
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: UserRetry{DatabaseID: db.ID, ServiceID: in.ServiceID}, Activity: activity.Entry{
				Summary:    "Trying again to sign " + app + " in to " + db.Name + " with its own user.",
				TargetKind: "service", TargetID: db.ID.String(),
			}}, nil
		},
	})
}

// Retry makes the user of one linked app if it has none, or puts it back as
// it should be, then signs in with it from the app's network. A failure is
// shown and alerted at once, and comes back as the error, with its reason.
func (u *Users) Retry(ctx context.Context, ws, databaseID, appID uuid.UUID) error {
	var id uuid.UUID
	var name string
	var made bool
	err := u.Pool.QueryRow(ctx, `select id, name, made_at is not null from database_users
		where workspace_id = $1 and database_id = $2 and service_id = $3 and active and unlinked_at is null`, ws, databaseID, appID).Scan(&id, &name, &made)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && !made) {
		if to, err := u.makeOne(ctx, ws, databaseID, appID, true); err != nil {
			return err
		} else if to != "" {
			return &NamedAgainError{"the user was made as " + to + ", as its first name was taken in the database. Deploy the app so its address names it"}
		}
		err = u.Pool.QueryRow(ctx, `select id, name, made_at is not null from database_users
			where workspace_id = $1 and database_id = $2 and service_id = $3 and active and unlinked_at is null`, ws, databaseID, appID).Scan(&id, &name, &made)
		if errors.Is(err, pgx.ErrNoRows) || (err == nil && !made) {
			return errors.New("the user could not be made yet. Stackstead tries again every minute")
		}
	}
	if err != nil {
		return err
	}
	t, err := u.targetOf(ctx, ws, databaseID, appID)
	if err != nil {
		return err
	}
	pw, err := u.password(ctx, id)
	if err != nil {
		return err
	}
	if _, err := u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserEnsure, User: name, Password: pw}); err != nil {
		var held heldError
		if errors.As(err, &held) {
			return held
		}
		if errors.Is(err, errStarting) {
			return errors.New(StartingWords(t.dbName))
		}
		return fmt.Errorf("%s could not be put back: %s", name, strings.ReplaceAll(err.Error(), pw, "…"))
	}
	if err := u.proveAs(ctx, t, id, name, pw, true); err != nil {
		if errors.Is(err, errStarting) {
			return errors.New(StartingWords(t.dbName))
		}
		return err
	}
	var msg string
	if err := u.Pool.QueryRow(ctx, `select proof_error from database_users where id = $1`, id).Scan(&msg); err != nil {
		return err
	}
	if msg != "" {
		return errors.New(msg)
	}
	return nil
}

// StartingWords say that a database is not taking connections yet.
func StartingWords(db string) string {
	return db + " is still starting up, so nothing was tried. Try again in a minute"
}

// PartUser is a part's own user with its password, for a move to make and
// prove on the new server's copy (#546). The password goes only into the
// job to that server's helper.
type PartUser struct {
	Name     string
	Password string
}

// PartUsers are a part's own users that exist in it and are linked, with
// their passwords: the one in use and, during a password change, the one
// it replaces, which copies still running sign in with until removeUnused
// drops it (#1463 item 6, #1442 item 5). A restore or a move makes them all.
func PartUsers(ctx context.Context, q db.Querier, box *secrets.Box, databaseID uuid.UUID) ([]PartUser, error) {
	rows, err := q.Query(ctx, `select id, name, password_sealed from database_users where database_id = $1
		and made_at is not null and unlinked_at is null order by name`, databaseID)
	if err != nil {
		return nil, err
	}
	type row struct {
		id     uuid.UUID
		name   string
		sealed []byte
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (row, error) {
		var x row
		return x, r.Scan(&x.id, &x.name, &x.sealed)
	})
	if err != nil {
		return nil, err
	}
	out := make([]PartUser, 0, len(list))
	for _, x := range list {
		pw, err := box.Open(x.sealed, userAAD(x.id))
		if err != nil {
			return nil, fmt.Errorf("the password of %s could not be opened", x.name)
		}
		out = append(out, PartUser{Name: x.name, Password: string(pw)})
	}
	return out, nil
}
