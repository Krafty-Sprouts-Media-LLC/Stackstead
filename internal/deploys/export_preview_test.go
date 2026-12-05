package deploys

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// BuildPushFor is where a build of env's would also be pushed, for a test.
func BuildPushFor(ctx context.Context, e *Engine, ws, env uuid.UUID, image string) (*proto.RegistryPush, error) {
	return e.buildPush(ctx, ws, env, image)
}

// PreviewBuildOf is how env's builds run, for a test.
func PreviewBuildOf(ctx context.Context, e *Engine, env, server uuid.UUID) (preview, noCache bool, err error) {
	return e.previewBuild(ctx, env, server)
}
