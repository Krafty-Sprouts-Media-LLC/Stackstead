package notify

// Security notices (#36): one email to one person about a change to the
// security of someone's account, such as two-step sign-in turned off. They
// go to the owners of each workspace the person is in, never to a chat
// channel, through the workspace's own mail or else the installation's (as
// invitations do). Nobody's level choice, mute, quiet hours or morning
// digest applies: a person cannot turn them off. A notice that never
// arrives is not dropped silently: Deps.SecurityUndelivered is told, and
// the brain records it as an alert and an Activity line.

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Security is the level of a security notice. It is never a channel's
// level and no choice takes it or leaves it out.
const Security Level = "security"

// Told is what TellOwners queued for one workspace, or, with WorkspaceID
// nil, for the instance admins of a person in no workspace.
type Told struct {
	WorkspaceID *uuid.UUID
	Name        string
	// Queued is how many emails were queued. NoMail is true when neither
	// the workspace nor the installation has mail set up, so none were.
	Queued int
	NoMail bool
}

// recipient is one person a notice goes to.
type recipient struct {
	id    uuid.UUID
	email string
}

// TellOwners queues a security notice about person, inside q's
// transaction: for each workspace they are in, one email to each owner (the
// person too, when they are one), through the workspace's mail or else the
// installation's. A person in no workspace is told about to every other
// instance admin, through the installation's mail. msg makes the message
// for a workspace (nil for the instance admins).
func (d *Deps) TellOwners(ctx context.Context, q db.Querier, person uuid.UUID, msg func(ws *uuid.UUID) Message) ([]Told, error) {
	rows, err := q.Query(ctx, `select w.id, w.name from memberships m join workspaces w on w.id = m.workspace_id
		where m.user_id = $1 order by w.name, w.id`, person)
	if err != nil {
		return nil, err
	}
	type place struct {
		id   uuid.UUID
		name string
	}
	places, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (place, error) {
		var p place
		return p, r.Scan(&p.id, &p.name)
	})
	if err != nil {
		return nil, err
	}
	var told []Told
	if len(places) == 0 {
		admins, err := securityPeople(ctx, q, `select id, email from users where is_instance_admin and id <> $1 order by email`, person)
		if err != nil {
			return nil, err
		}
		t := Told{}
		ms, err := GetMail(ctx, q, nil)
		if err != nil {
			return nil, err
		}
		if ms == nil {
			t.NoMail = true
		} else if t.Queued, err = d.queueSecurity(ctx, q, nil, nil, admins, msg(nil)); err != nil {
			return nil, err
		}
		return append(told, t), nil
	}
	for _, p := range places {
		t, err := d.tellWorkspace(ctx, q, p.id, p.name, msg(&p.id))
		if err != nil {
			return nil, err
		}
		told = append(told, t)
	}
	return told, nil
}

// TellWorkspaceOwners queues a security notice to each owner of workspace
// ws, inside q's transaction, as TellOwners does for each workspace: such
// as a change of the workspace's backup key (#251).
func (d *Deps) TellWorkspaceOwners(ctx context.Context, q db.Querier, ws uuid.UUID, m Message) (Told, error) {
	var name string
	if err := q.QueryRow(ctx, `select name from workspaces where id = $1`, ws).Scan(&name); err != nil {
		return Told{}, err
	}
	return d.tellWorkspace(ctx, q, ws, name, m)
}

// tellWorkspace queues m to each owner of ws, through its mail or else the
// installation's.
func (d *Deps) tellWorkspace(ctx context.Context, q db.Querier, ws uuid.UUID, name string, m Message) (Told, error) {
	t := Told{WorkspaceID: &ws, Name: name}
	owners, err := securityPeople(ctx, q, `select u.id, u.email from memberships m join users u on u.id = m.user_id
		where m.workspace_id = $1 and m.role = 'owner' order by u.email`, ws)
	if err != nil {
		return t, err
	}
	// The workspace's own mail first, then the installation's.
	scope := &ws
	ms, err := GetMail(ctx, q, scope)
	if err != nil {
		return t, err
	}
	if ms == nil {
		scope = nil
		if ms, err = GetMail(ctx, q, nil); err != nil {
			return t, err
		}
	}
	if ms == nil {
		t.NoMail = true
	} else if t.Queued, err = d.queueSecurity(ctx, q, &ws, scope, owners, m); err != nil {
		return t, err
	}
	return t, nil
}

func securityPeople(ctx context.Context, q db.Querier, sql string, arg uuid.UUID) ([]recipient, error) {
	rows, err := q.Query(ctx, sql, arg)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (recipient, error) {
		var p recipient
		return p, r.Scan(&p.id, &p.email)
	})
}

// queueSecurity queues m for each of to, with no channel: ws is the
// workspace it is about, scope the workspace whose mail sends it (nil for
// the installation's).
func (d *Deps) queueSecurity(ctx context.Context, q db.Querier, ws, scope *uuid.UUID, to []recipient, m Message) (int, error) {
	raw, err := json.Marshal(m)
	if err != nil {
		return 0, err
	}
	now := d.now()
	for _, p := range to {
		if _, err := q.Exec(ctx, `insert into notification_outbox (id, channel_id, message, next_at, queued_at, level, user_id, recipient, mail_scope, workspace_id, created_at)
			values (gen_random_uuid(), null, $1, $2, $2, $3, $4, $5, $6, $7, clock_timestamp())`,
			raw, now, string(Security), p.id, p.email, scope, ws); err != nil {
			return 0, err
		}
	}
	return len(to), nil
}

// Undelivered is a security notice that gave up: who it was for, the
// workspace it was about (nil for the installation), why, and the message.
type Undelivered struct {
	WorkspaceID *uuid.UUID
	UserID      *uuid.UUID
	Recipient   string
	Reason      string
	Message     Message
}

// deliverSecurity tries every security notice that is due once. Each is
// taken with a lease first, so two senders never send the same one. Its
// tries and last error are kept on its own row.
func (d *Deps) deliverSecurity(ctx context.Context) error {
	now := d.now()
	rows, err := d.Pool.Query(ctx, `update notification_outbox o set lease_until = $3
		where o.id in (select id from notification_outbox
			where channel_id is null and sent_at is null and dropped_at is null and attempts < $2 and next_at <= $1
			  and (lease_until is null or lease_until <= $1)
			order by created_at, id limit 100 for update skip locked)
		returning o.id, o.message, o.attempts, o.recipient, o.mail_scope, o.workspace_id, o.user_id`, now, maxTries, now.Add(leaseFor))
	if err != nil {
		return err
	}
	type item struct {
		id        uuid.UUID
		m         Message
		attempts  int
		recipient string
		scope, ws *uuid.UUID
		userID    *uuid.UUID
	}
	items, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (item, error) {
		var it item
		var raw []byte
		if err := r.Scan(&it.id, &raw, &it.attempts, &it.recipient, &it.scope, &it.ws, &it.userID); err != nil {
			return it, err
		}
		return it, json.Unmarshal(raw, &it.m)
	})
	if err != nil {
		return err
	}
	for _, it := range items {
		now := d.now()
		ch := Channel{Kind: KindEmail, Name: "Security notice", WorkspaceID: it.scope}
		err := d.sendMail(ctx, d.Pool, ch, it.recipient, it.m)
		if err == nil {
			if _, err := d.Pool.Exec(ctx, `update notification_outbox set sent_at = $2, attempts = attempts + 1, last_error = '', lease_until = null where id = $1`, it.id, now); err != nil {
				return err
			}
			continue
		}
		var wait *RateLimitError
		if errors.As(err, &wait) {
			if _, e := d.Pool.Exec(ctx, `update notification_outbox set next_at = $2, lease_until = null where id = $1`, it.id, now.Add(wait.After)); e != nil {
				return e
			}
			continue
		}
		// An address refused for good is not tried again.
		n := it.attempts + 1
		var partial *PartialError
		if errors.As(err, &partial) {
			n = maxTries
		}
		if _, e := d.Pool.Exec(ctx, `update notification_outbox set attempts = $2, next_at = $3, last_error = $4, lease_until = null where id = $1`,
			it.id, n, now.Add(backoff(n)), err.Error()); e != nil {
			return e
		}
		d.logf("notify: a security notice to %s was not taken (try %d): %v", it.recipient, n, err)
		if n >= maxTries && d.SecurityUndelivered != nil {
			d.SecurityUndelivered(ctx, Undelivered{WorkspaceID: it.ws, UserID: it.userID, Recipient: it.recipient, Reason: err.Error(), Message: it.m})
		}
	}
	return nil
}
