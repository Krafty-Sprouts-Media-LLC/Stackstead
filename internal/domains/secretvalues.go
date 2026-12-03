// Every DNS-01 certificate's private key, opened, for masking the control
// server's own log (#1273 review).
package domains

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// SecretValues is every certificate's private key, in the forms a log may
// show it.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRowsKeyed(ctx, q, box, `select id, key_sealed, 'key' from certificates where key_sealed is not null`, certAAD)
}
