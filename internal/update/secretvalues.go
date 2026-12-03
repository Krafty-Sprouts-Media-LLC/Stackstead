// The release source's key, opened, for masking the control server's own log (#1259).
package update

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is the key the control server reads releases with, in the
// forms a log may show it.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select '00000000-0000-0000-0000-000000000000'::uuid, release_key_sealed, false from instance where release_key_sealed is not null`,
		func(uuid.UUID, bool) string { return releaseKeyAAD })
}
