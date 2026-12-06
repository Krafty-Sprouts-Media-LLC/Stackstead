// #1306 step 4c-2b: a preview whose copy is made deploys the commit it is
// at (build_sha), and its state follows that deploy: making → building →
// running, or failed with the deploy's reason. Only this engine deploys a
// preview (deploys.Engine.DeployPreview); the database refuses any other
// deploy of a preview copy, and any commit but build_sha.
package previews

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
)

// The states a copy's deploy moves a preview through.
const (
	StateBuilding = "building" // its commit is deploying
	StateRunning  = "running"  // its commit is deployed
	StateFailed   = "failed"   // the copy could not be made, or its deploy failed
)

// deploy starts the deploy of a preview whose copy is made, at build_sha:
// an inside pull request's head, or the commit an owner or admin allowed
// for an outside one, if that approval is still live.
func (e *Engine) deploy(ctx context.Context, id uuid.UUID) error {
	if e.Deploy == nil {
		return nil
	}
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, err := lockRow(ctx, tx, id)
	if err != nil || p.state != StateMaking || !p.hasCopy {
		return err
	}
	var env uuid.UUID
	var sha string
	if err := tx.QueryRow(ctx, `select environment_id, build_sha from previews where id = $1`, id).Scan(&env, &sha); err != nil {
		return err
	}
	switch {
	case p.outside && (p.approvedSHA != sha || !e.approved(p)):
		// An outside commit deploys only while an approval of exactly it
		// is live: one that lapsed, or a newer head, asks again.
		if err := askAgain(ctx, tx, id, e.now()); err != nil {
			return err
		}
		return tx.Commit(ctx)
	case !p.outside && sha != p.headSHA:
		return nil // a newer head is on its way through make
	}
	dep, err := e.Deploy(ctx, p.ws, env, sha)
	if err != nil {
		reason := ""
		switch inv := (*actions.InvalidError)(nil); {
		case errors.Is(err, deploys.ErrPreviewServer):
			reason = "This server can't run previews: its helper needs updating, or its firewall can't close previews off. Nothing was deployed."
		case errors.As(err, &inv):
			reason = "Could not deploy commit " + short(sha) + ": " + inv.Error()
		default:
			return err // tried again on the next round
		}
		if _, err := tx.Exec(ctx, `update previews set state = $2, reason = $3, updated_at = now() where id = $1`, id, StateFailed, reason); err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if _, err := tx.Exec(ctx, `update previews set state = $2, reason = '', deployment_id = $3, updated_at = now() where id = $1`, id, StateBuilding, dep); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// follow moves a building preview to running or failed once its deploy
// ends.
func (e *Engine) follow(ctx context.Context, id uuid.UUID) error {
	tx, err := e.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	p, err := lockRow(ctx, tx, id)
	if err != nil || p.state != StateBuilding {
		return err
	}
	var status, why string
	err = tx.QueryRow(ctx, `select d.status, coalesce(d.reason, '') from previews p join deployments d on d.id = p.deployment_id where p.id = $1`, id).Scan(&status, &why)
	if errors.Is(err, pgx.ErrNoRows) {
		// Its deployment is gone: deploy again.
		_, err = tx.Exec(ctx, `update previews set state = $2, deployment_id = null, updated_at = now() where id = $1`, id, StateMaking)
		if err != nil {
			return err
		}
		return tx.Commit(ctx)
	}
	if err != nil {
		return err
	}
	state, reason := "", ""
	switch deploys.Status(status) {
	case deploys.StatusSucceeded:
		state = StateRunning
	case deploys.StatusFailed:
		state, reason = StateFailed, "The deploy failed. It is tried again on the next push."
		if why != "" {
			reason = "The deploy failed: " + why + " It is tried again on the next push."
		}
	case deploys.StatusCancelled:
		state, reason = StateFailed, "The deploy was cancelled. It is tried again on the next push."
	default:
		return nil
	}
	if _, err := tx.Exec(ctx, `update previews set state = $2, reason = $3, updated_at = now() where id = $1`, id, state, reason); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
