// The mail service: one per workspace (and one for the installation),
// connected once and used for every email the workspace sends. The email
// channel reaches people by their own choice, and any other addresses,
// through it. Its password is sealed and never returned.
package notify

import (
	"context"
	"errors"
	"net/mail"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Mail is a workspace's mail service. The sealed password never leaves as
// JSON.
type Mail struct {
	ID          uuid.UUID  `json:"id"`
	WorkspaceID *uuid.UUID `json:"-"`
	Host        string     `json:"host"`
	Port        int        `json:"port"`
	TLS         string     `json:"tls"`
	Username    string     `json:"username"`
	From        string     `json:"from"`
	HasSecret   bool       `json:"hasSecret"`
	sealed      []byte
	legacyAAD   bool
}

// mailAAD binds a mail service's sealed password to it. One moved from an
// email channel (legacy) was sealed under that channel's label, and the
// mail service took the channel's id.
func (m *Mail) aad() string {
	if m.legacyAAD {
		return channelAAD(m.ID)
	}
	return "notification-mail:" + m.ID.String()
}

// GetMail is the workspace's mail service (the installation's when ws is
// nil), or nil when none is set up.
func GetMail(ctx context.Context, q db.Querier, ws *uuid.UUID) (*Mail, error) {
	m := &Mail{}
	err := q.QueryRow(ctx, `select id, workspace_id, host, port, tls, username, from_addr, coalesce(secret_sealed, ''), legacy_aad
		from notification_mail where workspace_id is not distinct from $1`, ws).
		Scan(&m.ID, &m.WorkspaceID, &m.Host, &m.Port, &m.TLS, &m.Username, &m.From, &m.sealed, &m.legacyAAD)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	m.HasSecret = len(m.sealed) > 0
	return m, nil
}

// config is the mail service as an SMTP channel's settings, sending to "to".
func (m *Mail) config(to string) map[string]string {
	return map[string]string{"host": m.Host, "port": strconv.Itoa(m.Port), "tls": m.TLS, "username": m.Username, "from": m.From, "to": to}
}

// mailInput is the mail service as a form sends it.
type mailInput struct {
	Host     string `json:"host"`
	Port     string `json:"port"`
	TLS      string `json:"tls"`
	Username string `json:"username"`
	From     string `json:"from"`
	Secret   string `json:"secret"`
}

// check checks the input; isNew asks for a password when a login is given.
func (in *mailInput) check() (port int, err error) {
	in.Host, in.Username, in.From = strings.TrimSpace(in.Host), strings.TrimSpace(in.Username), strings.TrimSpace(in.From)
	port, perr := strconv.Atoi(strings.TrimSpace(in.Port))
	switch {
	case in.Host == "" || strings.ContainsAny(in.Host, " /:"):
		return 0, actions.Invalid("Enter the mail server's host name, for example smtp.zeptomail.com.")
	case perr != nil || port < 1 || port > 65535:
		return 0, actions.Invalid("Enter the mail server's port, for example 587.")
	case in.TLS != "starttls" && in.TLS != "tls" && in.TLS != "none":
		return 0, actions.Invalid("Choose how the connection is encrypted: STARTTLS, TLS or none.")
	case in.TLS == "none" && in.Username != "":
		return 0, actions.Invalid("A login needs an encrypted connection: choose STARTTLS or TLS.")
	}
	if _, err := mail.ParseAddress(in.From); err != nil {
		return 0, actions.Invalid("Enter the address messages come from, for example alerts@example.com.")
	}
	return port, nil
}

// saveMail saves the workspace's mail service and makes sure it has an
// email channel, which waits for a test before it is used.
func (d *Deps) saveMail(ctx context.Context, tx pgx.Tx, ws *uuid.UUID, in mailInput) (*Mail, error) {
	port, err := in.check()
	if err != nil {
		return nil, err
	}
	m, err := GetMail(ctx, tx, ws)
	if err != nil {
		return nil, err
	}
	if m == nil {
		m = &Mail{ID: uuid.Must(uuid.NewV7()), WorkspaceID: ws}
		if in.Username != "" && in.Secret == "" {
			return nil, actions.Invalid("Enter the mail server's password.")
		}
	} else if in.Secret == "" && len(m.sealed) > 0 && in.Username != "" && !strings.EqualFold(in.Host, m.Host) {
		// The kept password belongs to the server it was entered for.
		return nil, actions.Invalid("Enter the password for " + in.Host + ". The one kept is for " + m.Host + ".")
	}
	m.Host, m.Port, m.TLS, m.Username, m.From = in.Host, port, in.TLS, in.Username, in.From
	if in.Secret != "" {
		m.legacyAAD = false
		if m.sealed, err = d.Box.Seal([]byte(in.Secret), m.aad()); err != nil {
			return nil, err
		}
	}
	var sealed any
	if len(m.sealed) > 0 {
		sealed = m.sealed
	}
	if _, err := tx.Exec(ctx, `insert into notification_mail (id, workspace_id, host, port, tls, username, from_addr, secret_sealed, legacy_aad)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9)
		on conflict (id) do update set host = $3, port = $4, tls = $5, username = $6, from_addr = $7, secret_sealed = $8, legacy_aad = $9,
			apps_changed_at = case when (notification_mail.host, notification_mail.port, notification_mail.tls) is distinct from ($3, $4, $5)
				then now() else notification_mail.apps_changed_at end`,
		m.ID, ws, m.Host, m.Port, m.TLS, m.Username, m.From, sealed, m.legacyAAD); err != nil {
		return nil, err
	}
	// The email channel: one per workspace. A changed mail service must
	// deliver a test again before it is used.
	if _, err := tx.Exec(ctx, `update notification_channels set is_on = false, fails_in_a_row = 0, last_error = '', paused_at = null, setup_fails = 0
		where kind = 'email' and workspace_id is not distinct from $1`, ws); err != nil {
		return nil, err
	}
	if _, err := tx.Exec(ctx, `insert into notification_channels (id, workspace_id, kind, name, config, is_on)
		select $2, $1, 'email', 'Email', '{"others": ""}', false
		where not exists (select 1 from notification_channels where kind = 'email' and workspace_id is not distinct from $1)`,
		ws, uuid.Must(uuid.NewV7())); err != nil {
		return nil, err
	}
	m.HasSecret = len(m.sealed) > 0
	return m, nil
}

// emailChannel is the workspace's email channel.
func emailChannel(ctx context.Context, q db.Querier, ws *uuid.UUID) (Channel, error) {
	c, err := scanChannel(q.QueryRow(ctx, `select `+channelCols+` from notification_channels where kind = 'email' and workspace_id is not distinct from $1`, ws))
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, actions.Invalid("Set up the mail service first.")
	}
	return c, err
}

// sendMail sends m by email to the addresses in to, through the workspace's
// mail service. ch is the email channel (for its workspace, which decides
// whether private addresses are allowed).
func (d *Deps) sendMail(ctx context.Context, q db.Querier, ch Channel, to string, m Message) error {
	s := d.Senders[KindEmail]
	if s == nil {
		return errors.New("this kind of channel can't send yet")
	}
	ms, err := GetMail(ctx, q, ch.WorkspaceID)
	if err != nil {
		return err
	}
	if ms == nil {
		return setupErr("the mail service is not set up: set it up in Settings, Where alerts go", "")
	}
	secret := ""
	if len(ms.sealed) > 0 {
		b, err := d.Box.Open(ms.sealed, ms.aad())
		if err != nil {
			return setupErr("the mail service's password could not be opened: enter it again", "")
		}
		secret = string(b)
	}
	c := ch
	c.Config = ms.config(to)
	return s.Send(ctx, c, secret, m)
}

// mailActivity is the Activity line of a saved mail service.
func mailActivity(m *Mail) activity.Entry {
	return activity.Entry{Summary: "Saved the mail service (" + m.Host + ", from " + m.From + "). Email starts once a test message arrives.",
		TargetKind: "notification-mail", TargetID: m.ID.String()}
}

// providers names the common providers by their SMTP host.
var providers = []struct{ part, name string }{
	{"zeptomail", "ZeptoMail"}, {"resend", "Resend"}, {"postmarkapp", "Postmark"}, {"amazonaws", "Amazon SES"},
	{"mailgun", "Mailgun"}, {"brevo", "Brevo"}, {"sendinblue", "Brevo"}, {"sendgrid", "SendGrid"}, {"sparkpost", "SparkPost"},
	{"mailjet", "Mailjet"}, {"smtp2go", "SMTP2GO"}, {"gmail", "Gmail"}, {"office365", "Microsoft 365"}, {"outlook", "Microsoft 365"},
}

// ProviderName is a mail service's provider as people say it ("ZeptoMail"),
// else its host.
func ProviderName(host string) string {
	h := strings.ToLower(host)
	for _, p := range providers {
		if strings.Contains(h, p.part) {
			return p.name
		}
	}
	return host
}
