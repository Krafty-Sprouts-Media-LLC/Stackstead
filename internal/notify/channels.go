package notify

// Channels: where messages go. A workspace has its own; the installation has
// its own (WorkspaceID nil) for the platform's backup. A saved channel is off
// until a test message sent from it arrives.

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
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

// pauseAfter is how many setup failures in a row (a token or login refused)
// pause a channel: it is wrong, and trying again will not help.
const pauseAfter = 3

// DefaultLevels are the levels a channel takes until someone changes them.
var DefaultLevels = []Level{Wake, Today}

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
	// Levels are the levels it gets: wake, today, keep.
	Levels []Level `json:"levels"`
	// PausedAt is when setup failures paused it; nil when it is not paused.
	PausedAt *time.Time `json:"pausedAt"`
}

// Status is on, off (until a test arrives), paused (setup failures; it
// needs putting right and a test) or not-delivering.
func (c Channel) Status() string {
	switch {
	case c.PausedAt != nil:
		return "paused"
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
	// Trouble, when set, is told that a channel cannot deliver and why: the
	// brain opens a "Channel not delivering" alert with it. notify never
	// imports alerts, so the hook goes this way round.
	Trouble func(ctx context.Context, ch Channel, reason string)
	// Fine, when set, is told that a channel that had trouble delivers
	// again (or was removed), to clear that alert.
	Fine func(ctx context.Context, ch Channel)
	// SecurityUndelivered, when set, is told that a security notice gave
	// up after maxTries: the brain records an alert and an Activity line,
	// so a notice that never arrived is seen (#36).
	SecurityUndelivered func(ctx context.Context, u Undelivered)
	// Probe, when set, is the port test a mail test runs first (ProbePorts).
	Probe func(ctx context.Context, host string) (port int, tls string, err error)
	// Resolver, when set, looks up the sending domain's records when the
	// mail service or where to look is saved (CheckRecords).
	Resolver Resolver
}

func (d *Deps) trouble(ctx context.Context, ch Channel, reason string) {
	if d.Trouble != nil {
		d.Trouble(ctx, ch, reason)
	}
}

func (d *Deps) fine(ctx context.Context, ch Channel) {
	if d.Fine != nil {
		d.Fine(ctx, ch)
	}
}

// Public is the dashboard's address messages link to, without a trailing slash.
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

const channelCols = `id, workspace_id, kind, name, config, coalesce(secret_sealed, ''), is_on, fails_in_a_row, last_error, levels, paused_at`

func scanChannel(r pgx.Row) (Channel, error) {
	var c Channel
	var levels []string
	err := r.Scan(&c.ID, &c.WorkspaceID, &c.Kind, &c.Name, &c.Config, &c.SecretSealed, &c.On, &c.FailsInARow, &c.LastError, &levels, &c.PausedAt)
	c.Levels = toLevels(levels)
	return c, err
}

// toLevels turns stored levels into Levels.
func toLevels(ss []string) []Level {
	out := make([]Level, 0, len(ss))
	for _, s := range ss {
		out = append(out, Level(s))
	}
	return out
}

// checkLevels checks a channel's new levels: at least one, each known, and
// never Just keep it by email.
func checkLevels(kind string, levels []Level) ([]string, error) {
	if len(levels) == 0 {
		return nil, actions.Invalid("A channel needs at least one level. To stop it, turn it off.")
	}
	seen := map[Level]bool{}
	var out []string
	for _, l := range []Level{Wake, Today, Keep} {
		for _, x := range levels {
			if x == l && !seen[l] {
				seen[l] = true
				out = append(out, string(l))
			}
		}
	}
	for _, x := range levels {
		if !seen[x] {
			return nil, actions.Invalid("A level is Wake me, Tell me today or Just keep it.")
		}
	}
	if kind == KindEmail && seen[Keep] {
		return nil, actions.Invalid("Email never carries Just keep it: those stay in the dashboard, in the bell and on the Alerts page.")
	}
	return out, nil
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
	Others   string     `json:"others"`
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
		// Email reaches people by their own choice; "others" are any
		// addresses besides them, which get what the channel's levels say.
		others := strings.TrimSpace(in.Others)
		if others == "" {
			others = strings.TrimSpace(in.To) // the form before the mail service
		}
		if others != "" {
			list, err := mail.ParseAddressList(others)
			if err != nil {
				return nil, actions.Invalid("Enter other addresses as email addresses, separated by commas, or leave it empty.")
			}
			var out []string
			for _, a := range list {
				out = append(out, a.Address)
			}
			others = strings.Join(out, ", ")
		}
		return map[string]string{"others": others}, nil
	}
	return nil, actions.Invalid("A channel is email or Telegram.")
}

// RegisterActions adds the channel actions, for workspaces and for the
// installation.
func RegisterActions(reg *actions.Registry, d *Deps) {
	registerApp(reg)
	registerQuiet(reg)
	registerAppsLogin(reg, d)
	registerAppMail(reg, d.now)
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
				if in.Kind == KindEmail && in.ID == nil {
					// One email channel per workspace: saving another edits it.
					if old, err := emailChannel(ctx, tx, wsOf(c)); err == nil {
						in.ID = &old.ID
					}
				}
				if in.Kind == KindEmail && in.Host != "" {
					// The form before the mail service sent its server here.
					if _, err := d.saveMail(ctx, tx, wsOf(c), mailInput{Host: in.Host, Port: in.Port, TLS: in.TLS, Username: in.Username,
						From: in.From, Secret: in.Secret}); err != nil {
						return actions.Result{}, err
					}
					in.Secret = ""
					if in.ID == nil {
						old, err := emailChannel(ctx, tx, wsOf(c))
						if err != nil {
							return actions.Result{}, err
						}
						in.ID = &old.ID
					}
				}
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
				if in.Secret != "" && ch.Kind != KindEmail {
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
				// Editing a paused channel resets its count; it waits for a test.
				if _, err := tx.Exec(ctx, `insert into notification_channels (id, workspace_id, kind, name, config, secret_sealed, is_on, fails_in_a_row, last_error)
					values ($1, $2, $3, $4, $5, $6, false, 0, '')
					on conflict (id) do update set name = $4, config = $5, secret_sealed = $6, is_on = false, fails_in_a_row = 0, last_error = '',
						paused_at = null, setup_fails = 0`,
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
				return d.testChannel(ctx, tx, c, ch)
			},
		})
		mailPrefix := strings.Replace(scope.prefix, "channel.", "mail.", 1)
		reg.Register(actions.Definition{
			Name: mailPrefix + "save", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin, InstanceLevel: scope.instance,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var in mailInput
				if err := c.Decode(&in); err != nil {
					return actions.Result{}, err
				}
				m, err := d.saveMail(ctx, tx, wsOf(c), in)
				if err != nil {
					return actions.Result{}, err
				}
				if d.Resolver != nil {
					// A new From domain: its records again, at once.
					if err := checkAndStore(ctx, tx, d.Resolver, m, d.now()); err != nil {
						return actions.Result{}, err
					}
				}
				return actions.Result{Output: map[string]any{"id": m.ID}, Activity: mailActivity(m)}, nil
			},
		})
		reg.Register(actions.Definition{
			Name: mailPrefix + "test", Risk: actions.RiskSafe, MinRole: tenancy.RoleAdmin, InstanceLevel: scope.instance,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				ch, err := emailChannel(ctx, tx, wsOf(c))
				if err != nil {
					return actions.Result{}, err
				}
				return d.testChannel(ctx, tx, c, ch)
			},
		})
		reg.Register(actions.Definition{
			Name: mailPrefix + "records.set", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin, InstanceLevel: scope.instance,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var in recordsInput
				if err := c.Decode(&in); err != nil {
					return actions.Result{}, err
				}
				a, err := d.setRecords(ctx, tx, wsOf(c), in)
				if err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": true}, Activity: a}, nil
			},
		})
		choiceName := "notify.choice.set"
		if scope.instance {
			choiceName = "notify.instance.choice.set"
		}
		reg.Register(actions.Definition{
			Name: choiceName, Risk: actions.RiskLow, MinRole: tenancy.RoleViewer, InstanceLevel: scope.instance,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var in struct {
					Choice Choice `json:"choice"`
				}
				if err := c.Decode(&in); err != nil {
					return actions.Result{}, err
				}
				if err := setChoice(ctx, tx, wsOf(c), c.Actor.UserID, in.Choice); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": true, "choice": in.Choice},
					Activity: activity.Entry{Summary: "Chose to hear by email: " + in.Choice.Words() + ".", TargetKind: "notification-choice", TargetID: c.Actor.UserID.String()}}, nil
			},
		})
		reg.Register(actions.Definition{
			Name: scope.prefix + "levels", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin, InstanceLevel: scope.instance,
			Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
				var in struct {
					ID     uuid.UUID `json:"id"`
					Levels []Level   `json:"levels"`
				}
				if err := c.Decode(&in); err != nil {
					return actions.Result{}, err
				}
				ch, err := getChannel(ctx, tx, wsOf(c), in.ID)
				if err != nil {
					return actions.Result{}, err
				}
				levels, err := checkLevels(ch.Kind, in.Levels)
				if err != nil {
					return actions.Result{}, err
				}
				if _, err := tx.Exec(ctx, `update notification_channels set levels = $2 where id = $1`, ch.ID, levels); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": true, "levels": levels},
					Activity: activity.Entry{Summary: ch.Name + " now gets: " + levelWords(toLevels(levels)) + ".",
						TargetKind: "notification-channel", TargetID: ch.ID.String()}}, nil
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
				d.fine(ctx, ch) // a removed channel no longer needs putting right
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

// levelWords says levels as people read them: "Wake me and Tell me today".
func levelWords(levels []Level) string {
	words := map[Level]string{Wake: "Wake me", Today: "Tell me today", Keep: "Just keep it"}
	var out []string
	for _, l := range levels {
		out = append(out, words[l])
	}
	switch len(out) {
	case 0:
		return "nothing"
	case 1:
		return out[0]
	}
	return strings.Join(out[:len(out)-1], ", ") + " and " + out[len(out)-1]
}

// testAddresses are where an email test goes: the person testing, and the
// other addresses.
func testAddresses(ctx context.Context, q db.Querier, user uuid.UUID, ch Channel) string {
	var to []string
	var email string
	if user != uuid.Nil && q.QueryRow(ctx, `select email from users where id = $1`, user).Scan(&email) == nil && email != "" {
		to = append(to, email)
	}
	if o := without(ch.Config["others"], to); o != "" {
		to = append(to, o)
	}
	return strings.Join(to, ", ")
}

// testChannel sends a test through ch, whatever its levels: when it
// arrives the channel is on (and no longer paused), else it stays off.
func (d *Deps) testChannel(ctx context.Context, tx pgx.Tx, c actions.Call, ch Channel) (actions.Result, error) {
	var err error
	test := Message{Subject: "Test from Stackstead", What: "This is a test message from Stackstead.",
		Matters: "If you can read it, this channel works, and alerts will reach you here.", Todo: "Nothing to do."}
	ports := ""
	if ch.Kind == KindEmail {
		ports = d.probeMail(ctx, tx, ch.WorkspaceID)
		err = d.sendMail(ctx, tx, ch, testAddresses(ctx, tx, c.Actor.UserID, ch), test)
	} else {
		err = d.send(ctx, ch, test)
	}
	if err != nil {
		_, _ = tx.Exec(ctx, `update notification_channels set is_on = false, last_error = $2 where id = $1`, ch.ID, err.Error())
		return actions.Result{Output: map[string]any{"ok": false, "message": err.Error(), "ports": ports},
			Activity: activity.Entry{Summary: "The test message of " + ch.Name + " did not arrive: " + err.Error(), TargetKind: "notification-channel", TargetID: ch.ID.String()}}, nil
	}
	var troubled bool
	if err := tx.QueryRow(ctx, `select troubled_at is not null from notification_channels where id = $1 for update`, ch.ID).Scan(&troubled); err != nil {
		return actions.Result{}, err
	}
	if _, err := tx.Exec(ctx, `update notification_channels set is_on = true, fails_in_a_row = 0, last_error = '', paused_at = null, setup_fails = 0,
		troubled_at = null where id = $1`, ch.ID); err != nil {
		return actions.Result{}, err
	}
	if troubled {
		d.fine(ctx, ch)
	}
	return actions.Result{Output: map[string]any{"ok": true, "ports": ports},
		Activity: activity.Entry{Summary: "Sent a test message through " + ch.Name + "; it is on", TargetKind: "notification-channel", TargetID: ch.ID.String()}}, nil
}

// TelegramChat is one Telegram channel's bot token and chat, opened.
type TelegramChat struct{ Token, ChatID string }

// TelegramChannels are a workspace's Telegram channels that are on and not
// paused, with their bot tokens opened: a move gives them to the helper of
// the server it leaves, which tells the owners itself when Stackstead is
// gone (#546). A channel whose token can't be opened is left out.
func TelegramChannels(ctx context.Context, q db.Querier, box *secrets.Box, ws uuid.UUID) ([]TelegramChat, error) {
	list, err := Channels(ctx, q, &ws)
	if err != nil {
		return nil, err
	}
	var out []TelegramChat
	for _, ch := range list {
		if ch.Kind != KindTelegram || !ch.On || ch.PausedAt != nil || len(ch.SecretSealed) == 0 || ch.Config["chatId"] == "" {
			continue
		}
		b, err := box.Open(ch.SecretSealed, channelAAD(ch.ID))
		if err != nil {
			continue
		}
		out = append(out, TelegramChat{Token: string(b), ChatID: ch.Config["chatId"]})
	}
	return out, nil
}
