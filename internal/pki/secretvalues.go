// The certificate authority's private key, opened, for masking the control
// server's own log (#1259).
package pki

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is the private key the control server signs helpers'
// certificates with, in the forms a log may show it.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select '00000000-0000-0000-0000-000000000000'::uuid, ca_key_sealed, false from instance where ca_key_sealed is not null`,
		func(uuid.UUID, bool) string { return caKeyAAD })
}
