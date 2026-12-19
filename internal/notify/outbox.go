package notify

// The outbox: messages wait in the database until their channel takes them,
// retried with growing waits, so a mail server that is down for an hour
// loses nothing. The first retries come quickly (a blip should not delay an
// outage by long). Three failures in a row mark the channel "not
// delivering"; three setup failures in a row (a token or login refused)
// pause it; a message gives up after 8 tries. A channel that is paused, or
// that has not delivered a Wake me message for 15 minutes, is reported
// through Deps.Trouble.

import (
	"context"
	"encoding/json"
	"errors"
	"net/mail"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// maxTries is how many times a message is tried before it is dropped.
const maxTries = 8

// wakeLate is how long a Wake me message may wait undelivered before its
// channel counts as not delivering.
const wakeLate = 15 * time.Minute

// backoff is the wait after the nth failed try: about five quick tries over
// ten minutes, then longer waits.
func backoff(n int) time.Duration {
	waits := []time.Duration{time.Minute, time.Minute, 2 * time.Minute, 3 * time.Minute, 3 * time.Minute, 30 * time.Minute}
	if n-1 < len(waits) {
		return waits[max(n-1, 0)]
	}
	return 2 * time.Hour
}

// Level is how loud a message is: it decides which channels and people get
// it, and whether quiet hours may hold it.
type Level string

// The three levels. On screen: Wake me, Tell me today, Just keep it.
const (
	// Wake is what hurts now: outages and data at risk, at any hour.
	Wake Level = "wake"
	// Today is what needs doing but can wait for the morning.
	Today Level = "today"
	// Keep stays in the dashboard: the bell and the Alerts page.
	Keep Level = "keep"
)

// Route is where an alert's message goes: its level, the app it is about,
// the people it is theirs for, and a channel not to use.
type Route struct {
	Level Level
	// ProjectID is the app the alert is about; nil for a server, backup
	// storage or the installation.
	ProjectID *uuid.UUID
	// Mine are the users it is theirs for: whoever started a failed deploy,
	// and the people added to the app.
	Mine []uuid.UUID
	// Skip is a channel not to use: the one a "Channel not delivering"
	// alert is about.
	Skip *uuid.UUID
	// Apps are the apps its words name besides ProjectID (a grouped backup
	// alert names each). A member who sees only some apps is sent it only
	// when they see every one; AppsUnknown is a message that names apps no
	// longer listed (a group that ended), sent to such a member only when it
	// is theirs (Mine).
	Apps        []uuid.UUID
	AppsUnknown bool
}

// Enqueue queues m at level lvl for every channel of the workspace (or the
// installation, when ws is nil) that is on.
func (d *Deps) Enqueue(ctx context.Context, q db.Querier, ws *uuid.UUID, m Message, lvl Level) error {
	return d.enqueue(ctx, q, ws, m, nil, "", Route{Level: lvl})
}

// EnqueueFor queues m as an alert's message: role is opened, reminder or
// resolved, and r is where it goes. At send time an opened or reminder
// message for an alert that has resolved is dropped, and so is a resolved
// message whose channel never got the alert's opening.
func (d *Deps) EnqueueFor(ctx context.Context, q db.Querier, ws *uuid.UUID, m Message, alertID uuid.UUID, role string, r Route) error {
	return d.enqueue(ctx, q, ws, m, &alertID, role, r)
}

func (d *Deps) enqueue(ctx context.Context, q db.Querier, ws *uuid.UUID, m Message, alertID *uuid.UUID, role string, r Route) error {
	if r.Level == "" {
		r.Level = Today
	}
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	// created_at is the wall clock, not the transaction's start, so messages
	// queued in one transaction go out in the order they were queued.
	// A chat channel gets a message when it is on, not paused, takes its
	// level, and is not the one to skip.
	h, err := d.hold(ctx, q, ws, r.Level)
	if err != nil {
		return err
	}
	if _, err := q.Exec(ctx, `insert into notification_outbox (id, channel_id, message, next_at, queued_at, alert_id, role, level, morning, created_at)
		select gen_random_uuid(), id, $2, $8, $3, $4, $5, $6, $9, clock_timestamp() from notification_channels
		where workspace_id is not distinct from $1 and kind <> 'email' and is_on and paused_at is null and $6 = any(levels)
		  and id is distinct from $7`,
		ws, raw, d.now(), alertID, role, string(r.Level), r.Skip, h.next, h.morning); err != nil {
		return err
	}
	return d.enqueueEmail(ctx, q, ws, raw, alertID, role, r, h)
}

// held is when a new message is first tried: now, or, for Tell me today
// in quiet hours, the window's end, folded into the morning message.
type held struct {
	next    time.Time
	morning bool
}

// hold works out when a message of level l is first tried.
func (d *Deps) hold(ctx context.Context, q db.Querier, ws *uuid.UUID, l Level) (held, error) {
	now := d.now()
	if l != Today || ws == nil {
		return held{next: now}, nil
	}
	z, err := QuietOf(ctx, q, ws)
	if err != nil {
		return held{}, err
	}
	if end, ok := z.HeldUntil(now); ok {
		return held{next: end, morning: true}, nil
	}
	return held{next: now}, nil
}

// enqueueEmail queues an email for each person who hears it by their own
// choice, and one for the other addresses when the email channel's levels
// take it. Email never carries Just keep it.
func (d *Deps) enqueueEmail(ctx context.Context, q db.Querier, ws *uuid.UUID, raw []byte, alertID *uuid.UUID, role string, r Route, h held) error {
	if r.Level == Keep {
		return nil
	}
	ch, err := scanChannel(q.QueryRow(ctx, `select `+channelCols+` from notification_channels
		where workspace_id is not distinct from $1 and kind = 'email' and is_on and paused_at is null and id is distinct from $2`, ws, r.Skip))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	insert := func(user *uuid.UUID, to string, mine bool) error {
		_, err := q.Exec(ctx, `insert into notification_outbox (id, channel_id, message, next_at, queued_at, alert_id, role, level, user_id, recipient, mine, morning, created_at)
			values (gen_random_uuid(), $1, $2, $10, $3, $4, $5, $6, $7, $8, $9, $11, clock_timestamp())`,
			ch.ID, raw, d.now(), alertID, role, string(r.Level), user, to, mine, h.next, h.morning)
		return err
	}
	ps, err := Recipients(ctx, q, ws, r)
	if err != nil {
		return err
	}
	sort.Slice(ps, func(i, j int) bool { return ps[i].Email < ps[j].Email })
	people := make([]string, 0, len(ps))
	for _, p := range ps {
		if err := insert(&p.UserID, p.Email, p.Mine); err != nil {
			return err
		}
		people = append(people, p.Email)
	}
	// An address that is already a person's on this message is not sent
	// to twice (issue 490).
	if others := without(ch.Config["others"], people); others != "" && slices.Contains(ch.Levels, r.Level) {
		return insert(nil, others, false)
	}
	return nil
}

// without is the address list others less any address in skip, compared
// without regard to case. A list that does not parse is left as it is: the
// sender reports it.
func without(others string, skip []string) string {
	if others == "" || len(skip) == 0 {
		return others
	}
	list, err := mail.ParseAddressList(others)
	if err != nil {
		return others
	}
	drop := make(map[string]bool, len(skip))
	for _, s := range skip {
		drop[strings.ToLower(strings.TrimSpace(s))] = true
	}
	keep := make([]string, 0, len(list))
	for _, a := range list {
		if drop[strings.ToLower(a.Address)] {
			continue
		}
		if a.Name == "" {
			keep = append(keep, a.Address)
		} else {
			keep = append(keep, a.String())
		}
	}
	if len(keep) == len(list) {
		return others
	}
	return strings.Join(keep, ", ")
}

// leaseFor is how long a sender holds a message it took; another sender
// leaves it alone until then.
const leaseFor = time.Minute

// Deliver tries every message that is due once. Each is taken with a lease
// first, so two senders never send the same message.
func (d *Deps) Deliver(ctx context.Context) error {
	// Security notices have no channel: they go their own way (#36).
	if err := d.deliverSecurity(ctx); err != nil {
		return err
	}
	now := d.now()
	rows, err := d.Pool.Query(ctx, `update notification_outbox o set lease_until = $3
		where o.id in (select o2.id from notification_outbox o2 join notification_channels c on c.id = o2.channel_id
			where o2.sent_at is null and o2.dropped_at is null and o2.attempts < $2 and o2.next_at <= $1 and c.is_on and c.paused_at is null
			  and (o2.lease_until is null or o2.lease_until <= $1)
			order by o2.created_at, o2.id limit 100 for update of o2 skip locked)
		returning o.id`, now, maxTries, now.Add(leaseFor))
	if err != nil {
		return err
	}
	var ids []uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(ids) == 0 {
		return d.checkLate(ctx)
	}
	rows, err = d.Pool.Query(ctx, `select o.id, o.message, o.attempts, o.alert_id, o.role, coalesce(a.state, ''), o.user_id, o.recipient, o.mine, o.level, o.morning,
		coalesce(a.title, ''), a.opened_at, a.resolved_at, `+prefixedChannelCols+`
		from notification_outbox o join notification_channels c on c.id = o.channel_id left join alerts a on a.id = o.alert_id
		where o.id = any($1) order by o.created_at, o.id`, ids)
	if err != nil {
		return err
	}
	type item struct {
		id         uuid.UUID
		m          Message
		attempts   int
		alertID    *uuid.UUID
		role       string
		alertState string
		userID     *uuid.UUID
		recipient  string
		mine       bool
		level      Level
		ch         Channel
		morning    bool
		// The alert's own title and times, for the morning message.
		title            string
		opened, resolved *time.Time
	}
	var items []item
	for rows.Next() {
		var it item
		var raw []byte
		var levels []string
		c := &it.ch
		if err := rows.Scan(&it.id, &raw, &it.attempts, &it.alertID, &it.role, &it.alertState, &it.userID, &it.recipient, &it.mine, &it.level, &it.morning,
			&it.title, &it.opened, &it.resolved, &c.ID, &c.WorkspaceID, &c.Kind, &c.Name, &c.Config, &c.SecretSealed, &c.On, &c.FailsInARow, &c.LastError, &levels, &c.PausedAt); err != nil {
			rows.Close()
			return err
		}
		_ = json.Unmarshal(raw, &it.m)
		it.ch.Levels = toLevels(levels)
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	// What is still worth saying: a person who left, or whose choice no
	// longer takes it, gets nothing, and neither does what is stale.
	var keep []item
	for _, it := range items {
		gone := it.userID != nil && !stillHears(ctx, d.Pool, it.ch.WorkspaceID, *it.userID, it.level, it.mine)
		if gone || it.alertID != nil && d.stale(ctx, it.alertID, it.role, it.alertState, it.ch.ID, it.recipient, it.userID != nil) {
			if _, err := d.Pool.Exec(ctx, `update notification_outbox set dropped_at = $2, lease_until = null where id = $1`, it.id, d.now()); err != nil {
				return err
			}
			continue
		}
		keep = append(keep, it)
	}
	// One send each, except that the rows held through quiet hours go out
	// together, as one morning message per channel and recipient.
	type unit struct {
		ids       []uuid.UUID
		attempts  int
		ch        Channel
		recipient string
		m         Message
	}
	var units []unit
	mornings := map[[2]string]int{}
	lines := map[int][]morningLine{}
	for _, it := range keep {
		if !it.morning {
			units = append(units, unit{ids: []uuid.UUID{it.id}, attempts: it.attempts, ch: it.ch, recipient: it.recipient, m: it.m})
			continue
		}
		key := [2]string{it.ch.ID.String(), it.recipient}
		i, ok := mornings[key]
		if !ok {
			i = len(units)
			mornings[key] = i
			units = append(units, unit{ch: it.ch, recipient: it.recipient})
		}
		units[i].ids = append(units[i].ids, it.id)
		units[i].attempts = max(units[i].attempts, it.attempts)
		lines[i] = append(lines[i], morningLine{role: it.role, m: it.m, title: it.title, opened: it.opened, resolved: it.resolved})
	}
	zones := map[uuid.UUID]*time.Location{}
	for i, ls := range lines {
		ch := units[i].ch
		loc := time.UTC
		if ch.WorkspaceID != nil {
			if zones[*ch.WorkspaceID] == nil {
				z, _ := QuietOf(ctx, d.Pool, ch.WorkspaceID)
				zones[*ch.WorkspaceID] = z.Location()
			}
			loc = zones[*ch.WorkspaceID]
		}
		units[i].m = morningMessage(ls, loc)
	}
	paused := map[uuid.UUID]bool{}
	for _, it := range units {
		now := d.now()
		if paused[it.ch.ID] {
			// Paused by an earlier message in this batch: the rows wait for
			// the channel to be put right.
			if _, err := d.Pool.Exec(ctx, `update notification_outbox set lease_until = null where id = any($1)`, it.ids); err != nil {
				return err
			}
			continue
		}
		var err error
		if it.ch.Kind == KindEmail {
			err = d.sendMail(ctx, d.Pool, it.ch, it.recipient, it.m)
		} else {
			err = d.send(ctx, it.ch, it.m)
		}
		var partial *PartialError
		if errors.As(err, &partial) {
			// Taken for the addresses that work, or refused for good: never
			// sent again; the refused addresses are said on the channel.
			if _, e := d.Pool.Exec(ctx, `update notification_outbox set sent_at = $2, attempts = attempts + 1, lease_until = null where id = any($1)`, it.ids, now); e != nil {
				return e
			}
			if _, e := d.Pool.Exec(ctx, `update notification_channels set last_error = $2 where id = $1`, it.ch.ID, partial.Error()); e != nil {
				return e
			}
			d.logf("notify: %s: %v", it.ch.Name, partial)
			continue
		}
		var wait *RateLimitError
		if errors.As(err, &wait) {
			// Asked to wait: this message and the channel's others wait that
			// long; not a failure of the channel (#568).
			if _, e := d.Pool.Exec(ctx, `update notification_outbox set next_at = $2, lease_until = null where id = any($1)`, it.ids, now.Add(wait.After)); e != nil {
				return e
			}
			paused[it.ch.ID] = true
			d.logf("notify: %s: %v", it.ch.Name, wait)
			continue
		}
		if err != nil {
			n := it.attempts + 1
			if _, e := d.Pool.Exec(ctx, `update notification_outbox set attempts = $2, next_at = $3, lease_until = null where id = any($1)`, it.ids, n, now.Add(backoff(n))); e != nil {
				return e
			}
			var setup *SetupError
			isSetup := errors.As(err, &setup)
			var setupFails int
			if e := d.Pool.QueryRow(ctx, `update notification_channels set fails_in_a_row = fails_in_a_row + 1, last_error = $2,
				setup_fails = case when $3 then setup_fails + 1 else 0 end where id = $1 returning setup_fails`,
				it.ch.ID, err.Error(), isSetup).Scan(&setupFails); e != nil {
				return e
			}
			d.logf("notify: %s did not take a message (try %d): %v", it.ch.Name, n, err)
			if isSetup && setupFails >= pauseAfter {
				if _, e := d.Pool.Exec(ctx, `update notification_channels set paused_at = $2, troubled_at = $2 where id = $1`, it.ch.ID, now); e != nil {
					return e
				}
				paused[it.ch.ID] = true
				d.logf("notify: paused %s: %s", it.ch.Name, setup.Reason)
				d.trouble(ctx, it.ch, setup.Reason)
			}
			continue
		}
		if _, err := d.Pool.Exec(ctx, `update notification_outbox set sent_at = $2, attempts = attempts + 1, lease_until = null where id = any($1)`, it.ids, now); err != nil {
			return err
		}
		// A channel that had trouble and delivers again clears its alert.
		tag, err := d.Pool.Exec(ctx, `update notification_channels set troubled_at = null where id = $1 and troubled_at is not null`, it.ch.ID)
		if err != nil {
			return err
		}
		if _, err := d.Pool.Exec(ctx, `update notification_channels set fails_in_a_row = 0, last_error = '', setup_fails = 0 where id = $1`, it.ch.ID); err != nil {
			return err
		}
		if tag.RowsAffected() > 0 {
			d.fine(ctx, it.ch)
		}
	}
	return d.checkLate(ctx)
}

// checkLate reports each channel with a Wake me message still undelivered
// 15 minutes after it was queued, once: not again until it delivers, is
// edited or is tested.
func (d *Deps) checkLate(ctx context.Context) error {
	now := d.now()
	rows, err := d.Pool.Query(ctx, `update notification_channels c set troubled_at = $1
		where c.troubled_at is null and c.is_on and c.paused_at is null and exists (
			select 1 from notification_outbox o where o.channel_id = c.id and o.level = 'wake'
			  and o.sent_at is null and o.dropped_at is null and o.queued_at <= $2)
		returning `+channelCols, now, now.Add(-wakeLate))
	if err != nil {
		return err
	}
	late, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Channel, error) { return scanChannel(r) })
	if err != nil {
		return err
	}
	for _, ch := range late {
		reason := "a message that should wake you has not been delivered in 15 minutes"
		if ch.LastError != "" {
			reason += " (" + ch.LastError + ")"
		}
		d.trouble(ctx, ch, reason)
	}
	return nil
}

// stale reports whether an alert's message no longer needs saying: the
// opening or a reminder of an alert that has resolved, or a recovery whose
// opening that place (a channel, and for email the recipient) was to hear
// and never did. A person hears "it is back" only when they heard the
// problem.
func (d *Deps) stale(ctx context.Context, alertID *uuid.UUID, role, state string, channel uuid.UUID, recipient string, person bool) bool {
	switch role {
	case "opened", "reminder":
		return state == "resolved"
	case "resolved":
		// Dropped only when the channel was to hear the opening and never
		// did. An alert with no opening here at all (one carried over from
		// before alerts, or opened before the channel was added) still says
		// it is fixed, except to a person, who is told only what they heard.
		var sent, queued int
		_ = d.Pool.QueryRow(ctx, `select count(*) filter (where sent_at is not null), count(*) from notification_outbox
			where alert_id = $1 and channel_id = $2 and recipient = $3 and role in ('opened', 'reminder')`, *alertID, channel, recipient).Scan(&sent, &queued)
		return sent == 0 && (queued > 0 || person)
	}
	return false
}

const prefixedChannelCols = `c.id, c.workspace_id, c.kind, c.name, c.config, coalesce(c.secret_sealed, ''), c.is_on, c.fails_in_a_row, c.last_error, c.levels, c.paused_at`

// Run delivers every 30 seconds until ctx ends, and removes sent messages
// after 30 days.
func (d *Deps) Run(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		if err := d.Deliver(ctx); err != nil && ctx.Err() == nil {
			d.logf("notify: %v", err)
		}
		_, _ = d.Pool.Exec(ctx, `delete from notification_outbox where (sent_at is not null or dropped_at is not null or attempts >= $2) and created_at < $1`,
			d.now().Add(-30*24*time.Hour), maxTries)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
