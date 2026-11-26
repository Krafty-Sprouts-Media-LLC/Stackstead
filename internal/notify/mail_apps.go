package notify

// The mail service's second login, for apps (Phase 10, mail, design section
// 5): a separate key of the same provider, entered once in Settings, Mail.
// Apps get this login, with the mail service's host, port and encryption,
// and never Stackstead's own password: an app's settings can never send
// Stackstead's own mail. Its password is sealed under its own label and
// never returned.
//
// Also the port test: the provider's SMTP is usually on 587 (STARTTLS) or
// 465 (TLS), and some hosts block one or both (Hetzner Cloud blocks 465 by
// default, DigitalOcean 587 and 465 on new accounts).

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// AppsLogin is what an app is given to send mail: the mail service's
// server, with the apps' own login. Password is the apps' password, never
// the mail service's.
type AppsLogin struct {
	Host     string
	Port     int
	TLS      string
	Username string
	Password string
	From     string
}

// appsAAD binds the apps' sealed password to its mail service, under a label
// of its own: one can never be opened as the other.
func appsAAD(mailID uuid.UUID) string { return "notification-mail-apps:" + mailID.String() }

// AppsState is the apps' login as the dashboard sees it: never the password.
type AppsState struct {
	Configured bool   `json:"configured"`
	Username   string `json:"username"`
	From       string `json:"from"`
}

// GetAppsState is whether the workspace's mail service has a login for apps.
func GetAppsState(ctx context.Context, q db.Querier, ws uuid.UUID) (AppsState, error) {
	var s AppsState
	err := q.QueryRow(ctx, `select apps_secret_sealed is not null, apps_username, apps_from from notification_mail where workspace_id = $1`, ws).
		Scan(&s.Configured, &s.Username, &s.From)
	if errors.Is(err, pgx.ErrNoRows) {
		return AppsState{}, nil
	}
	return s, err
}

// GetAppsLogin is the workspace's login for apps. false: the workspace has no
// mail service, or no login for apps.
func GetAppsLogin(ctx context.Context, q db.Querier, box *secrets.Box, ws uuid.UUID) (AppsLogin, bool, error) {
	var (
		id     uuid.UUID
		l      AppsLogin
		sealed []byte
	)
	err := q.QueryRow(ctx, `select id, host, port, tls, apps_username, apps_secret_sealed, apps_from
		from notification_mail where workspace_id = $1`, ws).
		Scan(&id, &l.Host, &l.Port, &l.TLS, &l.Username, &sealed, &l.From)
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && len(sealed) == 0) {
		return AppsLogin{}, false, nil
	}
	if err != nil {
		return AppsLogin{}, false, err
	}
	b, err := box.Open(sealed, appsAAD(id))
	if err != nil {
		return AppsLogin{}, false, fmt.Errorf("the apps' mail password could not be opened: %w", err)
	}
	l.Password = string(b)
	return l, true, nil
}

// appsInput is the apps' login as the Mail section sends it. Remove takes it
// away.
type appsInput struct {
	Username string `json:"username"`
	Secret   string `json:"secret"`
	From     string `json:"from"`
	Remove   bool   `json:"remove"`
}

// setAppsLogin saves (or removes) the workspace's login for apps.
func (d *Deps) setAppsLogin(ctx context.Context, tx pgx.Tx, ws uuid.UUID, in appsInput) (activity.Entry, error) {
	m, err := GetMail(ctx, tx, &ws)
	if err != nil {
		return activity.Entry{}, err
	}
	if m == nil {
		return activity.Entry{}, actions.Invalid("Set up the mail service first.")
	}
	if in.Remove {
		if _, err := tx.Exec(ctx, `update notification_mail set apps_username = '', apps_secret_sealed = null, apps_from = '', apps_changed_at = now() where id = $1`, m.ID); err != nil {
			return activity.Entry{}, err
		}
		return activity.Entry{Summary: "Removed the mail key for apps. Apps that send through the workspace's mail stop at their next deploy.",
			TargetKind: "notification-mail", TargetID: m.ID.String()}, nil
	}
	in.Username, in.From = strings.TrimSpace(in.Username), strings.TrimSpace(in.From)
	if in.Username == "" {
		return activity.Entry{}, actions.Invalid("Enter the login of the provider's key for apps.")
	}
	var (
		had     bool
		oldFrom string
	)
	if err := tx.QueryRow(ctx, `select apps_secret_sealed is not null, apps_from from notification_mail where id = $1`, m.ID).Scan(&had, &oldFrom); err != nil {
		return activity.Entry{}, err
	}
	if in.From == "" {
		// Left empty: the address it had, else the mail service's own.
		in.From = oldFrom
		if in.From == "" {
			in.From = m.From
		}
	}
	if _, err := mail.ParseAddress(in.From); err != nil {
		return activity.Entry{}, actions.Invalid("Enter the address apps send from, for example noreply@example.com.")
	}
	if in.Secret == "" && !had {
		return activity.Entry{}, actions.Invalid("Enter the password of the provider's key for apps.")
	}
	if in.Secret != "" {
		sealed, err := d.Box.Seal([]byte(in.Secret), appsAAD(m.ID))
		if err != nil {
			return activity.Entry{}, err
		}
		if _, err := tx.Exec(ctx, `update notification_mail set apps_secret_sealed = $2 where id = $1`, m.ID, sealed); err != nil {
			return activity.Entry{}, err
		}
	}
	if _, err := tx.Exec(ctx, `update notification_mail set apps_username = $2, apps_from = $3, apps_changed_at = now() where id = $1`, m.ID, in.Username, in.From); err != nil {
		return activity.Entry{}, err
	}
	return activity.Entry{Summary: "Saved the mail key for apps (from " + in.From + "). Apps use it from their next deploy.",
		TargetKind: "notification-mail", TargetID: m.ID.String()}, nil
}

// registerAppsLogin adds notify.mail.apps_key.set: owners and admins of a
// workspace. The installation has no apps, so no login for them.
func registerAppsLogin(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "notify.mail.apps_key.set", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in appsInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			a, err := d.setAppsLogin(ctx, tx, c.WorkspaceID, in)
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{Output: map[string]any{"ok": true}, Activity: a}, nil
		},
	})
}

// Dialer opens a connection; the port test takes one so a test can fake the
// network.
type Dialer func(ctx context.Context, network, addr string) (net.Conn, error)

// probeTimeout is how long the port test waits for each port.
const probeTimeout = 8 * time.Second

// ErrPortsBlocked is the port test's answer when neither 587 nor 465 answers.
var ErrPortsBlocked error = portsBlocked{}

// portsBlocked is said to a person as it is, so it is a sentence.
type portsBlocked struct{}

func (portsBlocked) Error() string {
	return "The server's provider may block outgoing mail on ports 587 and 465. Ask them to open it."
}

// ProbePorts tries the mail server on 587 (STARTTLS), then 465 (TLS), from
// the control server, and says which answered.
func ProbePorts(ctx context.Context, host string) (port int, tls string, err error) {
	var d net.Dialer
	return ProbePortsWith(ctx, d.DialContext, host)
}

// ProbePortsWith is ProbePorts through dial.
func ProbePortsWith(ctx context.Context, dial Dialer, host string) (port int, tls string, err error) {
	for _, p := range []struct {
		port int
		tls  string
	}{{587, "starttls"}, {465, "tls"}} {
		c, cancel := context.WithTimeout(ctx, probeTimeout)
		conn, err := dial(c, "tcp", net.JoinHostPort(host, strconv.Itoa(p.port)))
		cancel()
		if err == nil {
			_ = conn.Close()
			return p.port, p.tls, nil
		}
	}
	return 0, "", ErrPortsBlocked
}

// probeMail runs the port test against the mail service's server, first in
// a mail test, and says what it found ("" without a port test or a mail
// service).
func (d *Deps) probeMail(ctx context.Context, q db.Querier, ws *uuid.UUID) string {
	if d.Probe == nil {
		return ""
	}
	m, err := GetMail(ctx, q, ws)
	if err != nil || m == nil {
		return ""
	}
	port, tls, err := d.Probe(ctx, m.Host)
	return portWords(m.Port, port, tls, err)
}

// portWords says what the port test found, beside a mail test.
func portWords(configured, port int, tls string, err error) string {
	switch {
	case err != nil:
		return err.Error()
	case port == configured:
		return fmt.Sprintf("Port %d (%s) answers.", port, tlsWords(tls))
	default:
		return fmt.Sprintf("Port %d (%s) answers; the mail service is set to %d.", port, tlsWords(tls), configured)
	}
}

func tlsWords(tls string) string {
	if tls == "starttls" {
		return "STARTTLS"
	}
	return "TLS"
}
