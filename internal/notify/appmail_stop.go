package notify

// A deploy that fills fewer of the workspace's mail names than the one
// before, for a part with the switch on, says so (#1286 review): a variable
// of the part's own (MAIL_SERVER, SMTP_PASSWORD) stops the fill, so the
// apps' password is never paired with the app's own server, and without a
// word its mail would stop at its next deploy. The deploy log says it, an
// alert on the part says it, and both name what blocks it.

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// MailStop is what a part with the switch on no longer gets.
type MailStop struct {
	// Lost: the mail names its last deploy filled that this one does not.
	Lost []string
	// Blockers: the variables of its own that stop the fill.
	Blockers []string
	// Shared: some blocker is shared by the environment, which Use does
	// not remove.
	Shared bool
}

// What says it, for the deploy log: label is the part as people know it.
func (m MailStop) What(label string) string {
	return label + " gets none of the workspace's mail from this deploy on: it sets " + Words(m.Blockers) + " itself, so " +
		Words(m.Lost) + ", filled at its last deploy, are not filled"
}

// Todo says what to do.
func (m MailStop) Todo() string {
	if m.Shared {
		return "If " + Words(m.Blockers) + " is not its own mail server, remove it from the environment's shared variables; the workspace's mail is filled at its next deploy"
	}
	return "If " + Words(m.Blockers) + " is not its own mail server, press Use on the app's Stackstead way page, which removes it; the workspace's mail is filled at its next deploy"
}

// Words lists names as people do: "A", "A and B", "A, B and C".
func Words(names []string) string {
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	}
	return strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1]
}

// FilledMail are the mail names a deploy fills with the workspace's values,
// as Resolve gives them (not the app's own), sorted.
func FilledMail(res variables.Resolved) []string {
	var out []string
	for _, n := range FilledMailNames() {
		if res.Sources[n] == variables.FromAutomatic {
			out = append(out, n)
		}
	}
	slices.Sort(out)
	return out
}

// MailWarning is what a deploy about to run with res stops filling, against
// the part's last succeeded deploy; nil when it stops nothing.
func MailWarning(ctx context.Context, q db.Querier, s services.Service, res variables.Resolved) (*MailStop, error) {
	last, err := lastFilled(ctx, q, s.WorkspaceID, s.ID, 1)
	if err != nil || len(last) == 0 {
		return nil, err
	}
	return mailStop(ctx, q, s, FilledMail(res), last[0])
}

// MailState is where a part with an open Mail stopped alert stands after a
// deploy.
type MailState int

const (
	// MailFilled means it gets the workspace's mail; the alert clears ("Mail
	// filled again").
	MailFilled MailState = iota
	// MailBlocked means still none of it, because of a variable of its own; an
	// open alert stays open.
	MailBlocked
	// MailOff means the switch is off, or the workspace has no key for apps; the
	// alert closes quietly, since nothing was filled again.
	MailOff
)

// KindMailStopped is the alert's kind (alerts.KindMailStopped).
const KindMailStopped = "mail-stopped"

// MailStopped is what the part's last succeeded deploy stopped filling,
// against the one before it (nil when it stopped nothing), and where the
// part stands now. What blocks is what runs now (#1292 review).
func MailStopped(ctx context.Context, q db.Querier, ws, svc uuid.UUID) (*MailStop, MailState, error) {
	ctx = variables.ForDeploy(ctx, variables.Live)
	s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, svc)
	if err != nil {
		return nil, MailFilled, err
	}
	on, err := mailSwitch(ctx, q, ws, svc)
	if err != nil {
		return nil, MailFilled, err
	}
	st, err := GetAppsState(ctx, q, ws)
	if err != nil {
		return nil, MailFilled, err
	}
	if !on || !st.Configured {
		return nil, MailOff, nil
	}
	last, err := lastFilled(ctx, q, ws, svc, 2)
	if err != nil || len(last) == 0 || !last[0].known {
		return nil, MailFilled, err
	}
	if len(last) > 1 {
		stop, err := mailStop(ctx, q, s, last[0].names, last[1])
		if err != nil || stop != nil {
			return stop, MailBlocked, err
		}
	}
	if len(last[0].names) > 0 {
		return nil, MailFilled, nil
	}
	own, err := blockers(ctx, q, s)
	if err != nil || len(own) == 0 {
		return nil, MailFilled, err
	}
	return nil, MailBlocked, nil
}

// CloseMailStopped closes the part's open Mail stopped alert without saying
// its mail is back, which it is not: the switch was turned off, or its own
// mail server kept (#1292 review). why goes to Activity.
func CloseMailStopped(ctx context.Context, q db.Querier, ws, svc uuid.UUID, why string) error {
	rows, err := q.Query(ctx, `update alerts set state = 'resolved', resolved_at = now()
		where workspace_id = $1 and kind = $2 and subject_id = $3 and state = 'open' returning id`, ws, KindMailStopped, svc)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	// No alert names Mail stopped as its cause today; were one to, it is
	// not held by a closed one.
	if len(ids) > 0 {
		if _, err := q.Exec(ctx, `update alerts set caused_by = null where caused_by = any($1) and state = 'open'`, ids); err != nil {
			return err
		}
	}
	for _, id := range ids {
		if err := activity.Insert(ctx, q, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Alerts", Action: "alert.resolved",
			TargetKind: "service", TargetID: svc.String(), Summary: why, Detail: map[string]any{"alert": id, "kind": KindMailStopped}}); err != nil {
			return err
		}
	}
	return nil
}

// blockers are the part's own mail variables when its switch is on and the
// workspace has a key for apps; nil otherwise.
func blockers(ctx context.Context, q db.Querier, s services.Service) ([]string, error) {
	on, err := mailSwitch(ctx, q, s.WorkspaceID, s.ID)
	if err != nil || !on {
		return nil, err
	}
	if st, err := GetAppsState(ctx, q, s.WorkspaceID); err != nil || !st.Configured {
		return nil, err
	}
	return OwnMailVariables(ctx, q, s.WorkspaceID, s.ID)
}

// filled is what one succeeded deploy filled. known is false for a deploy
// from before Stackstead recorded it (1.6.0 and before).
type filled struct {
	at    time.Time
	names []string
	known bool
}

// lastFilled are the part's last n succeeded deploys, newest first.
func lastFilled(ctx context.Context, q db.Querier, ws, svc uuid.UUID, n int) ([]filled, error) {
	rows, err := q.Query(ctx, `select coalesce(finished_at, created_at), snapshot -> $3::text -> 'automatic' from deployments
		where workspace_id = $1 and (service_id = $2 or $2 = any(service_ids)) and status = 'succeeded'
		order by coalesce(finished_at, created_at) desc limit $4`, ws, svc, svc.String(), n)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (filled, error) {
		var f filled
		var raw []byte
		if err := r.Scan(&f.at, &raw); err != nil {
			return f, err
		}
		var names []string
		if raw != nil && json.Unmarshal(raw, &names) == nil && names != nil {
			f.known = true
			for _, x := range names {
				if slices.Contains(FilledMailNames(), x) {
					f.names = append(f.names, x)
				}
			}
		}
		return f, nil
	})
}

// filledIn160 are the names 1.6.0 filled for a framework, and blocked on.
func filledIn160(framework string) []string {
	return slices.DeleteFunc(MailNames(framework), func(n string) bool { return n == "SMTP_PASSWORD" })
}

func mailStop(ctx context.Context, q db.Querier, s services.Service, cur []string, prev filled) (*MailStop, error) {
	own, err := blockers(ctx, q, s)
	if err != nil || len(own) == 0 {
		return nil, err
	}
	// Only the names its framework reads: one left empty because an
	// example copied it is not mail it got.
	framework := FrameworkOf(s)
	reads := append(MailNames(framework), SenderNames(framework)...)
	before := slices.DeleteFunc(slices.Clone(prev.names), func(n string) bool { return !slices.Contains(reads, n) })
	if !prev.known {
		// A deploy from before the record: it filled the framework's names
		// if the switch was on then and nothing 1.6.0 blocked on is set now.
		var since *time.Time
		if err := q.QueryRow(ctx, `select workspace_mail_at from services where workspace_id = $1 and id = $2`, s.WorkspaceID, s.ID).Scan(&since); err != nil {
			return nil, err
		}
		old := filledIn160(framework)
		// 1.6.0 blocked on any value, a copied example's too.
		set, err := setVariables(ctx, q, s.WorkspaceID, s.ID, AllMailNames())
		if err != nil {
			return nil, err
		}
		example := set.example
		blocked160 := func(n string) bool { return slices.Contains(old, n) }
		if since == nil || since.After(prev.at) || slices.ContainsFunc(own, blocked160) || slices.ContainsFunc(example, blocked160) {
			return nil, nil
		}
		before = old
	}
	var lost []string
	for _, n := range before {
		if !slices.Contains(cur, n) && !slices.Contains(lost, n) {
			lost = append(lost, n)
		}
	}
	if len(lost) == 0 {
		return nil, nil
	}
	slices.Sort(lost)
	set, err := MailVariablesSet(ctx, q, s.WorkspaceID, s.ID)
	if err != nil {
		return nil, err
	}
	return &MailStop{Lost: lost, Blockers: own, Shared: slices.ContainsFunc(own, func(n string) bool { return slices.Contains(set.Shared, n) })}, nil
}
