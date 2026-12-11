package notify

// Send email through the workspace's mail, per app (Phase 10, mail, design
// section 5). A switch on an app's part fills the mail variables at deploy,
// as DATABASE_URL is filled, under the names its framework reads, with the
// apps' key: never Stackstead's own. If the app or its environment sets any
// of those names itself, none is filled, so the apps' password is never
// paired with the app's own host. A change of provider reaches each app at
// its next deploy; nothing redeploys by itself.

import (
	"context"
	"errors"
	"net/mail"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// Frameworks, as far as mail is concerned.
const (
	FrameworkLaravel   = "laravel"
	FrameworkNode      = "node"
	FrameworkWordPress = "wordpress"
	FrameworkUnknown   = ""
)

var (
	laravelNames = []string{"MAIL_MAILER", "MAIL_HOST", "MAIL_PORT", "MAIL_USERNAME", "MAIL_PASSWORD", "MAIL_ENCRYPTION",
		"MAIL_SCHEME", "MAIL_FROM_ADDRESS", "MAIL_FROM_NAME"}
	// SMTP_PASSWORD is the name many Node apps read for the password (#716).
	nodeNames = []string{"SMTP_HOST", "SMTP_PORT", "SMTP_USER", "SMTP_PASS", "SMTP_PASSWORD", "SMTP_FROM"}
	// senderNames are other names apps read for the sender, filled with
	// SMTP_FROM's value (#716). Only a sender, not a login: an app that sets
	// one itself keeps its own, and the rest is still filled.
	senderNames = []string{"EMAIL_FROM", "MAIL_FROM"}
)

// SenderNames are the sender names filled beside a framework's own, when it
// is not Laravel's (which reads MAIL_FROM_ADDRESS).
func SenderNames(framework string) []string {
	if framework == FrameworkLaravel {
		return nil
	}
	return slices.Clone(senderNames)
}

// MailNames are the variables filled for a framework: Laravel's, Node's, or
// both when it is not known (WordPress reads neither without a plugin).
func MailNames(framework string) []string {
	switch framework {
	case FrameworkLaravel:
		return slices.Clone(laravelNames)
	case FrameworkNode:
		return slices.Clone(nodeNames)
	}
	return append(slices.Clone(laravelNames), nodeNames...)
}

// serverNames are names apps commonly read for a mail server or login of
// their own that Stackstead never fills: an app that sets one has its own
// mail, so the apps' password is never filled beside it (#716).
var serverNames = []string{"SMTP_SERVER", "SMTP_HOSTNAME", "SMTP_USERNAME", "SMTP_LOGIN", "SMTP_URL",
	"EMAIL_HOST", "EMAIL_HOST_USER", "EMAIL_HOST_PASSWORD", "EMAIL_SERVER", "EMAIL_SERVER_HOST", "EMAIL_SERVER_USER", "EMAIL_SERVER_PASSWORD",
	"MAIL_SERVER", "MAIL_USER", "MAIL_PASS", "MAILER_DSN", "MAIL_URL"}

// FilledMailNames are every name Stackstead may fill, for any framework.
func FilledMailNames() []string { return append(MailNames(FrameworkUnknown), senderNames...) }

// AllMailNames are every name Stackstead may fill, and the other names of a
// mail server or login: an app that sets any of them itself gets none.
func AllMailNames() []string { return append(MailNames(FrameworkUnknown), serverNames...) }

// FrameworkOf is a part's framework as far as its image says; unknown when
// it does not, and then both sets are filled.
func FrameworkOf(s services.Service) string {
	img := strings.ToLower(s.Image)
	switch {
	case strings.Contains(img, "wordpress"):
		return FrameworkWordPress
	case strings.Contains(img, "laravel") || strings.Contains(img, "php"):
		return FrameworkLaravel
	case strings.Contains(img, "node") || strings.Contains(img, "next") || strings.Contains(img, "bun"):
		return FrameworkNode
	}
	return FrameworkUnknown
}

// OwnMailVariables are the mail names the part or its environment sets
// itself (now, or staged for the next deploy; at a deploy, in the set it
// reads), sorted.
func OwnMailVariables(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) ([]string, error) {
	return ownVariables(ctx, q, wsID, serviceID, AllMailNames())
}

// OwnSenderVariables are the sender names (EMAIL_FROM, MAIL_FROM) the part
// or its environment sets itself: its own sender, which it keeps (#716).
func OwnSenderVariables(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) ([]string, error) {
	return ownVariables(ctx, q, wsID, serviceID, senderNames)
}

func ownVariables(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID, names []string) ([]string, error) {
	set, err := setVariables(ctx, q, wsID, serviceID, names)
	return set.own, err
}

// MailSet is where a part's own mail names (and senders) are set.
type MailSet struct {
	// Part: set on the part itself; Use removes these.
	Part []string
	// Shared: set by its environment for it; Use does not remove these. A
	// name can be in both.
	Shared []string
}

// MailVariablesSet says where the part's own mail names and senders are set.
func MailVariablesSet(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) (MailSet, error) {
	set, err := setVariables(ctx, q, wsID, serviceID, append(AllMailNames(), senderNames...))
	return MailSet{Part: set.part, Shared: set.shared}, err
}

// varSet are the names the part or its environment sets itself (own), the
// others it has only as values copied from .env.example, and of the first,
// those set on the part and those its environment shares, each sorted.
type varSet struct {
	own, example, part, shared []string
}

func setVariables(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID, names []string) (varSet, error) {
	rows, err := q.Query(ctx, `select v.name, v.service_id, v.next, v.live from variables v join services s on s.environment_id = v.environment_id
		where v.workspace_id = $1 and s.id = $2 and s.workspace_id = $1 and (v.service_id is null or v.service_id = $2) and v.name = any($3)`,
		wsID, serviceID, names)
	if err != nil {
		return varSet{}, err
	}
	type r struct {
		name       string
		service    *uuid.UUID
		next, live *variables.Meta
	}
	list, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (r, error) {
		var x r
		return x, row.Scan(&x.name, &x.service, &x.next, &x.live)
	})
	if err != nil {
		return varSet{}, err
	}
	// A value counts when a person set it: not one Add an app copied from
	// the repository's .env.example (#1286 review), which what Stackstead
	// fills replaces anyway, and, when shared by the environment, not one
	// limited to other parts.
	reaches := func(m *variables.Meta, shared bool) bool {
		return m != nil && (!shared || len(m.LimitedTo) == 0 || slices.Contains(m.LimitedTo, serviceID))
	}
	// A deploy looks at the set it reads: a dashboard deploy at what is
	// staged (a variable Use removed is gone), any other at what runs now.
	// Anything else looks at both.
	which, deploy := variables.DeployReads(ctx)
	var out varSet
	add := func(l *[]string, n string) {
		if !slices.Contains(*l, n) {
			*l = append(*l, n)
		}
	}
	for _, x := range list {
		switch {
		case !deploy:
		case which == variables.Live, which == variables.FirstDeploy && x.service == nil && x.live != nil:
			// What runs now; a first deploy reads shared values so (#1653).
			x.next = x.live
		default:
			x.live = x.next
		}
		shared := x.service == nil
		switch {
		case reaches(x.next, shared) && !x.next.FromExample, reaches(x.live, shared) && !x.live.FromExample:
			add(&out.own, x.name)
			if shared {
				add(&out.shared, x.name)
			} else {
				add(&out.part, x.name)
			}
		case reaches(x.next, shared), reaches(x.live, shared):
			add(&out.example, x.name)
		}
	}
	out.example = slices.DeleteFunc(out.example, func(n string) bool { return slices.Contains(out.own, n) })
	for _, l := range []*[]string{&out.own, &out.example, &out.part, &out.shared} {
		slices.Sort(*l)
	}
	return out, nil
}

// AppMailAutomatic fills the mail variables of a part with the switch on,
// from the workspace's key for apps; nothing when the switch is off, there
// is no key, or the app sets any mail variable itself.
func AppMailAutomatic(box *secrets.Box) func(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
	return func(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
		on, err := mailSwitch(ctx, q, s.WorkspaceID, s.ID)
		if err != nil || !on {
			return nil, err
		}
		set, err := setVariables(ctx, q, s.WorkspaceID, s.ID, AllMailNames())
		if err != nil || len(set.own) > 0 {
			return nil, err
		}
		l, ok, err := GetAppsLogin(ctx, q, box, s.WorkspaceID)
		if err != nil || !ok {
			return nil, err
		}
		var appName string
		_ = q.QueryRow(ctx, `select p.name from projects p join environments e on e.project_id = p.id where e.id = $1`, s.EnvironmentID).Scan(&appName)
		out := mailVariables(l, FrameworkOf(s), appName)
		// A mail server or login copied from .env.example (MAIL_SERVER,
		// EMAIL_HOST_USER) is left empty, so the apps' password never goes
		// to the example's server (#1286 review).
		for _, n := range set.example {
			if _, ok := out[n]; !ok {
				out[n] = variables.Automatic{}
			}
		}
		return out, nil
	}
}

// mailVariables are the values for a framework's names.
func mailVariables(l AppsLogin, framework, appName string) map[string]variables.Automatic {
	addr, name := l.From, appName
	if a, err := mail.ParseAddress(l.From); err == nil {
		addr = a.Address
		if a.Name != "" {
			name = a.Name
		}
	}
	port := strconv.Itoa(l.Port)
	// Laravel: MAIL_ENCRYPTION (10 and before) says tls for STARTTLS and ssl
	// for TLS; MAIL_SCHEME (11 on) says smtp or smtps.
	enc, scheme := "tls", "smtp"
	switch l.TLS {
	case "tls":
		enc, scheme = "ssl", "smtps"
	case "none":
		enc = "null"
	}
	all := map[string]variables.Automatic{
		"MAIL_MAILER":       {Value: "smtp"},
		"MAIL_HOST":         {Value: l.Host},
		"MAIL_PORT":         {Value: port},
		"MAIL_USERNAME":     {Value: l.Username},
		"MAIL_PASSWORD":     {Value: l.Password, Secret: true},
		"MAIL_ENCRYPTION":   {Value: enc},
		"MAIL_SCHEME":       {Value: scheme},
		"MAIL_FROM_ADDRESS": {Value: addr},
		"MAIL_FROM_NAME":    {Value: name},
		"SMTP_HOST":         {Value: l.Host},
		"SMTP_PORT":         {Value: port},
		"SMTP_USER":         {Value: l.Username},
		"SMTP_PASS":         {Value: l.Password, Secret: true},
		"SMTP_PASSWORD":     {Value: l.Password, Secret: true},
		"SMTP_FROM":         {Value: l.From},
		"EMAIL_FROM":        {Value: l.From},
		"MAIL_FROM":         {Value: l.From},
	}
	out := map[string]variables.Automatic{}
	for _, n := range append(MailNames(framework), SenderNames(framework)...) {
		out[n] = all[n]
	}
	return out
}

func mailSwitch(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) (bool, error) {
	var on bool
	err := q.QueryRow(ctx, `select use_workspace_mail from services where workspace_id = $1 and id = $2`, wsID, serviceID).Scan(&on)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	return on, err
}

// AppMail is a part's mail switch as its Variables show it.
type AppMail struct {
	On bool `json:"on"`
	// Ready: the workspace has a key for apps.
	Ready     bool   `json:"ready"`
	Provider  string `json:"provider"`
	From      string `json:"from"`
	Framework string `json:"framework"`
	// Own: the mail names the app sets itself; then none is filled.
	Own []string `json:"own"`
	// Line is what the switch says under it.
	Line string `json:"line"`
}

// GetAppMail is a part's switch and what it would fill.
func GetAppMail(ctx context.Context, q db.Querier, a actions.Actor, wsID, serviceID uuid.UUID) (AppMail, error) {
	s, err := services.Get(ctx, q, a, wsID, serviceID)
	if err != nil {
		return AppMail{}, err
	}
	out := AppMail{Framework: FrameworkOf(s), Own: []string{}}
	if out.On, err = mailSwitch(ctx, q, wsID, serviceID); err != nil {
		return out, err
	}
	m, err := GetMail(ctx, q, &wsID)
	if err != nil {
		return out, err
	}
	st, err := GetAppsState(ctx, q, wsID)
	if err != nil {
		return out, err
	}
	out.Ready = m != nil && st.Configured
	if m != nil {
		out.Provider, out.From = ProviderName(m.Host), st.From
	}
	own, err := OwnMailVariables(ctx, q, wsID, serviceID)
	if err != nil {
		return out, err
	}
	if own != nil {
		out.Own = own
	}
	var appName string
	_ = q.QueryRow(ctx, `select p.name from projects p where p.id = $1`, s.ProjectID).Scan(&appName)
	// Laravel sends from MAIL_FROM_ADDRESS, which is filled: an EMAIL_FROM
	// or MAIL_FROM of its own is not what it sends from (#1286 review).
	var senders []string
	if names := SenderNames(out.Framework); len(names) > 0 {
		if senders, err = ownVariables(ctx, q, wsID, serviceID, names); err != nil {
			return out, err
		}
	}
	switch {
	case !out.Ready:
		out.Line = "Add a key for apps in Settings, Mail"
	case len(own) > 0:
		out.Line = appName + " sets its own mail settings; the workspace's are not used."
	case len(senders) > 0:
		// Its own sender wins over the workspace's (#716).
		out.Line = out.Provider + ", from its own " + strings.Join(senders, " and ") + ", which " + out.Provider + " must accept. Takes effect at its next deploy."
	default:
		out.Line = out.Provider + ", from " + out.From + ". Takes effect at its next deploy."
	}
	if out.Framework == FrameworkWordPress {
		out.Line += " WordPress sends through these settings only with an SMTP plugin, such as WP Mail SMTP."
	}
	return out, nil
}

// AppUsingMail is an app part that sends through the workspace's mail.
type AppUsingMail struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	// Redeployed: deployed since the switch was turned on and since the
	// mail service last changed in a way apps see.
	Redeployed bool `json:"redeployed"`
}

// AppsUsingMail are the parts of a workspace with the switch on.
func AppsUsingMail(ctx context.Context, q db.Querier, wsID uuid.UUID) ([]AppUsingMail, error) {
	rows, err := q.Query(ctx, `select s.id,
			case when (select count(*) from services o where o.environment_id = s.environment_id) > 1 and s.name <> p.name
				then p.name || '''s ' || s.name else p.name end,
			coalesce((select max(d.finished_at) from deployments d where (d.service_id = s.id or s.id = any(d.service_ids))
				and d.status = 'succeeded') >= greatest(s.workspace_mail_at, (select apps_changed_at from notification_mail where workspace_id = $1)), false)
		from services s join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
		where s.workspace_id = $1 and s.use_workspace_mail order by 2`, wsID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AppUsingMail, error) {
		var a AppUsingMail
		return a, r.Scan(&a.ID, &a.Name, &a.Redeployed)
	})
}

// registerAppMail adds service.mail.set: developers and up.
func registerAppMail(reg *actions.Registry, now func() time.Time) {
	reg.Register(actions.Definition{
		Name: "service.mail.set", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID `json:"serviceId"`
				On        bool      `json:"on"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if in.On {
				if st, err := GetAppsState(ctx, tx, c.WorkspaceID); err != nil {
					return actions.Result{}, err
				} else if !st.Configured {
					return actions.Result{}, actions.Invalid("Add a key for apps in Settings, Mail first.")
				}
			}
			if _, err := tx.Exec(ctx, `update services set use_workspace_mail = $3,
				workspace_mail_at = case when $3 and not use_workspace_mail then $4 else workspace_mail_at end
				where workspace_id = $1 and id = $2`, c.WorkspaceID, s.ID, in.On, now()); err != nil {
				return actions.Result{}, err
			}
			label := s.Name
			_ = tx.QueryRow(ctx, `select case when (select count(*) from services o where o.environment_id = $2) > 1 and $3 <> p.name
				then p.name || '''s ' || $3 else p.name end from projects p where p.id = $1`, s.ProjectID, s.EnvironmentID, s.Name).Scan(&label)
			words := "Turned on the workspace's mail for " + label + ". It takes effect at its next deploy."
			if !in.On {
				words = "Turned off the workspace's mail for " + label + ". Its mail variables go at its next deploy."
				if err := CloseMailStopped(ctx, tx, c.WorkspaceID, s.ID, "Mail stopped closed: the workspace's mail was turned off for "+label+"."); err != nil {
					return actions.Result{}, err
				}
			}
			return actions.Result{Output: map[string]any{"ok": true, "on": in.On},
				Activity: activity.Entry{Summary: words, TargetKind: "service", TargetID: s.ID.String()}}, nil
		},
	})
}
