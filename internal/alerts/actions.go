package alerts

// What people do with alerts: snooze one (developers and above), and turn a
// rule off or on again for one service or server (admins).

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// RegisterActions adds alert.snooze, alert.mute and alert.unmute, and the
// limit actions (limits.go).
func RegisterActions(reg *actions.Registry, e *Engine) {
	RegisterLimitActions(reg)
	reg.Register(actions.Definition{
		Name: "alert.snooze", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID    uuid.UUID `json:"id"`
				Until string    `json:"until"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			now := e.now()
			var until *time.Time
			tillResolved := false
			switch in.Until {
			case "1h", "1d":
				t := now.Add(time.Hour)
				if in.Until == "1d" {
					t = now.Add(24 * time.Hour)
				}
				until = &t
			case "resolved":
				tillResolved = true
			default:
				return actions.Result{}, actions.Invalid("Choose how long: 1h, 1d, or until it resolves.")
			}
			var name string
			err := tx.QueryRow(ctx, `update alerts set snoozed_until = $3, snoozed_till_resolved = $4
				where id = $1 and workspace_id = $2 and state = 'open' returning name`, in.ID, c.WorkspaceID, until, tillResolved).Scan(&name)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			words := map[string]string{"1h": "for an hour", "1d": "for a day", "resolved": "until it resolves"}[in.Until]
			return actions.Result{Output: map[string]any{"id": in.ID, "until": in.Until},
				Activity: activity.Entry{Action: "alert.snooze", TargetKind: "alert", TargetID: in.ID.String(),
					Summary: "Snoozed the alert about " + name + " " + words + "."}}, nil
		},
	})
	type muteInput struct {
		Kind      string    `json:"kind"`
		SubjectID uuid.UUID `json:"subjectId"`
	}
	decode := func(c actions.Call) (muteInput, error) {
		var in muteInput
		if err := c.Decode(&in); err != nil {
			return in, err
		}
		if !slices.Contains(Kinds, in.Kind) || in.SubjectID == uuid.Nil {
			return in, actions.Invalid("Choose a rule and the service or server it is about.")
		}
		return in, nil
	}
	reg.Register(actions.Definition{
		Name: "alert.mute", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			in, err := decode(c)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `insert into alert_mutes (workspace_id, kind, subject_id) values ($1, $2, $3) on conflict do nothing`,
				c.WorkspaceID, in.Kind, in.SubjectID); err != nil {
				return actions.Result{}, err
			}
			// The rule is off: its open alert ends without a message.
			if _, err := tx.Exec(ctx, `update alerts set state = 'resolved', resolved_at = $4
				where workspace_id = $1 and kind = $2 and subject_id = $3 and state = 'open'`, c.WorkspaceID, in.Kind, in.SubjectID, e.now()); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"kind": in.Kind, "subjectId": in.SubjectID},
				Activity: activity.Entry{Action: "alert.mute", TargetKind: "alert-rule", TargetID: in.Kind + ":" + in.SubjectID.String(),
					Summary: "Turned off the " + in.Kind + " alert for one service or server."}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "alert.unmute", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			in, err := decode(c)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `delete from alert_mutes where workspace_id = $1 and kind = $2 and subject_id = $3`,
				c.WorkspaceID, in.Kind, in.SubjectID); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"kind": in.Kind, "subjectId": in.SubjectID},
				Activity: activity.Entry{Action: "alert.unmute", TargetKind: "alert-rule", TargetID: in.Kind + ":" + in.SubjectID.String(),
					Summary: "Turned the " + in.Kind + " alert back on for one service or server."}}, nil
		},
	})
}
