package assistant

// The settings' actions, so every change is in Activity: an owner or admin
// sets the workspace's assistant up; an instance admin switches it for the
// whole installation. Never for an AI.

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// RegisterActions adds the assistant's settings actions.
func RegisterActions(reg *actions.Registry, box *secrets.Box) {
	reg.Register(actions.Definition{
		Name: "workspace.set_assistant", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				On              bool
				Provider, Model string
				Key             string
				CapCents        int
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if _, ok := Models[in.Provider]; !ok {
				return actions.Result{}, actions.Invalid("Choose Anthropic or OpenRouter.")
			}
			if !knownModel(in.Provider, in.Model) {
				return actions.Result{}, actions.Invalid("Choose one of the models offered for " + providerName(in.Provider) + ".")
			}
			if in.CapCents < 0 {
				return actions.Result{}, actions.Invalid("The cap cannot be below zero.")
			}
			if in.On && in.CapCents == 0 {
				return actions.Result{}, actions.Invalid("Set a monthly cap to turn the assistant on.")
			}
			var oldProvider string
			var hasKey bool
			if err := tx.QueryRow(ctx, `select assistant_provider, assistant_key_sealed is not null from workspaces where id = $1`, c.WorkspaceID).
				Scan(&oldProvider, &hasKey); err != nil {
				return actions.Result{}, err
			}
			key := strings.TrimSpace(in.Key)
			switch {
			case key != "":
				sealed, err := box.Seal([]byte(key), keyAAD(c.WorkspaceID))
				if err != nil {
					return actions.Result{}, err
				}
				if _, err := tx.Exec(ctx, `update workspaces set assistant_key_sealed = $2 where id = $1`, c.WorkspaceID, sealed); err != nil {
					return actions.Result{}, err
				}
			case hasKey && oldProvider != in.Provider:
				// A key is never sent to another provider than the one it was given for.
				return actions.Result{}, actions.Invalid("Paste a key for " + providerName(in.Provider) + ".")
			case in.On && !hasKey:
				return actions.Result{}, actions.Invalid("Paste a key to turn the assistant on.")
			}
			if _, err := tx.Exec(ctx, `update workspaces set assistant_on = $2, assistant_provider = $3, assistant_model = $4, assistant_cap_cents = $5 where id = $1`,
				c.WorkspaceID, in.On, in.Provider, in.Model, in.CapCents); err != nil {
				return actions.Result{}, err
			}
			summary := fmt.Sprintf("Set up the assistant: %s, %s, $%.2f a month", providerName(in.Provider), in.Model, float64(in.CapCents)/100)
			if !in.On {
				summary = "Turned the assistant off"
			}
			if key != "" {
				summary += "; a new key was saved"
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: summary, TargetKind: "workspace", TargetID: c.WorkspaceID.String()}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "platform.set_assistant", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Enabled bool }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update instance set assistant_enabled = $1 where id = 1`, in.Enabled); err != nil {
				return actions.Result{}, err
			}
			word := "off"
			if in.Enabled {
				word = "on"
			}
			return actions.Result{Output: map[string]any{"enabled": in.Enabled},
				Activity: activity.Entry{Summary: "Turned the assistant " + word + " for the installation", TargetKind: "installation"}}, nil
		},
	})
}

func providerName(p string) string {
	if p == OpenRouter {
		return "OpenRouter"
	}
	return "Anthropic"
}
