// Telling servers that parts were deleted (#2504). Deleting an app's or a
// part's rows alone left it running and answering visitors until something
// else changed on its server.
package projects

import (
	"context"
	"sync"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
)

// ServerChanged sends a server what it should run now.
type ServerChanged func(ctx context.Context, server uuid.UUID)

// changed holds each registry's ServerChanged. It is per registry, so one
// without an engine (most tests) only moves the revision.
var changed sync.Map // *actions.Registry -> ServerChanged

// OnServersChanged sets reg's deletes to run fn, once saved, for each server
// a deleted part was on.
func OnServersChanged(reg *actions.Registry, fn ServerChanged) { changed.Store(reg, fn) }

// PartsLeft moves the servers' revisions on in the delete's own transaction,
// as its last write, and returns what tells them once it is saved. With the
// revision saved, a server that is away then, or a control server that stops
// right after, still catches up: its helper's next report is behind.
func PartsLeft(ctx context.Context, tx pgx.Tx, reg *actions.Registry, servers []uuid.UUID) (func(), error) {
	if len(servers) == 0 {
		return nil, nil
	}
	if _, err := tx.Exec(ctx, `update servers set desired_revision = desired_revision + 1 where id in (
			select id from servers where id = any($1) order by id for update)`, servers); err != nil {
		return nil, err
	}
	fn, ok := changed.Load(reg)
	if !ok {
		return nil, nil
	}
	return func() {
		for _, id := range servers {
			fn.(ServerChanged)(context.Background(), id)
		}
	}, nil
}
