// An owner or admin allows or declines an outside pull request's commit
// (decision 0014, "Outside pull requests" [R9]). The approval names the
// commit the admin saw: a newer one is refused, so nobody approves code
// they did not look at.
package previews

import (
	"context"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Preview is one pull request's preview, as Copies & previews lists it.
type Preview struct {
	ID            uuid.UUID  `json:"id"`
	Number        int        `json:"number"`
	Title         string     `json:"title"`
	Author        string     `json:"author"`
	HeadSHA       string     `json:"headSha"`
	Outside       bool       `json:"outside"`
	OutsideReason string     `json:"outsideReason,omitempty"`
	State         string     `json:"state"`
	Reason        string     `json:"reason,omitempty"`
	EnvironmentID *uuid.UUID `json:"environmentId"`
	OpenedAt      time.Time  `json:"openedAt"`
	RemoveAt      *time.Time `json:"removeAt"`
}

// List is an app's previews, newest pull request first. Rows that never
// became a preview (previews off) are left out.
func List(ctx context.Context, q db.Querier, ws, project uuid.UUID) ([]Preview, error) {
	rows, err := q.Query(ctx, `select id, number, title, author, head_sha, outside, outside_reason, state, reason, environment_id, opened_at, remove_at
		from previews where workspace_id = $1 and project_id = $2 and state not in ('new', 'off') order by number desc`, ws, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Preview, error) {
		var p Preview
		return p, r.Scan(&p.ID, &p.Number, &p.Title, &p.Author, &p.HeadSHA, &p.Outside, &p.OutsideReason, &p.State, &p.Reason, &p.EnvironmentID, &p.OpenedAt, &p.RemoveAt)
	})
}

func registerApprovals(reg *actions.Registry) {
	answer := func(allow bool) func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
		return func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				PreviewID uuid.UUID
				SHA       string
			}
			if err := json.Unmarshal(c.Input, &in); err != nil || in.SHA == "" {
				return actions.Result{}, actions.Invalid("Send the preview and the commit you looked at.")
			}
			var project uuid.UUID
			err := tx.QueryRow(ctx, `select project_id from previews where workspace_id = $1 and id = $2`, c.WorkspaceID, in.PreviewID).Scan(&project)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			app, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, project)
			if err != nil {
				return actions.Result{}, err
			}
			p, err := lockRow(ctx, tx, in.PreviewID)
			if err != nil {
				return actions.Result{}, err
			}
			var outside bool
			var why string
			if err := tx.QueryRow(ctx, `select outside, outside_reason from previews where id = $1`, p.id).Scan(&outside, &why); err != nil {
				return actions.Result{}, err
			}
			n := "#" + strconv.Itoa(p.number)
			if !outside || p.state != StateWaitingApproval && p.state != StateNotApproved && p.state != StateDeclined {
				return actions.Result{}, actions.Invalid(n + " is not waiting for an owner or admin.")
			}
			if in.SHA != p.headSHA {
				return actions.Result{}, actions.Invalid(n + " has a newer commit; look at it first.")
			}
			if !allow {
				if _, err := tx.Exec(ctx, `update previews set state = $2, reason = 'An owner or admin declined this commit.', approved_sha = '', approved_at = null, updated_at = now()
					where id = $1`, p.id, StateDeclined); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"state": StateDeclined},
					Activity: activity.Entry{Summary: "Declined a preview of commit " + short(p.headSHA) + " of " + n + " (" + why + ") of " + app.Name + ".",
						TargetKind: "project", TargetID: app.ID.String()}}, nil
			}
			r, err := Get(ctx, tx, c.WorkspaceID, app.ID)
			if err != nil {
				return actions.Result{}, err
			}
			// The rules as they are now: off, no app domain or "never" since
			// it asked means no preview, approved or not.
			state, reason, err := gate(ctx, tx, p, r)
			if err != nil {
				return actions.Result{}, err
			}
			if state != "" {
				return actions.Result{}, actions.Invalid(reason)
			}
			if state, reason, err = room(ctx, tx, p, r.MaxOpen, p.server); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update previews set state = $2, reason = $3, approved_sha = head_sha, approved_at = now(), updated_at = now() where id = $1`,
				p.id, state, reason); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"state": state},
				Activity: activity.Entry{Summary: "Allowed commit " + short(p.headSHA) + " of " + n + " (" + why + ") a preview of " + app.Name +
					". It gets no variables or secrets, always asks for the password, and builds with no cache.", TargetKind: "project", TargetID: app.ID.String()}}, nil
		}
	}
	reg.Register(actions.Definition{Name: "preview.allow", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin, Run: answer(true)})
	reg.Register(actions.Definition{Name: "preview.decline", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin, Run: answer(false)})
}
