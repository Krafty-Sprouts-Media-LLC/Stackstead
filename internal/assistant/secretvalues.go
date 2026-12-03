// Every workspace's assistant key, opened, for masking the control server's
// own log (#1259).
package assistant

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is every workspace's assistant API key, in the forms a log may show it.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select id, assistant_key_sealed, false from workspaces where assistant_key_sealed is not null`,
		func(id uuid.UUID, _ bool) string { return keyAAD(id) })
}
