package notify

// The outbox: messages wait in the database until their channel takes them,
// retried with growing waits, so a mail server that is down for an hour
// loses nothing. Three failures in a row mark the channel "not delivering";
// a message gives up after 8 tries.

import (
	"context"
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// maxTries is how many times a message is tried before it is dropped.
const maxTries = 8

// backoff is the wait after the nth failed try.
func backoff(n int) time.Duration {
	waits := []time.Duration{time.Minute, 5 * time.Minute, 30 * time.Minute, 2 * time.Hour}
	if n-1 < len(waits) {
		return waits[max(n-1, 0)]
	}
	return 2 * time.Hour
}

// Enqueue queues m for every channel of the workspace (or the installation,
// when ws is nil) that is on.
func (d *Deps) Enqueue(ctx context.Context, q db.Querier, ws *uuid.UUID, m Message) error {
	raw, err := json.Marshal(m)
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `insert into notification_outbox (id, channel_id, message, next_at)
		select gen_random_uuid(), id, $2, $3 from notification_channels where workspace_id is not distinct from $1 and is_on`,
		ws, raw, d.now())
	return err
}

// Deliver tries every message that is due once.
func (d *Deps) Deliver(ctx context.Context) error {
	rows, err := d.Pool.Query(ctx, `select o.id, o.message, o.attempts, `+prefixedChannelCols+`
		from notification_outbox o join notification_channels c on c.id = o.channel_id
		where o.sent_at is null and o.attempts < $2 and o.next_at <= $1 and c.is_on
		order by o.created_at, o.id limit 100`, d.now(), maxTries)
	if err != nil {
		return err
	}
	type item struct {
		id       uuid.UUID
		m        Message
		attempts int
		ch       Channel
	}
	var items []item
	for rows.Next() {
		var it item
		var raw []byte
		c := &it.ch
		if err := rows.Scan(&it.id, &raw, &it.attempts, &c.ID, &c.WorkspaceID, &c.Kind, &c.Name, &c.Config, &c.SecretSealed, &c.On, &c.FailsInARow, &c.LastError); err != nil {
			rows.Close()
			return err
		}
		_ = json.Unmarshal(raw, &it.m)
		items = append(items, it)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, it := range items {
		now := d.now()
		if err := d.send(ctx, it.ch, it.m); err != nil {
			n := it.attempts + 1
			if _, e := d.Pool.Exec(ctx, `update notification_outbox set attempts = $2, next_at = $3 where id = $1`, it.id, n, now.Add(backoff(n))); e != nil {
				return e
			}
			if _, e := d.Pool.Exec(ctx, `update notification_channels set fails_in_a_row = fails_in_a_row + 1, last_error = $2 where id = $1`,
				it.ch.ID, err.Error()); e != nil {
				return e
			}
			d.logf("notify: %s did not take a message (try %d): %v", it.ch.Name, n, err)
			continue
		}
		if _, err := d.Pool.Exec(ctx, `update notification_outbox set sent_at = $2, attempts = attempts + 1 where id = $1`, it.id, now); err != nil {
			return err
		}
		if _, err := d.Pool.Exec(ctx, `update notification_channels set fails_in_a_row = 0, last_error = '' where id = $1`, it.ch.ID); err != nil {
			return err
		}
	}
	return nil
}

const prefixedChannelCols = `c.id, c.workspace_id, c.kind, c.name, c.config, coalesce(c.secret_sealed, ''), c.is_on, c.fails_in_a_row, c.last_error`

// Run delivers every 30 seconds until ctx ends, and removes sent messages
// after 30 days.
func (d *Deps) Run(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		if err := d.Deliver(ctx); err != nil && ctx.Err() == nil {
			d.logf("notify: %v", err)
		}
		_, _ = d.Pool.Exec(ctx, `delete from notification_outbox where (sent_at is not null or attempts >= $2) and created_at < $1`,
			d.now().Add(-30*24*time.Hour), maxTries)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
