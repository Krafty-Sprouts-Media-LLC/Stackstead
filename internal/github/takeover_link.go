package github

// Linking a taken-over app's installations (#1657). Taking the app over
// with its private key proves the instance admin controls the installations
// on the app owner's account, so an instance admin who owns the workspace
// links them without the #160 per-person check;
// an installation on any other account is never linked this way.

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// TakenOverInstallation is one installation of a taken-over app, as the
// workspace sees it.
type TakenOverInstallation struct {
	InstallationID int64  `json:"installationId"`
	Account        string `json:"account"`
	AccountType    string `json:"accountType"`
	OnOwner        bool   `json:"onOwner"`    // on the app owner's account: linkable
	LinkedHere     bool   `json:"linkedHere"` // already linked to this workspace
	LinkedElse     bool   `json:"linkedElsewhere"`
}

func takenOver(ctx context.Context, q db.Querier) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists (select 1 from github_apps where taken_over_at is not null)`).Scan(&ok)
	return ok, err
}

// TakenOverInstallations lists the taken-over app's installations for
// workspace ws; none when the app was not taken over.
func TakenOverInstallations(ctx context.Context, q db.Querier, box *secrets.Box, c *Client, ws uuid.UUID) ([]TakenOverInstallation, error) {
	if ok, err := takenOver(ctx, q); err != nil || !ok {
		return []TakenOverInstallation{}, err
	}
	a, err := LoadApp(ctx, q, box, c)
	if err != nil {
		return nil, err
	}
	jwt, err := a.JWT()
	if err != nil {
		return nil, err
	}
	list, err := c.AppInstallations(ctx, jwt)
	if err != nil {
		return nil, err
	}
	out := make([]TakenOverInstallation, 0, len(list))
	for _, i := range list {
		t := TakenOverInstallation{InstallationID: i.ID, Account: i.Account.Login, AccountType: i.Account.Type, OnOwner: strings.EqualFold(i.Account.Login, a.OwnerLogin)}
		var owner uuid.UUID
		var removed bool
		if err := q.QueryRow(ctx, `select workspace_id, removed_at is not null from github_installations where installation_id = $1`, i.ID).Scan(&owner, &removed); err == nil {
			t.LinkedHere = owner == ws && !removed
			t.LinkedElse = owner != ws
		}
		out = append(out, t)
	}
	return out, nil
}

func registerLinkTakenOver(reg *actions.Registry, box *secrets.Box, o Options) {
	reg.Register(actions.Definition{
		Name: "github.link_taken_over", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			// Taking the app over proved the instance admin controls the owner's
			// installations, not a workspace's owner: both are needed, or a
			// client workspace could take the business's repositories.
			if !c.Actor.InstanceAdmin {
				return actions.Result{}, actions.Invalid("An instance admin who owns this workspace links the taken-over app's installations.")
			}
			var in struct{ InstallationID int64 }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if ok, err := takenOver(ctx, tx); err != nil {
				return actions.Result{}, err
			} else if !ok {
				return actions.Result{}, actions.Invalid("This app was made by this control server: add GitHub accounts with Add a GitHub account.")
			}
			a, err := LoadApp(ctx, tx, box, o.client())
			if err != nil {
				return actions.Result{}, err
			}
			jwt, err := a.JWT()
			if err != nil {
				return actions.Result{}, err
			}
			inst, err := a.Client.Installation(ctx, jwt, in.InstallationID)
			if IsNotFound(err) {
				return actions.Result{}, actions.Invalid("GitHub does not know this installation of the app.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			if !strings.EqualFold(inst.Account.Login, a.OwnerLogin) {
				return actions.Result{}, actions.Invalid("This installation is on " + inst.Account.Login + ", not on the app's owner " + a.OwnerLogin +
					". It can't be linked from here: install the app on " + inst.Account.Login + " from Add a GitHub account.")
			}
			inst, repos, err := a.Installed(ctx, in.InstallationID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := LinkInstallation(ctx, tx, c.WorkspaceID, inst, repos); err != nil {
				return actions.Result{}, err
			}
			n := strconv.Itoa(len(repos)) + " repositories"
			if len(repos) == 1 {
				n = "1 repository"
			}
			return actions.Result{
				Output:   map[string]any{"account": inst.Account.Login, "repositories": len(repos)},
				Activity: activity.Entry{Summary: "Linked the taken-over app's installation on " + inst.Account.Login + " (" + n + ") to this workspace."},
			}, nil
		},
	})
}
