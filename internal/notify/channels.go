package notify

// Channels: where messages go. A workspace has its own; the installation has
// its own (WorkspaceID nil) for the platform's backup. A saved channel is off
// until a test message sent from it arrives.

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// Kinds of channel.
const (
	KindEmail    = "email"
	KindTelegram = "telegram"
)

// notDelivering is how many failures in a row mark a channel "not delivering".
const notDelivering = 3

// Channel is one place messages go. The sealed secret never leaves as JSON.
type Channel struct {
	ID           uuid.UUID         `json:"id"`
	WorkspaceID  *uuid.UUID        `json:"-"`
	Kind         string            `json:"kind"`
	Name         string            `json:"name"`
	Config       map[string]string `json:"config"`
	SecretSealed []byte            `json:"-"`
	On           bool              `json:"on"`
	FailsInARow  int               `json:"failsInARow"`
	LastError    string            `json:"lastError"`
}

// Status is on, off (until a test arrives) or not-delivering.
func (c Channel) Status() string {
	switch {
	case !c.On:
		return "off"
	case c.FailsInARow >= notDelivering:
		return "not-delivering"
	}
	return "on"
}

// MarshalJSON adds the status.
func (c Channel) MarshalJSON() ([]byte, error) {
	type plain Channel
	return json.Marshal(struct {
		plain
		Status    string `json:"status"`
		HasSecret bool   `json:"hasSecret"`
	}{plain(c), c.Status(), len(c.SecretSealed) > 0})
}

// Deps is what notifications need.
type Deps struct {
	Pool      *pgxpool.Pool
	Box       *secrets.Box
	Senders   map[string]Sender
	Now       func() time.Time
	Logf      func(string, ...any)
	PublicURL string
	// URL, when set, gives the live dashboard address and wins over PublicURL.
	URL func() string
}

// public is the dashboard address messages link to.
// Public is the dashboard's address, without a trailing slash.
func (d *Deps) Public() string { return d.public() }

func (d *Deps) public() string {
	if d.URL != nil {
		return strings.TrimRight(d.URL(), "/")
	}
	return strings.TrimRight(d.PublicURL, "/")
}

func (d *Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (d *Deps) logf(format string, args ...any) {
	if d.Logf != nil {
		d.Logf(format, args...)
	}
}

func channelAAD(id uuid.UUID) string { return "notification-channel:" + id.String() }

const channelCols = `id, workspace_id, kind, name, config, coalesce(secret_sealed, ''), is_on, fails_in_a_row, last_error`

func scanChannel(r pgx.Row) (Channel, error) {
	var c Channel
	err := r.Scan(&c.ID, &c.WorkspaceID, &c.Kind, &c.Name, &c.Config, &c.SecretSealed, &c.On, &c.FailsInARow, &c.LastError)
	return c, err
}

// Channels lists a workspace's channels, or the installation's when ws is nil.
func Channels(ctx context.Context, q db.Querier, ws *uuid.UUID) ([]Channel, error) {
	rows, err := q.Query(ctx, `select `+channelCols+` from notification_channels where workspace_id is not distinct from $1
		order by created_at, id`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Channel, error) { return scanChannel(r) })
}

func getChannel(ctx context.Context, q db.Querier, ws *uuid.UUID, id uuid.UUID) (Channel, error) {
	c, err := scanChannel(q.QueryRow(ctx, `select `+channelCols+` from notification_channels
		where id = $2 and workspace_id is not distinct from $1`, ws, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Channel{}, projects.ErrNotFound
	}
	return c, err
}

type channelInput struct {
	ID       *uuid.UUID `json:"id"`
	Kind     string     `json:"kind"`
	Name     string     `json:"name"`
	ChatID   string     `json:"chatId"`
	Host     string     `json:"host"`
	Port     string     `json:"port"`
	TLS      string     `json:"tls"`
	Username string     `json:"username"`
	From     string     `json:"from"`
	To       string     `json:"to"`
	Secret   string     `json:"secret"`
}

// config checks the input and gives the channel's settings.
func (in *channelInput) config(isNew bool) (map[string]string, error) {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 60 {
		return nil, actions.Invalid("Give the channel a name of up to 60 characters.")
	}
	switch in.Kind {
	case KindTelegram:
		if strings.TrimSpace(in.ChatID) == "" {
			return nil, actions.Invalid("Enter the chat ID the bot sends to (for a group, it starts with -100).")
		}
		if isNew && in.Secret == "" {
			return nil, actions.Invalid("Paste the bot token BotFather gave you.")
		}
		return map[string]string{"chatId": strings.TrimSpace(in.ChatID)}, nil
	case KindEmail:
		host := strings.TrimSpace(in.Host)
		port, err := strconv.Atoi(strings.TrimSpace(in.Port))
		switch {
		case host == "" || strings.ContainsAny(host, " /:"):
			return nil, actions.Invalid("Enter the mail server's host name, for example smtp.zeptomail.com.")
		case err != nil || port < 1 || port > 65535:
			return nil, actions.Invalid("Enter the mail server's port, for example 587.")
		case in.TLS != "starttls" && in.TLS != "tls" && in.TLS != "none":
			return nil, actions.Invalid("Choose how the connection is encrypted: STARTTLS, TLS or none.")
		case in.TLS == "none" && in.Username != "":
			return nil, actions.Invalid("A login needs an encrypted connection: choose STARTTLS or TLS.")
		}
		if _, err := mail.ParseAddress(in.From); err != nil {
			return nil, actions.Invalid("Enter the address messages come from, for example alerts@example.com.")
		}
		if to, err := mail.ParseAddressList(in.To); err != nil || len(to) == 0 {
			return nil, actions.Invalid("Enter who gets the messages: one or more email addresses, separated by commas.")
		}
		return map[string]string{"host": host, "port": strconv.Itoa(port), "tls": in.TLS, "username": strings.TrimSpace(in.Username),
			"from": strings.TrimSpace(in.From), "to": strings.TrimSpace(in.To)}, nil
	}
	return nil, actions.Invalid("A channel is email or Telegram.")
}

// RegisterActions adds the channel actions, for workspaces and for the
// installation.
func RegisterActions(reg *actions.Registry, d *Deps) {
	for _, scope := range []struct {
		prefix   string
		instance bool
	}{{"notify.channel.", false}, {"notify.instance.channel.", true}} {
		wsOf := func(c actions.Call) *uuid.UUID {
			if scope.instance {
				return nil
			}
			ws := c.WorkspaceID
			return &ws
		}
		reg.Register(actions.Definition{
			Name: scope.prefix + "save", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin, InstanceLevel: scope.instance,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var in channelInput
				if err := c.Decode(&in); err != nil {
					return actions.Result{}, err
				}
				ch := Channel{WorkspaceID: wsOf(c), Kind: in.Kind}
				if in.ID != nil {
					old, err := getChannel(ctx, tx, wsOf(c), *in.ID)
					if err != nil {
						return actions.Result{}, err
					}
					if old.Kind != in.Kind {
						return actions.Result{}, actions.Invalid("A channel keeps its kind. Add a new one instead.")
					}
					ch = old
				} else {
					ch.ID = uuid.Must(uuid.NewV7())
				}
				cfg, err := in.config(in.ID == nil)
				if err != nil {
					return actions.Result{}, err
				}
				ch.Name, ch.Config = in.Name, cfg
				if in.Secret != "" {
					if ch.SecretSealed, err = d.Box.Seal([]byte(in.Secret), channelAAD(ch.ID)); err != nil {
						return actions.Result{}, err
					}
				}
				// A changed channel must deliver a test again before it is used.
				ch.On, ch.FailsInARow, ch.LastError = false, 0, ""
				var sealed any
				if len(ch.SecretSealed) > 0 {
					sealed = ch.SecretSealed
				}
				if _, err := tx.Exec(ctx, `insert into notification_channels (id, workspace_id, kind, name, config, secret_sealed, is_on, fails_in_a_row, last_error)
					values ($1, $2, $3, $4, $5, $6, false, 0, '')
					on conflict (id) do update set name = $4, config = $5, secret_sealed = $6, is_on = false, fails_in_a_row = 0, last_error = ''`,
					ch.ID, ch.WorkspaceID, ch.Kind, ch.Name, ch.Config, sealed); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"id": ch.ID},
					Activity: activity.Entry{Summary: "Saved the notification channel " + ch.Name + ". It starts once a test message arrives.",
						TargetKind: "notification-channel", TargetID: ch.ID.String()}}, nil
			},
		})
		reg.Register(actions.Definition{
			Name: scope.prefix + "test", Risk: actions.RiskSafe, MinRole: tenancy.RoleAdmin, InstanceLevel: scope.instance,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var in struct {
					ID uuid.UUID `json:"id"`
				}
				if err := c.Decode(&in); err != nil {
					return actions.Result{}, err
				}
				ch, err := getChannel(ctx, tx, wsOf(c), in.ID)
				if err != nil {
					return actions.Result{}, err
				}
				err = d.send(ctx, ch, Message{Subject: "Test from Stackstead", What: "This is a test message from Stackstead.",
					Matters: "If you can read it, this channel works, and backup problems will reach you here.", Todo: "Nothing to do."})
				if err != nil {
					_, _ = tx.Exec(ctx, `update notification_channels set is_on = false, last_error = $2 where id = $1`, ch.ID, err.Error())
					return actions.Result{Output: map[string]any{"ok": false, "message": err.Error()},
						Activity: activity.Entry{Summary: "The test message of " + ch.Name + " did not arrive: " + err.Error(), TargetKind: "notification-channel", TargetID: ch.ID.String()}}, nil
				}
				if _, err := tx.Exec(ctx, `update notification_channels set is_on = true, fails_in_a_row = 0, last_error = '' where id = $1`, ch.ID); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": true},
					Activity: activity.Entry{Summary: "Sent a test message through " + ch.Name + "; it is on", TargetKind: "notification-channel", TargetID: ch.ID.String()}}, nil
			},
		})
		reg.Register(actions.Definition{
			Name: scope.prefix + "delete", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin, InstanceLevel: scope.instance,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var in struct {
					ID uuid.UUID `json:"id"`
				}
				if err := c.Decode(&in); err != nil {
					return actions.Result{}, err
				}
				ch, err := getChannel(ctx, tx, wsOf(c), in.ID)
				if err != nil {
					return actions.Result{}, err
				}
				if _, err := tx.Exec(ctx, `delete from notification_channels where id = $1`, ch.ID); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": true},
					Activity: activity.Entry{Summary: "Removed the notification channel " + ch.Name, TargetKind: "notification-channel", TargetID: ch.ID.String()}}, nil
			},
		})
	}
}

// send opens a channel's secret and sends through its kind's sender.
func (d *Deps) send(ctx context.Context, ch Channel, m Message) error {
	s := d.Senders[ch.Kind]
	if s == nil {
		return errors.New("this kind of channel can't send yet")
	}
	secret := ""
	if len(ch.SecretSealed) > 0 {
		b, err := d.Box.Open(ch.SecretSealed, channelAAD(ch.ID))
		if err != nil {
			return errors.New("the channel's secret could not be opened; save it again")
		}
		secret = string(b)
	}
	return s.Send(ctx, ch, secret, m)
}
