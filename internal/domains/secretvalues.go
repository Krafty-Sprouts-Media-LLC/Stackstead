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

// OpenCerts opens every certificate's sealed chain, only to count each into
// the context's secrets.Tally (#1307); a chain is public, never masked.
func OpenCerts(ctx context.Context, q secrets.Querier, box *secrets.Box) error {
	_, err := secrets.OpenRowsKeyed(ctx, q, box, `select id, cert_sealed, 'cert' from certificates where cert_sealed is not null`, certAAD)
	return err
}
