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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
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

// appPasswordOf is the app's password wherever it is read (#1185): its own
// domains' (appPassword), or for a restore's test copy the password the
// restore showed once. nil when it has none; an error when the restore could
// not be read, so a copy is never served open because of a failed query.
func appPasswordOf(ctx context.Context, q db.Querier, service uuid.UUID, own []Domain) (*proto.BasicAuth, error) {
	if p := appPassword(own); p != nil {
		return p, nil
	}
	var user, hash string
	err := q.QueryRow(ctx, `select r.username, r.password_hash from restores r join services c on c.id = $1 and c.workspace_id = r.workspace_id
		where c.restore_of is not null and r.copies ->> c.restore_of::text = c.id::text and r.password_hash <> ''
		order by r.created_at desc limit 1`, service).Scan(&user, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &proto.BasicAuth{Username: user, PasswordHash: hash}, nil
}

// Passwords says which password each own domain of the app service asks
// for, by the domain's id:
// PasswordOwn, PasswordApp or PasswordNone. It also says whether the app has
// a password at all, so the switch means something for it. It reads the
// same password the routes use, a restore copy's included.
func Passwords(ctx context.Context, q db.Querier, service uuid.UUID, own []Domain) (map[uuid.UUID]string, bool, error) {
	app, err := appPasswordOf(ctx, q, service, own)
	if err != nil {
		return nil, false, err
	}
	kinds := make(map[uuid.UUID]string, len(own))
	for _, d := range own {
		_, kinds[d.ID] = passwordFor(app, d)
	}
	return kinds, app != nil, nil
}

// clearNoPassword turns the switch off on every address of service once the
// app has no password left (#1185), so a password added later covers every
// address again, as on an app that never had one. It reports whether any
// address had it on.
func clearNoPassword(ctx context.Context, tx pgx.Tx, ws, service uuid.UUID) (bool, error) {
	own, err := OfService(ctx, tx, service)
	if err != nil {
		return false, err
	}
	if app, err := appPasswordOf(ctx, tx, service, own); err != nil || app != nil {
		return false, err
	}
	tag, err := tx.Exec(ctx, `update domains set no_password = false where workspace_id = $1 and service_id = $2 and no_password`, ws, service)
	return tag.RowsAffected() > 0, err
}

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
				app, err := appPasswordOf(ctx, tx, s.ID, own)
				if err != nil {
					return actions.Result{}, err
				}
				switch {
				case app == nil:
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
