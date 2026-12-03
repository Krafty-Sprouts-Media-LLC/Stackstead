// Every move's Dokploy API key and SSH key, opened, for masking the control
// server's own log (#1259).
package importer

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is every move's API key (flag false) and SSH private key
// (flag true), in the forms a log may show them.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select id, api_key_sealed, false from import_moves where api_key_sealed is not null
		union all select id, ssh_private_sealed, true from import_moves where ssh_private_sealed is not null`,
		func(id uuid.UUID, ssh bool) string {
			if ssh {
				return keyAAD(id)
			}
			return apiAAD(id)
		})
}
