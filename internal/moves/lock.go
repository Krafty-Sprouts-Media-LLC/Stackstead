// Package moves holds the move of an environment from one server to another
// (#546, docs/superpowers/specs/2026-12-03-move-an-app-design.md). This file
// is the environment lock: while a move is open, other work on the
// environment's parts is refused or waits, so nothing changes the data the
// move copies.
package moves

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Move states. A move is open in the first three.
const (
	StateRunning  = "running"
	StateSwitched = "switched"
	StateChoose   = "choose"
	StateDone     = "done"
	StateFailed   = "failed"
	StatePutBack  = "put_back"
)

// openStates is the SQL list of the states that lock the environment.
const openStates = `('running', 'switched', 'choose')`

// NotMovingSQL is a condition that is true when the environment named by
// envCol (a column such as s.environment_id) has no open move, for queries
// that leave moving environments out.
func NotMovingSQL(envCol string) string {
	return `not exists (select 1 from moves mv where mv.environment_id = ` + envCol + ` and mv.state in ` + openStates + `)`
}

// Lock is an open move, as the words that refuse other work name it.
type Lock struct {
	MoveID uuid.UUID
	EnvID  uuid.UUID
	App    string // the app's name
	To     string // the server it moves to
}

// Say is the lock's words, then what waits: "Shop is moving to B. <rest>".
func (l Lock) Say(rest string) string {
	to := l.To
	if to == "" {
		to = "another server"
	}
	return l.App + " is moving to " + to + ". " + rest
}

const lockCols = `select mv.id, mv.environment_id, p.name, coalesce(sv.name, '')
	from moves mv join environments e on e.id = mv.environment_id join projects p on p.id = e.project_id
	left join servers sv on sv.id = mv.to_server
	where mv.state in ` + openStates

func scanLock(row pgx.Row) (*Lock, error) {
	var l Lock
	if err := row.Scan(&l.MoveID, &l.EnvID, &l.App, &l.To); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &l, nil
}

// OfEnv is the open move of an environment, or nil.
func OfEnv(ctx context.Context, q db.Querier, envID uuid.UUID) (*Lock, error) {
	return scanLock(q.QueryRow(ctx, lockCols+` and mv.environment_id = $1`, envID))
}

// OfServices is the open move of the environment any of the services is in
// (a restore's copies included), or nil.
func OfServices(ctx context.Context, q db.Querier, ids ...uuid.UUID) (*Lock, error) {
	return scanLock(q.QueryRow(ctx, lockCols+` and mv.environment_id in (select environment_id from services where id = any($1)) limit 1`, ids))
}

// Refuse is the refusal of other work on services in a moving environment:
// actions.Invalid with the lock's words and rest ("Restores wait until the
// move ends."), or nil when none of them is moving.
func Refuse(ctx context.Context, q db.Querier, rest string, ids ...uuid.UUID) error {
	l, err := OfServices(ctx, q, ids...)
	if err != nil || l == nil {
		return err
	}
	return actions.Invalid(l.Say(rest))
}
