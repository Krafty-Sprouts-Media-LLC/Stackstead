package backups

// After the switch (#546, the design's "move end" rule): when A's quiet
// time ended past the switch ("move end" ran there, it holds none, or a
// Redis pause lapsed), A may have taken writes while B did too. Nothing
// puts back by itself: both servers stop running the app, and an owner
// keeps the copy on B. A's copy is kept, as the old copy is after any move,
// until an owner removes it. Staying on A (Keep A) is not offered yet
// (#1470, #1433 review 3).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
)

// hhmm is how the move's words give a time.
func hhmm(t time.Time) string { return t.UTC().Format("15:04 UTC") }

// MoveNotifier hears when a move waits for an owner to keep the copy on
// the new server, and when it was kept (internal/alerts).
type MoveNotifier interface {
	MoveChoose(ctx context.Context, ws, env uuid.UUID, app, words, moveID string, to uuid.UUID, toName string)
	MoveChosen(ctx context.Context, ws, env uuid.UUID)
	// MoveOldCopy hears, once, of an old copy kept 30 days on server from.
	MoveOldCopy(ctx context.Context, ws, from uuid.UUID, app, fromName, words string)
}

// chooseMove marks a switched move as waiting for the owner's choice, after
// A's helper said its quiet time is over: "move end" ran there at byHand,
// or, with byHand nil, said says why. It runs from no lease renewer (it
// stops them). False when the move was no longer switched.
func (d *Deps) chooseMove(ctx context.Context, id uuid.UUID, byHand *time.Time, said string) bool {
	m, err := d.loadMove(ctx, id)
	if err != nil {
		d.logf("backups: move %s: %v", id, err)
		return false
	}
	since := d.now()
	if m.detail.SwitchedAt != nil {
		since = *m.detail.SwitchedAt
	}
	onA := m.fromName
	if byHand != nil {
		m.detail.ByHand = byHand
		onA += " (ended by hand at " + hhmm(*byHand) + ")"
	} else if said = strings.TrimSpace(said); said != "" {
		onA += ", which said: \"" + strings.TrimSuffix(said, ".") + "\""
	}
	msg := fmt.Sprintf("%s may have writes on both servers since %s: on %s, and on %s. "+
		"It runs on neither until an owner keeps the copy on %s; the copy on %s is kept, not deleted. "+
		"Writes made on the copy not kept since then will be missing from the app.",
		m.app, hhmm(since), onA, m.toName, m.toName, m.fromName)
	raw, _ := json.Marshal(m.detail)
	now := d.now()
	tag, err := d.Pool.Exec(ctx, `update moves set state = $2, detail = $3, error = $4, updated_at = $5 where id = $1 and state = $6
		and not coalesce((detail->>'committed')::boolean, false)`,
		id, moves.StateChoose, raw, msg, now, moves.StateSwitched)
	if err != nil || tag.RowsAffected() == 0 {
		return false
	}
	d.stopLease(id)
	d.moving.Delete(id)
	ws := m.ws
	_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "move.choose",
		TargetKind: "environment", TargetID: m.env.String(), Summary: msg})
	d.sayChoose(ctx, m, msg)
	if m.detail.Armed {
		d.tellChooseOne(ctx, id) // tried again each round until A hears it
	}
	return true
}

// keepCopy keeps the copy on B, in tx, on the move's locked row: A's
// volumes stay as the old copy, as after any move. It says what the
// activity says.
func (d *Deps) keepCopy(ctx context.Context, tx pgx.Tx, m *move) (string, error) {
	now := d.now()
	m.detail.ChosenAt = &now
	m.detail.Kept = "B"
	raw, _ := json.Marshal(m.detail)
	_, err := tx.Exec(ctx, `update moves set state = $2, step = $3, detail = $4, error = '', ended_at = $5, updated_at = $5 where id = $1`,
		m.id, moves.StateDone, MoveStepDone, raw, now)
	return "Kept " + m.app + " on " + m.toName + ". The copy on " + m.fromName + " is kept until you remove it. Writes made on it since " +
		"the switch are not in " + m.app + ".", err
}

// lockMove reads a move of the workspace in tx, its row locked.
func (d *Deps) lockMove(ctx context.Context, tx pgx.Tx, ws, id uuid.UUID) (move, string, error) {
	var state string
	err := tx.QueryRow(ctx, `select state from moves where workspace_id = $1 and id = $2 for update`, ws, id).Scan(&state)
	if errors.Is(err, pgx.ErrNoRows) {
		return move{}, "", ErrNotFound
	}
	if err != nil {
		return move{}, "", err
	}
	m, err := loadMoveIn(ctx, tx, id)
	return m, state, err
}

// sayChoose stops the app on both servers and tells the owners that the
// move waits for their choice; once both pushes went through it is marked
// (chooseSaid), and chooseLeft does it again each round until then
// (#1467 item 4): a crash after the state change, or a failed push, must
// not leave the owners untold, or B serving while it says "on neither".
func (d *Deps) sayChoose(ctx context.Context, m move, msg string) {
	if _, busy := d.saying.LoadOrStore(m.id, true); busy {
		return // being said now; chooseLeft says it again if that fails
	}
	defer d.saying.Delete(m.id)
	// Said already by the run that just let go: a round that read the move
	// before then says nothing again.
	var said bool
	if err := d.Pool.QueryRow(ctx, `select coalesce((detail->>'chooseSaid')::boolean, false) from moves where id = $1`, m.id).Scan(&said); err == nil && said {
		return
	}
	pushed := true // with nothing to push, nothing is left to do again
	// Neither server runs the app now: B's state leaves the environment
	// out, and A's never had it since the switch.
	for _, s := range []uuid.UUID{m.to, m.from} {
		if d.Push == nil {
			break
		}
		if err := d.Push(ctx, s); err != nil {
			pushed = false
			d.logf("backups: move %s: stopping the app while the owner chooses: %v", m.id, err)
		}
	}
	if n, ok := d.Notify.(MoveNotifier); ok {
		n.MoveChoose(ctx, m.ws, m.env, m.app, msg, m.id.String(), m.to, m.toName)
		// A copy kept while the pushes ran cleared the alert before this
		// raise: cleared again, so a finished move never keeps an alert
		// (review of #1554).
		var state string
		if err := d.Pool.QueryRow(ctx, `select state from moves where id = $1`, m.id).Scan(&state); err != nil || state != moves.StateChoose {
			n.MoveChosen(ctx, m.ws, m.env)
			return
		}
	}
	if pushed {
		_, _ = d.Pool.Exec(ctx, `update moves set detail = jsonb_set(detail, '{chooseSaid}', 'true') where id = $1 and state = $2`, m.id, moves.StateChoose)
	}
}

// chooseLeft does sayChoose again for each move that waits for a choice
// and was not fully said (a scheduler round).
func (d *Deps) chooseLeft(ctx context.Context, _ time.Time) error {
	// Not for a removed server, as undoLeft: it would never answer.
	rows, err := d.Pool.Query(ctx, `select m.id, m.error from moves m
		join servers a on a.id = m.from_server and a.removed_at is null
		join servers b on b.id = m.to_server and b.removed_at is null
		where m.state = $1 and not coalesce((m.detail->>'chooseSaid')::boolean, false)`, moves.StateChoose)
	if err != nil {
		return err
	}
	type left struct {
		id  uuid.UUID
		msg string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (left, error) {
		var x left
		return x, r.Scan(&x.id, &x.msg)
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		m, err := d.loadMove(ctx, x.id)
		if err != nil {
			d.logf("backups: move %s: %v", x.id, err)
			continue
		}
		d.sayChoose(ctx, m, x.msg)
	}
	return nil
}
