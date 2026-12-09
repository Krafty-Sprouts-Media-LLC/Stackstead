// Actions for connecting GitHub: instance admins create (or replace) the
// app; workspace owners and admins install it on their accounts and
// organisations. Every step goes through the action layer and Activity.
package github

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Options are what the GitHub actions talk to.
type Options struct {
	BaseURL   string        // GitHub's web address; empty means https://github.com
	Client    *Client       // nil: NewClient(BaseURL)
	PublicURL func() string // the control server's address, for the manifest
	// AccessLost marks the services building from an installation's
	// repositories (services.SourceAccessLost); repoID 0 is all of them.
	AccessLost func(ctx context.Context, q db.Querier, installationID, repoID int64) error
}

func (o Options) base() string {
	if o.BaseURL == "" {
		return "https://github.com"
	}
	return strings.TrimRight(o.BaseURL, "/")
}

func (o Options) client() *Client {
	if o.Client != nil {
		return o.Client
	}
	return NewClient(o.base())
}

// InstallURL is where a workspace admin installs the app, carrying state.
func InstallURL(base, slug, state string) string {
	return strings.TrimRight(base, "/") + "/apps/" + slug + "/installations/new?state=" + state
}

// RegisterActions adds the GitHub actions.
func RegisterActions(reg *actions.Registry, box *secrets.Box, o Options) {
	registerHookActions(reg, box, o)
	registerTakeOver(reg, box, o)
	registerLinkTakenOver(reg, box, o)
	registerCallbackDone(reg, o)
	reg.Register(actions.Definition{
		Name: "github.connect", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			// Public: an app on a personal account that its organisations can
			// install too. A private app installs only on the account that owns
			// it (#766).
			var in struct {
				Org    string
				Public bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var n int
			if err := tx.QueryRow(ctx, `select count(*) from github_apps`).Scan(&n); err != nil {
				return actions.Result{}, err
			}
			if n > 0 {
				return actions.Result{}, actions.Invalid("GitHub is already connected. Replace the app first if you need a new one.")
			}
			org := strings.TrimSpace(in.Org)
			state, err := StartSetup(ctx, tx, c.Actor.UserID, PurposeManifest)
			if err != nil {
				return actions.Result{}, err
			}
			where := "your GitHub account"
			if org != "" {
				where = "the GitHub organisation " + org
			}
			m := ManifestFor(o.PublicURL(), org)
			m.Public = in.Public
			if in.Public {
				where += ", public so your other accounts and organisations can install it"
			}
			return actions.Result{
				Output:   map[string]any{"url": NewAppURL(o.base(), org, state), "manifest": m},
				Activity: activity.Entry{Summary: "Started connecting GitHub: creating the Stackstead app on " + where + "."},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "github.save_app", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Code string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			conv, err := o.client().ConvertManifest(ctx, in.Code)
			if err != nil {
				return actions.Result{}, actions.Invalid("GitHub did not finish creating the app (" + err.Error() + "). Start again from Settings.")
			}
			id, err := SaveApp(ctx, tx, box, conv, o.base())
			if err != nil {
				return actions.Result{}, err
			}
			// The manifest sent GitHub this address for the webhook (#1657).
			if _, err := tx.Exec(ctx, `update github_apps set hook_url = $2, hook_checked_at = now() where id = $1`, id, HookURL(o.PublicURL())); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"slug": conv.Slug},
				Activity: activity.Entry{Summary: "Connected GitHub: the app " + conv.Slug + " was created on " + conv.Owner.Login + ". Its keys are kept encrypted on this server.", TargetKind: "github_app", TargetID: id.String()},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "github.replace", Risk: actions.RiskNeverAI, InstanceLevel: true,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var slug string
			if err := tx.QueryRow(ctx, `delete from github_apps returning slug`).Scan(&slug); err != nil {
				return actions.Result{}, actions.Invalid("GitHub is not connected, so there is nothing to replace.")
			}
			rows, err := tx.Query(ctx, `update github_installations set removed_at = now() where removed_at is null returning installation_id`)
			if err != nil {
				return actions.Result{}, err
			}
			ids, err := pgx.CollectRows(rows, pgx.RowTo[int64])
			if err != nil {
				return actions.Result{}, err
			}
			// Every service building from Git shows its access was removed.
			for _, id := range ids {
				if o.AccessLost != nil {
					if err := o.AccessLost(ctx, tx, id, 0); err != nil {
						return actions.Result{}, err
					}
				}
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Removed the GitHub app " + slug + " so a new one can be created. Services that build from Git stop deploying on push until GitHub is connected again. Delete the old app on GitHub too."},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "github.install_link", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var slug string
			if err := tx.QueryRow(ctx, `select slug from github_apps`).Scan(&slug); err != nil {
				return actions.Result{}, ErrNoApp
			}
			state, err := StartSetup(ctx, tx, c.Actor.UserID, PurposeInstall(c.WorkspaceID))
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output:   map[string]any{"url": InstallURL(o.base(), slug, state)},
				Activity: activity.Entry{Summary: "Started adding a GitHub account or organisation."},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "github.link_installation", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				InstallationID int64
				Code           string // GitHub's one-time code for the person who installed
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			app, err := LoadApp(ctx, tx, box, o.client())
			if err != nil {
				return actions.Result{}, err
			}
			// The installation number comes from an address anyone can
			// write, so nothing is linked until GitHub says this person
			// can reach it and manages every repository it covers. There
			// is no way to link without the code.
			inst, repos, err := app.VerifyInstaller(ctx, in.Code, in.InstallationID)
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
				Activity: activity.Entry{Summary: "Connected the GitHub " + strings.ToLower(inst.Account.Type) + " " + inst.Account.Login + " (" + n + ")."},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "github.unlink_installation", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var login string
			var instID int64
			if err := tx.QueryRow(ctx, `update github_installations set removed_at = now() where id = $1 and workspace_id = $2 and removed_at is null returning account_login, installation_id`,
				in.ID, c.WorkspaceID).Scan(&login, &instID); err != nil {
				return actions.Result{}, projects.ErrNotFound
			}
			if o.AccessLost != nil {
				if err := o.AccessLost(ctx, tx, instID, 0); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{
				Output:   map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Disconnected the GitHub account " + login + ". Services that build from its repositories stop deploying on push. Uninstall the app on GitHub too."},
			}, nil
		},
	})
}
