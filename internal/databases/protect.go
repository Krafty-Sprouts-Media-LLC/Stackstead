package databases

// Protect from deletion (#1034): a database starts protected, and its app
// cannot be deleted while it is (project.delete says so). Only owners turn
// it off or on, since only owners delete apps; Activity records it.

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func registerProtectAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.protect", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				On         bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, _, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if s.Protected == in.On {
				if in.On {
					return actions.Result{}, actions.Invalid(s.Name + " is protected already.")
				}
				return actions.Result{}, actions.Invalid(s.Name + " is not protected.")
			}
			tag, err := tx.Exec(ctx, `update services set protected = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, in.On)
			if err != nil {
				return actions.Result{}, err
			}
			// Its app was deleted meanwhile: the read above saw it, the
			// update found it gone (#1034 review 5).
			if tag.RowsAffected() == 0 {
				return actions.Result{}, actions.Invalid("This database no longer exists.")
			}
			summary := "Turned on Protect from deletion for " + s.Name + ". Its app cannot be deleted until it is off."
			if !in.On {
				summary = "Turned off Protect from deletion for " + s.Name + ". Deleting its app now deletes it and its data."
			}
			return actions.Result{Output: map[string]any{"ok": true, "protected": in.On},
				Activity: activity.Entry{Summary: summary, TargetKind: "service", TargetID: s.ID.String()}}, nil
		},
	})
}
