// Package previews makes a preview copy for each pull request (#1306,
// decision 0019): an ordinary copy of the app named pr-<n>, deployed at the
// pull request's head commit, told to the pull request in one comment, and
// deleted when it closes. This file: an app's rules and the actions on them.
package previews

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// What happens to an outside pull request (a fork, a bot, or an author who
// is not an owner or member: decision 0019, "Who is trusted").
const (
	OutsideAsk   = "ask"   // it waits for an owner or admin to allow its commit
	OutsideNever = "never" // it never gets a preview
)

// Rules are an app's preview rules, as Copies & previews shows them.
type Rules struct {
	ProjectID uuid.UUID `json:"projectId"`
	On        bool      `json:"on"`
	// From is the copy previews are copied from: the one an admin chose, or
	// else the app's first copy that is not production, else production.
	// nil when the app has no copy.
	From *uuid.UUID `json:"fromEnvironmentId"`
	// KeepDays: 0 deletes a preview when its pull request closes, 3 three
	// days after.
	KeepDays    int    `json:"keepDays"`
	Password    bool   `json:"password"`
	HasPassword bool   `json:"hasPassword"`
	MaxOpen     int    `json:"maxOpen"`
	Outside     string `json:"outside"`
}

// Get reads an app's rules, or the defaults before an admin saves any.
func Get(ctx context.Context, q db.Querier, ws, project uuid.UUID) (Rules, error) {
	r := Rules{ProjectID: project, Password: true, MaxOpen: 3, Outside: OutsideAsk}
	err := q.QueryRow(ctx, `select enabled, from_environment_id, keep_days, password, password_hash <> '', max_open, outside
		from preview_rules where workspace_id = $1 and project_id = $2`, ws, project).Scan(&r.On, &r.From, &r.KeepDays, &r.Password, &r.HasPassword, &r.MaxOpen, &r.Outside)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return r, err
	}
	if r.From == nil {
		if r.From, err = defaultFrom(ctx, q, ws, project); err != nil {
			return r, err
		}
	}
	return r, nil
}

// Missing says what a GitHub installation has not granted that previews
// need ("" when nothing): pull_requests write and the pull_request event.
type Missing func(ctx context.Context, installationID int64) (string, error)

// Push sends a server what it runs again (deploys.Engine.PushDesired), so
// its previews' addresses ask for the password the rules say.
type Push func(ctx context.Context, server uuid.UUID)

// RegisterActions adds the rules' actions to reg. missing asks GitHub; turning
// previews on is refused until it says nothing is missing. push, optional,
// is told each server running a preview of the app when its password or
// the password rule changes.
func RegisterActions(reg *actions.Registry, box *secrets.Box, missing Missing, push Push) {
	registerApprovals(reg)
	reg.Register(actions.Definition{
		Name: "previews.set", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ProjectID         uuid.UUID
				On                *bool
				FromEnvironmentID *uuid.UUID
				KeepDays          *int
				Password          *bool
				NewPassword       bool // make a new password; it is shown once in the answer
				MaxOpen           *int
				Outside           *string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `select 1 from projects where workspace_id = $1 and id = $2 for update`, c.WorkspaceID, p.ID); err != nil {
				return actions.Result{}, err
			}
			r, err := Get(ctx, tx, c.WorkspaceID, p.ID)
			if err != nil {
				return actions.Result{}, err
			}
			fromChanged := false
			if in.FromEnvironmentID != nil {
				var ok bool
				if err := tx.QueryRow(ctx, `select exists (select 1 from environments where workspace_id = $1 and project_id = $2 and id = $3 and pull_request is null)`,
					c.WorkspaceID, p.ID, *in.FromEnvironmentID).Scan(&ok); err != nil {
					return actions.Result{}, err
				}
				if !ok {
					return actions.Result{}, actions.Invalid("Previews are copied from one of " + p.Name + "'s own copies, never from a preview. Choose one of them.")
				}
				fromChanged = r.From == nil || *r.From != *in.FromEnvironmentID
				r.From = in.FromEnvironmentID
			}
			if in.KeepDays != nil {
				if *in.KeepDays != 0 && *in.KeepDays != 3 {
					return actions.Result{}, actions.Invalid("A preview is deleted when its pull request closes, or 3 days after.")
				}
				r.KeepDays = *in.KeepDays
			}
			if in.Password != nil {
				r.Password = *in.Password
			}
			if in.MaxOpen != nil {
				if *in.MaxOpen < 1 || *in.MaxOpen > 6 {
					return actions.Result{}, actions.Invalid("Allow between 1 and 6 previews at once.")
				}
				r.MaxOpen = *in.MaxOpen
			}
			if in.Outside != nil {
				if *in.Outside != OutsideAsk && *in.Outside != OutsideNever {
					return actions.Result{}, actions.Invalid("For a pull request from outside, choose to ask an owner or admin first, or never.")
				}
				r.Outside = *in.Outside
			}
			turningOn := in.On != nil && *in.On && !r.On
			if in.On != nil {
				r.On = *in.On
			}
			if r.On && r.From == nil {
				return actions.Result{}, actions.Invalid(p.Name + " has no copy to make previews from.")
			}
			// Switching on, or changing the copy previews come from while
			// they are on, checks what previews need (owner's review of
			// #1374, 1, 3 and 4).
			if turningOn || r.On && fromChanged {
				if domain, err := appDomainOf(ctx, tx, c.WorkspaceID); err != nil {
					return actions.Result{}, err
				} else if domain == "" {
					return actions.Result{}, actions.Invalid(NeedsAppDomain)
				}
				inst, repos, err := sourceOf(ctx, tx, c.WorkspaceID, *r.From)
				if err != nil {
					return actions.Result{}, err
				}
				if inst == 0 {
					return actions.Result{}, actions.Invalid(p.Name + "'s copy previews come from is not built from a GitHub repository, so it has no pull requests to preview.")
				}
				if repos > 1 {
					return actions.Result{}, actions.Invalid(p.Name + "'s copy previews come from builds parts from more than one repository, so a pull request's number doesn't say which one. Previews work for an app built from one repository.")
				}
				if missing == nil {
					return actions.Result{}, actions.Invalid("Stackstead can't ask GitHub what it may do here, so previews stay off.")
				}
				lack, err := missing(ctx, inst)
				if err != nil {
					return actions.Result{}, fmt.Errorf("could not ask GitHub what the app may do: %w", err)
				}
				if lack != "" {
					return actions.Result{}, actions.Invalid("GitHub has not given Stackstead " + lack + " yet. Add it on the GitHub App's settings page, under Permissions & events, accept it on the installation, then switch previews on again.")
				}
			}
			out := map[string]any{"ok": true}
			var hash string
			var sealed []byte
			// Made on the first save, so a preview always has one to ask for.
			if in.NewPassword || !r.HasPassword {
				pw := databases.Password()[:20]
				h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
				if err != nil {
					return actions.Result{}, err
				}
				if sealed, err = box.Seal([]byte(pw), passwordAAD(p.ID)); err != nil {
					return actions.Result{}, err
				}
				hash = string(h)
				out["password"] = pw
				out["username"] = "preview"
			}
			if _, err := tx.Exec(ctx, `insert into preview_rules (project_id, workspace_id, enabled, from_environment_id, keep_days, password, max_open, outside, password_hash, password_sealed)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)
				on conflict (project_id) do update set enabled = $3, from_environment_id = $4, keep_days = $5, password = $6,
					max_open = $7, outside = $8, password_hash = case when $9 = '' then preview_rules.password_hash else $9 end,
					password_sealed = case when $9 = '' then preview_rules.password_sealed else $10 end, updated_at = now()`,
				p.ID, c.WorkspaceID, r.On, r.From, r.KeepDays, r.Password, r.MaxOpen, r.Outside, hash, sealed); err != nil {
				return actions.Result{}, err
			}
			// Every open preview of the app is read again under the new
			// rules (review of step 3): one waiting is never made after
			// previews were switched off or forks set to "never".
			if _, err := tx.Exec(ctx, `update previews set sync_due = true, retry_at = null where workspace_id = $1 and project_id = $2 and state <> 'closed'`,
				c.WorkspaceID, p.ID); err != nil {
				return actions.Result{}, err
			}
			// The preview password changed, or whether it is asked: the
			// servers running the app's previews are told at once (#1306 4d).
			var servers []uuid.UUID
			if push != nil && (in.NewPassword || in.Password != nil) {
				rows, err := tx.Query(ctx, `select distinct server_id from environments where workspace_id = $1 and project_id = $2 and pull_request is not null and server_id is not null`,
					c.WorkspaceID, p.ID)
				if err != nil {
					return actions.Result{}, err
				}
				if servers, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
					return actions.Result{}, err
				}
			}
			words := "Changed the preview rules of " + p.Name + "."
			switch {
			case turningOn:
				words = "Switched on a preview for each pull request of " + p.Name + "."
			case in.On != nil && !*in.On:
				words = "Switched off previews of " + p.Name + ". Open previews stay until their pull requests close."
			}
			if in.NewPassword {
				words += " Made a new preview password."
			}
			return actions.Result{
				Output:   out,
				Activity: activity.Entry{Summary: words, TargetKind: "project", TargetID: p.ID.String()},
				AfterCommit: func() {
					for _, server := range servers {
						push(context.WithoutCancel(ctx), server)
					}
				},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "previews.reveal_password", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ProjectID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			p, err := projects.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ProjectID)
			if err != nil {
				return actions.Result{}, err
			}
			var sealed []byte
			err = tx.QueryRow(ctx, `select password_sealed from preview_rules where workspace_id = $1 and project_id = $2`, c.WorkspaceID, p.ID).Scan(&sealed)
			if errors.Is(err, pgx.ErrNoRows) || err == nil && sealed == nil {
				return actions.Result{}, actions.Invalid(p.Name + " has no preview password yet.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			pw, err := box.Open(sealed, passwordAAD(p.ID))
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"username": "preview", "password": string(pw)},
				Activity: activity.Entry{Summary: "Revealed the preview password of " + p.Name + ".", TargetKind: "project", TargetID: p.ID.String()},
			}, nil
		},
	})
}

func passwordAAD(project uuid.UUID) string { return "preview_rules:" + project.String() }

// defaultFrom is the copy previews come from until an admin picks one: the
// app's first copy that is not production (by the mark, #1348), else
// production. A preview is never one.
func defaultFrom(ctx context.Context, q db.Querier, ws, project uuid.UUID) (*uuid.UUID, error) {
	var id uuid.UUID
	err := q.QueryRow(ctx, `select e.id from environments e join projects p on p.id = e.project_id
		where e.workspace_id = $1 and e.project_id = $2 and e.pull_request is null
		order by (e.id is not distinct from p.production_env_id), e.created_at, e.id limit 1`, ws, project).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &id, nil
}

// NeedsAppDomain is why previews can't be on without a workspace app
// domain (decision 0019, question 10).
const NeedsAppDomain = "Previews need an app domain (Settings, Domains), so each preview is covered by its wildcard certificate."

// appDomainOf is the workspace's app domain, or "".
func appDomainOf(ctx context.Context, q db.Querier, ws uuid.UUID) (string, error) {
	var d *string
	if err := q.QueryRow(ctx, `select app_domain from workspaces where id = $1`, ws).Scan(&d); err != nil {
		return "", err
	}
	if d == nil {
		return "", nil
	}
	return *d, nil
}

// sourceOf is the GitHub installation the copy's parts build from (0 when
// none does), and how many repositories they build from.
func sourceOf(ctx context.Context, q db.Querier, ws, env uuid.UUID) (inst int64, repos int, err error) {
	err = q.QueryRow(ctx, `select coalesce((array_agg((s.source->'git'->>'installationId')::bigint order by s.created_at, s.id))[1], 0),
			count(distinct s.source->'git'->>'repoId')
		from services s where s.workspace_id = $1 and s.environment_id = $2 and s.source->>'active' = 'git'`, ws, env).Scan(&inst, &repos)
	return inst, repos, err
}
