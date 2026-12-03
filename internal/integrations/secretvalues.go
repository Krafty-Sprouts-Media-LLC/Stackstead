// Every connection's secret, opened, for masking the control server's own log (#1259).
package integrations

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is every connection's secret (Cloudflare tokens, registry
// passwords), in the forms a log may show it.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select id, secret_sealed, false from integrations`, func(id uuid.UUID, _ bool) string { return AAD(id) })
}
