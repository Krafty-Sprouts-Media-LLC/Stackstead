package backups

// After the switch (#546, the design's "move end" rule): when someone ran
// "move end" on A, A may have taken writes while B did too, and which ones
// matter can't be known for every app. Nothing puts back by itself: both
// servers stop running the app, and an owner chooses which copy to keep
// (Keep A or Keep B). The other copy is kept, as the old copy is after any
// move, until an owner removes it.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// hhmm is how the move's words give a time.
func hhmm(t time.Time) string { return t.UTC().Format("15:04 UTC") }

// MoveNotifier hears when a move waits for an owner to choose which copy
// to keep, and when one was chosen (internal/alerts).
type MoveNotifier interface {
	MoveChoose(ctx context.Context, ws, env uuid.UUID, app, words, moveID string)
	MoveChosen(ctx context.Context, ws, env uuid.UUID)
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
		"Choose which copy to keep; the other is kept, not deleted.", m.app, hhmm(since), onA, m.toName)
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
	// Neither server runs the app now: B's state leaves the environment
	// out, and A's never had it since the switch.
	for _, s := range []uuid.UUID{m.to, m.from} {
		if d.Push != nil {
			if err := d.Push(ctx, s); err != nil {
				d.logf("backups: move %s: stopping the app while the owner chooses: %v", id, err)
			}
		}
	}
	ws := m.ws
	_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "move.choose",
		TargetKind: "environment", TargetID: m.env.String(), Summary: msg})
	if n, ok := d.Notify.(MoveNotifier); ok {
		n.MoveChoose(ctx, m.ws, m.env, m.app, msg, id.String())
	}
	return true
}

// keepCopy is Keep A or Keep B, in tx, on the move's locked row: it says
// what the activity says.
func (d *Deps) keepCopy(ctx context.Context, tx pgx.Tx, m *move, keepA bool) (string, error) {
	now := d.now()
	m.detail.ChosenAt = &now
	if !keepA {
		// B's copy stands; A's volumes stay the old copy, as after any move.
		m.detail.Kept = "B"
		raw, _ := json.Marshal(m.detail)
		_, err := tx.Exec(ctx, `update moves set state = $2, step = $3, detail = $4, error = '', ended_at = $5, updated_at = $5 where id = $1`,
			m.id, moves.StateDone, MoveStepDone, raw, now)
		return "Kept " + m.app + " on " + m.toName + ". The copy on " + m.fromName + " is kept until you remove it.", err
	}
	// Keep A: the environment and its parts' settings name A's volumes
	// again; a database sends its changes on a new timeline, so
	// point-in-time history after the choice never mixes with B's.
	back := map[string]string{}
	for a, b := range m.detail.Renames {
		back[b] = a
	}
	if _, err := tx.Exec(ctx, `update environments set server_id = $2 where id = $1`, m.env, m.from); err != nil {
		return "", err
	}
	rows, err := tx.Query(ctx, `select id, settings, live_settings from services where environment_id = $1 and restore_of is null order by id`, m.env)
	if err != nil {
		return "", err
	}
	type svc struct {
		id       uuid.UUID
		st, live []byte
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (svc, error) {
		var s svc
		return s, r.Scan(&s.id, &s.st, &s.live)
	})
	if err != nil {
		return "", err
	}
	for _, s := range list {
		timeline := databases.NewTimeline()
		st, err := keepASettings(s.st, m.env, back, m.detail.Adopted, timeline)
		if err != nil {
			return "", err
		}
		live := s.live
		if live != nil {
			if live, err = keepASettings(s.live, m.env, back, m.detail.Adopted, timeline); err != nil {
				return "", err
			}
		}
		if _, err := tx.Exec(ctx, `update services set settings = $2, live_settings = $3 where id = $1`, s.id, st, live); err != nil {
			return "", err
		}
		ds, err := deploys.RunningOf(ctx, tx, d.Box, s.id)
		if err != nil {
			return "", err
		}
		if ds == nil {
			continue
		}
		for i, v := range ds.Volumes {
			if a, ok := back[v.Volume]; ok {
				ds.Volumes[i].Volume, ds.Volumes[i].Adopted = a, slices.Contains(m.detail.Adopted, a)
			}
		}
		if old, now := timelineOf(s.live), timelineOf(live); old != "" && now != old && slices.Equal(ds.Command, databases.ArchiveCommand(old)) {
			ds.Command = databases.ArchiveCommand(now)
		}
		if err := deploys.SaveRunning(ctx, tx, d.Box, m.ws, s.id, *ds); err != nil {
			return "", err
		}
	}
	// B's volumes are the copy kept now, and A no longer forwards.
	to := m.to
	m.detail.Kept = "A"
	m.detail.OldOn, m.detail.OldSince = &to, &now
	m.detail.OldVolumes = slices.Sorted(maps.Keys(back))
	m.detail.OldBytes, m.detail.OldMeasured = 0, nil
	m.detail.ForwardUntil, m.detail.ForwardEnded = &now, true
	raw, _ := json.Marshal(m.detail)
	waiting := ""
	if m.detail.Armed && !m.detail.Undone {
		// Its database runs again first; then A gives the writes back.
		waiting = m.app + " can write on " + m.fromName + " once " + m.fromName + " gives the writes back; Stackstead asks until it does."
	}
	if _, err := tx.Exec(ctx, `update moves set state = $2, step = $3, detail = $4, error = $6, ended_at = $5, updated_at = $5 where id = $1`,
		m.id, moves.StateDone, MoveStepDone, raw, now, waiting); err != nil {
		return "", err
	}
	return "Kept " + m.app + " on " + m.fromName + ". The copy on " + m.toName + " is kept until you remove it. " +
		"Jobs your workers took on " + m.toName + " since the switch may run again on " + m.fromName + ".", nil
}

// keepASettings is a part's settings named back to A's volumes, with a new
// timeline for a database that sends its changes.
func keepASettings(raw []byte, env uuid.UUID, back map[string]string, adopted []string, timeline string) ([]byte, error) {
	var st map[string]any
	if err := json.Unmarshal(raw, &st); err != nil {
		return nil, err
	}
	vols, _ := st["volumes"].([]any)
	for _, v := range vols {
		mv, ok := v.(map[string]any)
		if !ok {
			continue
		}
		name, _ := mv["name"].(string)
		was, _ := mv["adopted"].(bool)
		a, ok := back[deploys.PartVolume(env, services.Volume{Name: name, Adopted: was})]
		if !ok {
			continue
		}
		if slices.Contains(adopted, a) {
			mv["name"], mv["adopted"] = a, true
		} else {
			mv["name"] = strings.TrimPrefix(a, deploys.VolumeName(env, ""))
			delete(mv, "adopted")
		}
	}
	out, err := json.Marshal(st)
	if err != nil {
		return nil, err
	}
	out, _, err = databases.NewTimelineIn(out, timeline)
	return out, err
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
