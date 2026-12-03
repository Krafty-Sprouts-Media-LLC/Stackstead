// Every API token's webhook secret, opened, for masking the control server's
// own log (#1259).
package tokens

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is every API token's webhook secret, in the forms a log may show it.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select id, webhook_secret_sealed, false from api_tokens where webhook_secret_sealed is not null`,
		func(id uuid.UUID, _ bool) string { return secretAAD(id) })
}
