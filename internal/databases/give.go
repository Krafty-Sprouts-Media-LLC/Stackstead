// "Give them to the data role" (#546, the move design's "Before it
// starts"): what an app's own user owns, in every database of the part,
// goes to the data role, as the owner's objects do (dataRoleSQL), so the
// quiet time of a move can stop that app's writes. Owners only.
package databases

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// UserGive is what database.user.give checked, for Users.Give.
type UserGive struct {
	DatabaseID, ServiceID uuid.UUID
	// Names for the line that says how it went (Followup).
	User, App, Database string
}

// registerGiveAction adds database.user.give. It checks and records; the
// caller does it with Users.Give.
func registerGiveAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.user.give", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID, ServiceID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			db, d, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if d.Engine != Postgres {
				return actions.Result{}, actions.Invalid(db.Name + " is not PostgreSQL, so its apps have no users of their own.")
			}
			if err := moves.Refuse(ctx, tx, HeldWords, db.ID); err != nil {
				return actions.Result{}, err
			}
			var user, app string
			err = tx.QueryRow(ctx, `select x.name, s.name from database_users x join services s on s.id = x.service_id
				where x.workspace_id = $1 and x.database_id = $2 and x.service_id = $3 and x.active and x.made_at is not null and x.unlinked_at is null`,
				c.WorkspaceID, db.ID, in.ServiceID).Scan(&user, &app)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, actions.Invalid("That app has no user of its own in " + db.Name + ".")
			}
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: UserGive{DatabaseID: db.ID, ServiceID: in.ServiceID, User: user, App: app, Database: db.Name}, Activity: activity.Entry{
				// Written before the helper does the work, so it says what was
				// started, never that it worked (#1395 item 4).
				Summary:    "Started giving what " + user + " (" + app + "'s user) owns in " + db.Name + " to the data role, so a move's quiet time can stop its writes.",
				TargetKind: "service", TargetID: db.ID.String(),
			}}, nil
		},
	})
}

// Give gives what app's own user owns, in every database of the part, to
// the data role, on the database's server.
func (u *Users) Give(ctx context.Context, ws, databaseID, appID uuid.UUID) error {
	var name string
	err := u.Pool.QueryRow(ctx, `select name from database_users where workspace_id = $1 and database_id = $2 and service_id = $3
		and active and made_at is not null and unlinked_at is null`, ws, databaseID, appID).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New("that app has no user of its own in the database")
	}
	if err != nil {
		return err
	}
	t, err := u.targetOf(ctx, ws, databaseID, appID)
	if err != nil {
		return err
	}
	if _, err := u.job(ctx, t, proto.DBUserJob{Op: proto.DBUserGive, User: name}); err != nil {
		var held heldError
		switch {
		case errors.As(err, &held):
			return held
		case errors.Is(err, errStarting):
			return errors.New(StartingWords(t.dbName))
		}
		return errors.New(strings.TrimSuffix(err.Error(), "."))
	}
	return nil
}
