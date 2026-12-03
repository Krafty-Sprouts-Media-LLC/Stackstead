// Every database user's password, opened, for masking the control server's
// own log (#1259).
package databases

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is every database user's password Stackstead made for an
// app, in the forms a log may show it.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select id, password_sealed, false from database_users`,
		func(id uuid.UUID, _ bool) string { return userAAD(id) })
}
