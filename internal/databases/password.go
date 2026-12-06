// Changing an app's database password without cutting it off (Phase 9
// database tools, design 5.4, task 8). Admins and owners. The app's user
// and a second one take turns:
//
//  1. the second user (the first's name with _b, or without it) is made,
//     or given a new password if it is there, and signs in from the app's
//     own network;
//  2. it becomes the one the app's address carries;
//  3. the app's part is deployed again as it runs, with its variables read
//     again (no build, no release step, nothing staged), one copy at a
//     time, each checked before the old one stops;
//  4. the new user signs in again, and the first is removed.
//
// If any step before 4 fails, the app is put back on the first user, which
// was never touched and still works, and the second is removed: a failed
// deploy keeps the copies that ran, so nothing ever runs with an address
// that does not work. Each step is in Activity; no password is.
package databases

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ChangingFor is how long a password change may take before another may
// start: a change the control server lost (it restarted) ends by itself.
const ChangingFor = 30 * time.Minute

// Restarter deploys an app's part again as it runs, with its variables
// read again, and waits for it.
type Restarter interface {
	RestartWithVariables(ctx context.Context, wsID, serviceID uuid.UUID, label string) error
}

// PasswordChange is what database.user.password checked: the user whose
// password changes, for the background work.
type PasswordChange struct {
	UserID  uuid.UUID
	Call    actions.Call
	DBName  string
	AppName string
	Name    string
}

// registerPasswordAction adds database.user.password. It checks and records
// the change; the caller starts it with Users.ChangePassword.
func registerPasswordAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.user.password", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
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
			var x AppUser
			var app string
			var changing *time.Time
			err = tx.QueryRow(ctx, `select x.id, x.name, s.name, x.changing_since from database_users x join services s on s.id = x.service_id
				where x.workspace_id = $1 and x.database_id = $2 and x.service_id = $3 and x.active and x.made_at is not null
				and x.unlinked_at is null for update of x`, c.WorkspaceID, db.ID, in.ServiceID).Scan(&x.ID, &x.Name, &app, &changing)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, actions.Invalid("This app has no user of its own in " + db.Name + " yet, so there is no password to change. Stackstead makes one within a minute of linking.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			if changing != nil && time.Since(*changing) < ChangingFor {
				return actions.Result{}, actions.Invalid("The password of " + x.Name + " is changing now. Wait for it to finish.")
			}
			if _, err := tx.Exec(ctx, `update database_users set changing_since = now() where database_id = $1 and service_id = $2`, db.ID, in.ServiceID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: PasswordChange{UserID: x.ID, Call: c, DBName: db.Name, AppName: app, Name: x.Name},
				Activity: activity.Entry{
					Summary: "Changing the password of " + x.Name + ", " + app + "’s user in " + db.Name + ": a second user takes over, " + app +
						" starts again with it one copy at a time, then " + x.Name + " is removed. Until then " + app + " keeps working as it is.",
					TargetKind: "service", TargetID: db.ID.String(),
				},
			}, nil
		},
	})
}

// ChangePassword does a change database.user.password checked, and records
// how it went. It runs in the background: the app keeps working throughout.
func (u *Users) ChangePassword(ctx context.Context, pc PasswordChange) {
	bg := context.WithoutCancel(ctx)
	var dbID, appID uuid.UUID
	if err := u.Pool.QueryRow(bg, `select database_id, service_id from database_users where workspace_id = $1 and id = $2`,
		pc.Call.WorkspaceID, pc.UserID).Scan(&dbID, &appID); err != nil {
		u.logf("database users: a password change lost its user: %v", err)
		return
	}
	summary := u.changePassword(ctx, pc, dbID, appID)
	_, _ = u.Pool.Exec(bg, `update database_users set changing_since = null where database_id = $1 and service_id = $2`, dbID, appID)
	entry := actions.Followup("database.user.password", pc.Call, activity.Entry{Summary: summary, TargetKind: "service", TargetID: dbID.String()})
	if err := activity.Insert(bg, u.Pool, entry); err != nil {
		u.logf("database users: could not record a password change: %v", err)
	}
}

// changePassword does the steps and says how they went.
func (u *Users) changePassword(ctx context.Context, pc PasswordChange, dbID, appID uuid.UUID) string {
	ws := pc.Call.WorkspaceID
	var active bool
	if err := u.Pool.QueryRow(ctx, `select active from database_users where id = $1`, pc.UserID).Scan(&active); err != nil || !active {
		return "Could not change the password of " + pc.Name + ": it is no longer " + pc.AppName + "’s user. Nothing was changed."
	}
	t, err := u.targetOf(ctx, ws, dbID, appID)
	if err != nil {
		return "Could not change the password of " + pc.Name + ": " + err.Error() + ". Nothing was changed."
	}
	kept := " " + pc.AppName + " keeps signing in as " + pc.Name + ", which still works."
	next := otherName(pc.Name)

	// 1. The second user, with a new password, proved from the app's side.
	nid, pw, fresh, err := u.partner(ctx, t, next)
	if err != nil {
		return "Could not change the password of " + pc.Name + ": " + err.Error() + "." + kept
	}
	undo := func(why string) string {
		if _, err := u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserDrop, User: next}); err != nil {
			return why + kept + " " + next + " could not be removed yet (" + err.Error() + "); Stackstead removes it later."
		}
		_, _ = u.Pool.Exec(ctx, `delete from database_users where id = $1`, nid)
		return why + kept + " " + next + " was removed."
	}
	// A new row's user is made, never taken over: a user of that name that
	// Stackstead did not make is left alone. One Stackstead made before is
	// put back with the new password.
	op := proto.DBUserEnsure
	if fresh {
		op = proto.DBUserMake
	}
	// The second user is granted on the app's own databases, which exist
	// and hold its data: they are kept, not a new link's (#96 review).
	if res, err := u.job(ctx, t, proto.DBUserJob{Op: op, User: next, Password: pw, KeptDatabases: true}); err != nil {
		if res.Taken {
			_, _ = u.Pool.Exec(ctx, `delete from database_users where id = $1`, nid)
			return "Could not change the password of " + pc.Name + ": " + t.dbName + " already has a user named " + next + " that Stackstead did not make, so it was left alone." + kept
		}
		return undo("Could not change the password of " + pc.Name + ": making " + next + " failed: " + strings.ReplaceAll(err.Error(), pw, "…") + ".")
	}
	_, _ = u.Pool.Exec(ctx, `update database_users set made_at = now() where id = $1`, nid)
	if _, err := u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserProve, User: next, Password: pw, AppID: appID.String(), Host: t.dbName}); err != nil {
		return undo("Could not change the password of " + pc.Name + ": " + next + " could not sign in from " + pc.AppName + "’s network: " + strings.ReplaceAll(err.Error(), pw, "…") + ".")
	}

	// 2. The address carries the second user from now on.
	if err := u.swap(ctx, pc.UserID, nid); err != nil {
		return undo("Could not change the password of " + pc.Name + ": " + err.Error() + ".")
	}

	// 3. The app starts again with it, one copy at a time.
	label := "Started again with " + next + ", the new database user"
	if err := u.Restart.RestartWithVariables(ctx, ws, appID, label); err != nil {
		if serr := u.swap(context.WithoutCancel(ctx), nid, pc.UserID); serr != nil {
			// Both users still work, so the app keeps working either way.
			return "Could not start " + pc.AppName + " again with " + next + ": " + err.Error() + ". Its copies that ran keep running with " + pc.Name +
				", and both users are kept until this is fixed: " + serr.Error() + "."
		}
		return undo("Could not start " + pc.AppName + " again with the new password: " + err.Error() + ".")
	}

	// 4. The new user signs in again; the first is removed.
	if err := u.prove(ctx, t, nid, next, pw); err != nil {
		u.logf("database users: proving %s: %v", next, err)
	}
	if _, err := u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserDrop, User: pc.Name}); err != nil {
		return "Changed the password: " + pc.AppName + " now signs in as " + next + ". " + pc.Name + " could not be removed yet (" + err.Error() + "); Stackstead removes it later."
	}
	_, _ = u.Pool.Exec(ctx, `delete from database_users where id = $1`, pc.UserID)
	return "Changed the password: " + pc.AppName + " now signs in as " + next + ", with a new password. " + pc.Name + " was removed."
}

// partner is the second user's row, with a new password: the row left from
// the last change if there is one, else a new one. It is not active.
func (u *Users) partner(ctx context.Context, t target, name string) (id uuid.UUID, pw string, fresh bool, err error) {
	pw = Password()
	err = u.Pool.QueryRow(ctx, `select id from database_users where database_id = $1 and name = $2`, t.dbID, name).Scan(&id)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		id = uuid.Must(uuid.NewV7())
		sealed, err := u.Box.Seal([]byte(pw), userAAD(id))
		if err != nil {
			return uuid.Nil, "", false, err
		}
		if _, err := u.Pool.Exec(ctx, `insert into database_users (id, workspace_id, database_id, service_id, name, password_sealed, active, changing_since)
			values ($1, $2, $3, $4, $5, $6, false, now())`, id, t.ws, t.dbID, t.appID, name, sealed); err != nil {
			return uuid.Nil, "", false, err
		}
		return id, pw, true, nil
	case err != nil:
		return uuid.Nil, "", false, err
	}
	sealed, err := u.Box.Seal([]byte(pw), userAAD(id))
	if err != nil {
		return uuid.Nil, "", false, err
	}
	tag, err := u.Pool.Exec(ctx, `update database_users set password_sealed = $2, made_at = null, proved_at = null, proof_at = null, proof_error = '',
		retired_at = null, changing_since = now() where id = $1 and not active and service_id = $3 and unlinked_at is null`, id, sealed, t.appID)
	if err != nil {
		return uuid.Nil, "", false, err
	}
	if tag.RowsAffected() == 0 {
		return uuid.Nil, "", false, fmt.Errorf("%s is in use in %s", name, t.dbName)
	}
	return id, pw, false, nil
}

// swap makes to the user the app's address carries, instead of from.
func (u *Users) swap(ctx context.Context, from, to uuid.UUID) error {
	tx, err := u.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	if _, err := tx.Exec(ctx, `update database_users set active = false, retired_at = now() where id = $1`, from); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `update database_users set active = true, retired_at = null, proved_at = coalesce(proved_at, now()),
		proof_at = coalesce(proof_at, now()), proof_error = '' where id = $1`, to); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// LinkedUser is one app linked to a database and the user it signs in as:
// its own (User), none yet, or none because it set its own address.
type LinkedUser struct {
	ServiceID  uuid.UUID `json:"serviceId"`
	AppName    string    `json:"appName"`
	PartName   string    `json:"partName"`
	OwnAddress bool      `json:"ownAddress"`
	User       *AppUser  `json:"user"`
	Changing   bool      `json:"changing"`
}

// LinkedUsers lists the apps linked to a database with their users, in the
// order they were linked. No password is in it.
func LinkedUsers(ctx context.Context, q db.Querier, wsID, databaseID uuid.UUID) ([]LinkedUser, error) {
	rows, err := q.Query(ctx, `select s.id, p.name, s.name from database_links l join services s on s.id = l.service_id
		join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where l.database_id = $1 and s.workspace_id = $2 order by l.created_at, s.name`, databaseID, wsID)
	if err != nil {
		return nil, err
	}
	var out []LinkedUser
	for rows.Next() {
		var l LinkedUser
		if err := rows.Scan(&l.ServiceID, &l.AppName, &l.PartName); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		l := &out[i]
		x, err := scanUser(q.QueryRow(ctx, `select `+userCols+` from database_users where database_id = $1 and service_id = $2 and active`, databaseID, l.ServiceID))
		switch {
		case err == nil:
			l.User = &x
		case !errors.Is(err, pgx.ErrNoRows):
			return nil, err
		}
		var since *time.Time
		if err := q.QueryRow(ctx, `select max(changing_since) from database_users where database_id = $1 and service_id = $2`, databaseID, l.ServiceID).Scan(&since); err != nil {
			return nil, err
		}
		l.Changing = since != nil && time.Since(*since) < ChangingFor
		key, err := addressKey(ctx, q, wsID, databaseID, l.ServiceID)
		if err != nil {
			return nil, err
		}
		if l.OwnAddress, err = SetsOwnAddress(ctx, q, wsID, l.ServiceID, key); err != nil {
			return nil, err
		}
	}
	if out == nil {
		out = []LinkedUser{}
	}
	return out, nil
}
