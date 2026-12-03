package apps

// The Stackstead way offers the workspace's mail (Phase 10, mail, design
// section 4): to an app part that sets its own SMTP mail settings, when the
// workspace has a key for apps. Keep records an exception and the offer goes
// away; Use removes only the variables it lists (at the next deploy) and
// turns the switch on. An app that sends through a provider's API key (like
// ZEPTOMAIL_TOKEN) is never offered it: its code calls the API, so mail
// settings would change nothing.

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// keepMailText is the exception Keep records; its part names the part.
const keepMailText = "Sends mail through its own mail server, not the workspace's mail."

// MailOffer is one part offered the workspace's mail.
type MailOffer struct {
	ServiceID uuid.UUID `json:"serviceId"`
	Part      string    `json:"part"`
	// Words: "Telema sets its own mail server …".
	Words string `json:"words"`
	// Remove: the part's own variables Use would remove, sorted.
	Remove []string `json:"remove"`
}

// MailOffers are the offers for an app's parts.
func MailOffers(ctx context.Context, q db.Querier, a actions.Actor, ws, project uuid.UUID) ([]MailOffer, error) {
	st, err := notify.GetAppsState(ctx, q, ws)
	if err != nil || !st.Configured {
		return nil, err
	}
	m, err := notify.GetMail(ctx, q, &ws)
	if err != nil || m == nil {
		return nil, err
	}
	var appName string
	if err := q.QueryRow(ctx, `select name from projects where workspace_id = $1 and id = $2`, ws, project).Scan(&appName); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `select s.id from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and e.project_id = $2 and s.kind = 'app' and not s.use_workspace_mail
		  and not exists (select 1 from project_notes n where n.project_id = $2 and n.kind = 'exception' and n.part = s.name and n.text = $3)
		order by e.created_at, s.name`, ws, project, keepMailText)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	var out []MailOffer
	for _, id := range ids {
		s, err := services.Get(ctx, q, a, ws, id)
		if err != nil {
			return nil, err
		}
		own, shared, err := ownSMTP(ctx, q, ws, s)
		if err != nil {
			return nil, err
		}
		// Only its own SMTP settings, all on the part itself: a shared one
		// belongs to other parts too, and removing it is not this offer's.
		if len(own) == 0 || shared {
			continue
		}
		label := appName
		if s.Name != appName {
			label = appName + "'s " + s.Name
		}
		out = append(out, MailOffer{ServiceID: s.ID, Part: s.Name, Remove: own,
			Words: label + " sets its own mail server (" + strings.Join(own, ", ") + "). The workspace's mail, " +
				notify.ProviderName(m.Host) + ", can send for it instead and follow a change of provider by itself."})
	}
	return out, nil
}

// ownSMTP is the mail names the part sets itself, and whether any of them is
// shared by its environment rather than its own. Its own sender names
// (EMAIL_FROM, MAIL_FROM) come with them: switching to the workspace's mail
// sends as the workspace (#716).
func ownSMTP(ctx context.Context, q db.Querier, ws uuid.UUID, s services.Service) ([]string, bool, error) {
	own, err := notify.OwnMailVariables(ctx, q, ws, s.ID)
	if err != nil || len(own) == 0 {
		return nil, false, err
	}
	var shared bool
	if err := q.QueryRow(ctx, `select exists (select 1 from variables where workspace_id = $1 and environment_id = $2
		and service_id is null and name = any($3) and (next is not null or live is not null))`, ws, s.EnvironmentID, own).Scan(&shared); err != nil {
		return nil, false, err
	}
	rows, err := q.Query(ctx, `select name from variables where workspace_id = $1 and service_id = $2 and name = any($3)
		and (next is not null or live is not null) order by name`, ws, s.ID, notify.SenderNames(notify.FrameworkUnknown))
	if err != nil {
		return nil, false, err
	}
	senders, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, false, err
	}
	return append(own, senders...), shared, nil
}

// registerMailOffer adds apps.mail.keep and apps.mail.use: developers and up.
func registerMailOffer(reg *actions.Registry) {
	part := func(ctx context.Context, tx pgx.Tx, c actions.Call) (services.Service, string, error) {
		var in struct {
			ServiceID uuid.UUID `json:"serviceId"`
		}
		if err := c.Decode(&in); err != nil {
			return services.Service{}, "", err
		}
		s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
		if err != nil {
			return s, "", err
		}
		var appName string
		if err := tx.QueryRow(ctx, `select name from projects where id = $1`, s.ProjectID).Scan(&appName); err != nil {
			return s, "", err
		}
		return s, appName, nil
	}
	reg.Register(actions.Definition{
		Name: "apps.mail.keep", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			s, appName, err := part(ctx, tx, c)
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `insert into project_notes (id, project_id, kind, text, part)
				select $1, $2, 'exception', $3, $4
				where not exists (select 1 from project_notes where project_id = $2 and kind = 'exception' and part = $4 and text = $3)`,
				uuid.Must(uuid.NewV7()), s.ProjectID, keepMailText, s.Name); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Kept " + appName + "'s own mail server for " + s.Name + ", as an exception to the Stackstead way.",
					TargetKind: "service", TargetID: s.ID.String()}}, nil
		},
	})
	reg.Register(actions.Definition{
		Name: "apps.mail.use", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			s, appName, err := part(ctx, tx, c)
			if err != nil {
				return actions.Result{}, err
			}
			if st, err := notify.GetAppsState(ctx, tx, c.WorkspaceID); err != nil {
				return actions.Result{}, err
			} else if !st.Configured {
				return actions.Result{}, actions.Invalid("Add a key for apps in Settings, Mail first.")
			}
			own, shared, err := ownSMTP(ctx, tx, c.WorkspaceID, s)
			if err != nil {
				return actions.Result{}, err
			}
			if shared {
				return actions.Result{}, actions.Invalid("Some of its mail variables are shared by the whole environment. Remove them there first.")
			}
			// Only the part's own mail variables: removed at the next deploy
			// (gone now if they never went live).
			if _, err := tx.Exec(ctx, `delete from variables where workspace_id = $1 and service_id = $2 and name = any($3) and live is null`,
				c.WorkspaceID, s.ID, own); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update variables set next = null, next_value_sealed = null, updated_at = now()
				where workspace_id = $1 and service_id = $2 and name = any($3)`, c.WorkspaceID, s.ID, own); err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update services set use_workspace_mail = true, workspace_mail_at = now()
				where workspace_id = $1 and id = $2 and not use_workspace_mail`, c.WorkspaceID, s.ID); err != nil {
				return actions.Result{}, err
			}
			removed := slices.Clone(own)
			return actions.Result{Output: map[string]any{"ok": true, "removed": removed},
				Activity: activity.Entry{Summary: "Moved " + appName + "'s " + s.Name + " to the workspace's mail: removing " + strings.Join(removed, ", ") +
					" and turning on the workspace's mail, at its next deploy.", TargetKind: "service", TargetID: s.ID.String()}}, nil
		},
	})
}
