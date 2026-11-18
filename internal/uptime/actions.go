package uptime

// What admins change on a check: the path it asks for and a word the page
// must hold.

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// RegisterActions adds uptime.check.set and the check-in actions; public
// gives the dashboard's address, for check-in URLs.
func RegisterActions(reg *actions.Registry, now func() time.Time, public func() string) {
	reg.Register(actions.Definition{
		Name: "uptime.check.set", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID   uuid.UUID `json:"id"`
				Path string    `json:"path"`
				Word string    `json:"word"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			in.Path, in.Word = strings.TrimSpace(in.Path), strings.TrimSpace(in.Word)
			if in.Path == "" {
				in.Path = "/"
			}
			if !strings.HasPrefix(in.Path, "/") || len(in.Path) > 200 || strings.ContainsAny(in.Path, " \t\r\n") {
				return actions.Result{}, actions.Invalid("Write a path that starts with /, such as /health, with no spaces.")
			}
			if len(in.Word) > 100 {
				return actions.Result{}, actions.Invalid("Keep the word under 100 characters.")
			}
			var address string
			err := tx.QueryRow(ctx, `update uptime_checks set path = $3, word = $4 where id = $1 and workspace_id = $2 returning address`,
				in.ID, c.WorkspaceID, in.Path, in.Word).Scan(&address)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			summary := "Set the check of " + address + " to ask for " + in.Path
			if in.Word != "" {
				summary += " and expect " + in.Word
			}
			return actions.Result{Output: map[string]any{"id": in.ID, "path": in.Path, "word": in.Word},
				Activity: activity.Entry{Action: "uptime.check.set", TargetKind: "uptime-check", TargetID: in.ID.String(), Summary: summary + "."}}, nil
		},
	})
	registerCheckinActions(reg, now, public)
}
