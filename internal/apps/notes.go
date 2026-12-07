package apps

// The Stackstead way after an app was added (#738): a person adds a To do,
// keeps something non-standard as an exception (Teme's own backup, say),
// or moves an exception to the Stackstead way, where it becomes a To do.
// Developers and up, as ticking a To do and keeping the mail are.

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// noteMax is the longest note, in characters.
const noteMax = 300

func registerNotes(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "app.note_add", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ProjectID uuid.UUID
				Kind      string
				Text      string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			text := strings.Join(strings.Fields(in.Text), " ")
			if in.Kind != "todo" && in.Kind != "exception" {
				return actions.Result{}, actions.Invalid("Choose a To do or an exception.")
			}
			if text == "" {
				return actions.Result{}, actions.Invalid("Write what it is.")
			}
			if utf8.RuneCountInString(text) > noteMax {
				return actions.Result{}, actions.Invalid("Keep it under 300 characters.")
			}
			var name string
			if err := tx.QueryRow(ctx, `select name from projects where workspace_id = $1 and id = $2`, c.WorkspaceID, in.ProjectID).Scan(&name); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return actions.Result{}, projects.ErrNotFound
				}
				return actions.Result{}, err
			}
			var exists bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from project_notes where project_id = $1 and kind = $2 and text = $3 and done_at is null)`,
				in.ProjectID, in.Kind, text).Scan(&exists); err != nil {
				return actions.Result{}, err
			}
			if exists {
				return actions.Result{}, actions.Invalid(name + " already has that.")
			}
			id := uuid.Must(uuid.NewV7())
			if _, err := tx.Exec(ctx, `insert into project_notes (id, project_id, kind, text) values ($1, $2, $3, $4)`, id, in.ProjectID, in.Kind, text); err != nil {
				return actions.Result{}, err
			}
			summary := "Added a To do to " + name + ": " + text
			if in.Kind == "exception" {
				summary = "Kept an exception on " + name + ": " + text
			}
			return actions.Result{Output: map[string]any{"id": id},
				Activity: activity.Entry{Summary: summary, TargetKind: "project-note", TargetID: id.String()}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "app.note_move", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var text, name string
			err := tx.QueryRow(ctx, `update project_notes n set kind = 'todo', done_at = null from projects p
				where p.id = n.project_id and p.workspace_id = $1 and n.id = $2 and n.kind = 'exception' returning n.text, p.name`,
				c.WorkspaceID, in.ID).Scan(&text, &name)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Activity: activity.Entry{Summary: "Moved " + name + "'s exception to the Stackstead way, now a To do: " + text,
				TargetKind: "project-note", TargetID: in.ID.String()}}, nil
		},
	})
}
