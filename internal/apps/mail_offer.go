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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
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
	// A part with the switch on is offered too when a mail variable of its
	// own stops the fill: it gets none of the workspace's mail (#1286 review).
	rows, err := q.Query(ctx, `select s.id, s.use_workspace_mail from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and e.project_id = $2 and s.kind = 'app'
		  and (s.use_workspace_mail or not exists (select 1 from project_notes n where n.project_id = $2 and n.kind = 'exception' and n.part = s.name and n.text = $3))
		order by e.created_at, s.name`, ws, project, keepMailText)
	if err != nil {
		return nil, err
	}
	type part struct {
		id uuid.UUID
		on bool
	}
	parts, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (part, error) {
		var p part
		return p, r.Scan(&p.id, &p.on)
	})
	if err != nil {
		return nil, err
	}
	var out []MailOffer
	for _, p := range parts {
		s, err := services.Get(ctx, q, a, ws, p.id)
		if err != nil {
			return nil, err
		}
		own, kept, err := ownSMTP(ctx, q, ws, s)
		if err != nil {
			return nil, err
		}
		// Only its own SMTP settings, all on the part itself: a shared one
		// belongs to other parts too, and removing it is not this offer's.
		// A shared sender only stays (#1286 review).
		if len(own) == 0 || len(blocking(kept)) > 0 {
			continue
		}
		label := appName
		if s.Name != appName {
			label = appName + "'s " + s.Name
		}
		words := label + " sets its own mail server (" + strings.Join(own, ", ") + "). The workspace's mail, " +
			notify.ProviderName(m.Host) + ", can send for it instead and follow a change of provider by itself."
		if p.on {
			words = label + " is switched to the workspace's mail, but sets its own mail server (" + strings.Join(own, ", ") +
				"), so none of the workspace's mail is filled. Use removes " + notify.Words(own) + " at its next deploy."
		}
		if len(kept) > 0 {
			words += " " + notify.Words(kept) + " stays, shared by the whole environment: it sends from that address unless you remove it there."
		}
		out = append(out, MailOffer{ServiceID: s.ID, Part: s.Name, Remove: own, Words: words})
	}
	return out, nil
}

// ownSMTP is the mail names the part sets on itself, which Use removes, and
// those its environment shares, which stay after Use (a name can be in
// both). Its own sender names (EMAIL_FROM, MAIL_FROM) come with them, with
// the switch on or off: switching to the workspace's mail sends as the
// workspace (#716, #1286 and #1292 reviews). Values copied from .env.example
// are not its own. Nothing when no mail server or login of its own stops the
// fill.
func ownSMTP(ctx context.Context, q db.Querier, ws uuid.UUID, s services.Service) ([]string, []string, error) {
	// What the next dashboard deploy has: once Use removed them, they are
	// gone from it, and that deploy fills the workspace's mail.
	ctx = variables.ForDeploy(ctx, variables.Next)
	own, err := notify.OwnMailVariables(ctx, q, ws, s.ID)
	if err != nil || len(own) == 0 {
		return nil, nil, err
	}
	senders, err := notify.OwnSenderVariables(ctx, q, ws, s.ID)
	if err != nil {
		return nil, nil, err
	}
	names := append(own, senders...)
	set, err := notify.MailVariablesSet(ctx, q, ws, s.ID)
	if err != nil {
		return nil, nil, err
	}
	in := func(l []string) []string {
		return slices.DeleteFunc(slices.Clone(names), func(n string) bool { return !slices.Contains(l, n) })
	}
	return in(set.Part), in(set.Shared), nil
}

// blocking are the names in kept that still stop the fill after Use: a
// shared mail server or login (a shared sender only stays).
func blocking(kept []string) []string {
	return slices.DeleteFunc(slices.Clone(kept), func(n string) bool {
		return slices.Contains(notify.SenderNames(notify.FrameworkUnknown), n)
	})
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
			// Keeping its own mail server ends the switch: it was filling
			// nothing beside it (#1286 review).
			off, err := tx.Exec(ctx, `update services set use_workspace_mail = false where workspace_id = $1 and id = $2 and use_workspace_mail`, c.WorkspaceID, s.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := notify.CloseMailStopped(ctx, tx, c.WorkspaceID, s.ID, "Mail stopped closed: "+appName+"'s "+s.Name+" keeps its own mail server."); err != nil {
				return actions.Result{}, err
			}
			summary := "Kept " + appName + "'s own mail server for " + s.Name + ", as an exception to the Stackstead way."
			if off.RowsAffected() > 0 {
				summary = "Kept " + appName + "'s own mail server for " + s.Name + ", as an exception to the Stackstead way, and turned off the workspace's mail for it."
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: summary, TargetKind: "service", TargetID: s.ID.String()}}, nil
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
			var on bool
			if err := tx.QueryRow(ctx, `select use_workspace_mail from services where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID).Scan(&on); err != nil {
				return actions.Result{}, err
			}
			own, kept, err := ownSMTP(ctx, tx, c.WorkspaceID, s)
			if err != nil {
				return actions.Result{}, err
			}
			// A shared sender only stays; a shared login or server is not
			// this part's to remove.
			if shared := blocking(kept); len(shared) > 0 {
				return actions.Result{}, actions.Invalid(notify.Words(shared) + " is shared by the whole environment. Remove it there first.")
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
