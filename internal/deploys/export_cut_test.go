package deploys

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// BuildDesired is what a server would be told to run, for a test.
func (e *Engine) BuildDesired(ctx context.Context, q db.Querier, server uuid.UUID) (proto.Desired, error) {
	return e.buildDesired(ctx, q, server, 1, nil)
}
