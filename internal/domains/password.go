// An app's password covers every address that shows it (#1181, the owner's
// decision of 2026-12-01): an address without a password of its own asks
// for the app's, unless it was made public on purpose with the switch "No
// password on this address", which only an address that serves the app can
// have. Redirecting addresses keep the password for older helpers (#1174).
package domains

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Which password an address asks for, as the API shows it.
const (
	PasswordOwn  = "own"  // its own
	PasswordApp  = "app"  // the app's, from another of its addresses
	PasswordNone = "none" // none: the app has none, or the switch is on
)

// appPassword is the app's password: the main address's own, or else the
// one its oldest own domain with a password has. nil when it has none.
func appPassword(own []Domain) *proto.BasicAuth {
	if m := mainOf(own); m != nil && m.BasicAuth != "" {
		return &proto.BasicAuth{Username: m.BasicAuth, PasswordHash: m.authHash}
	}
	for _, d := range own {
		if d.BasicAuth != "" {
			return &proto.BasicAuth{Username: d.BasicAuth, PasswordHash: d.authHash}
		}
	}
	return nil
}

// passwordFor is the password d's route asks for, and which kind it is,
// given the app's password app (nil when it has none).
func passwordFor(app *proto.BasicAuth, d Domain) (*proto.BasicAuth, string) {
	if d.BasicAuth != "" {
		return &proto.BasicAuth{Username: d.BasicAuth, PasswordHash: d.authHash}, PasswordOwn
	}
	// The switch opens only an address that shows the app; one that
	// redirects keeps the password for an older helper (#1174).
	if app == nil || (d.NoPassword && d.Role != RoleRedirect) {
		return nil, PasswordNone
	}
	return app, PasswordApp
}

// PasswordOf says which password the own domain host of an app asks for:
// PasswordOwn, PasswordApp or PasswordNone ("" when host is not one of own).
func PasswordOf(own []Domain, host string) string {
	for _, d := range own {
		if d.Host == host {
			_, kind := passwordFor(appPassword(own), d)
			return kind
		}
	}
	return ""
}

// AppHasPassword reports whether any of an app's own domains has a
// password, so the switch means something for it.
func AppHasPassword(own []Domain) bool { return appPassword(own) != nil }

// registerNoPassword adds domain.no_password: the switch "No password on
// this address". It applies at once, like any domain change, and Activity
// says which address is public, or protected again.
func registerNoPassword(reg *actions.Registry, push func(context.Context, uuid.UUID)) {
	reg.Register(actions.Definition{
		Name: "domain.no_password", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID
				On bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var svc uuid.UUID
			err := tx.QueryRow(ctx, `select service_id from domains where workspace_id = $1 and id = $2`, c.WorkspaceID, in.ID).Scan(&svc)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, svc)
			if err != nil {
				return actions.Result{}, err
			}
			// The app's row first, then the domain's, as every address change (#1174).
			if _, err := tx.Exec(ctx, `select 1 from services where id = $1 for update`, s.ID); err != nil {
				return actions.Result{}, err
			}
			var host, role, user string
			err = tx.QueryRow(ctx, `select host, role, coalesce(basic_auth_user, '') from domains where workspace_id = $1 and id = $2 and service_id = $3 for update`,
				c.WorkspaceID, in.ID, s.ID).Scan(&host, &role, &user)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			if in.On {
				own, err := OfService(ctx, tx, s.ID)
				if err != nil {
					return actions.Result{}, err
				}
				switch {
				case !AppHasPassword(own):
					return actions.Result{}, actions.Invalid(s.Name + " has no password, so " + host + " is already open to anyone. Nothing was changed.")
				case user != "":
					return actions.Result{}, actions.Invalid(host + " has a password of its own, so it stays protected. Nothing was changed.")
				case role == RoleRedirect:
					return actions.Result{}, actions.Invalid(host + " sends visitors to the main address, so it never shows " + s.Name + " without the main address's password. Nothing was changed; make it serve the app first if it should be public.")
				}
			}
			if _, err := tx.Exec(ctx, `update domains set no_password = $2 where id = $1`, in.ID, in.On); err != nil {
				return actions.Result{}, err
			}
			summary := host + " now shows " + s.Name + " without a password, on purpose: anyone with the address can open it. Its other addresses keep the app's password."
			if !in.On {
				summary = host + " asks for the app's password again, like the other addresses of " + s.Name + "."
			}
			_, _, server := where(ctx, tx, s)
			return actions.Result{
				Output:      map[string]any{"ok": true},
				Activity:    activity.Entry{Summary: summary, TargetKind: "domain", TargetID: in.ID.String()},
				AfterCommit: func() { push(context.Background(), server) },
			}, nil
		},
	})
}
