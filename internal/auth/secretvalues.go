// Every person's two-step sign-in secret, opened, for masking the control
// server's own log (#1273 review).
package auth

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is every person's TOTP secret, in the forms a log may show it.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select id, totp_secret_sealed, false from users where totp_secret_sealed is not null`,
		func(id uuid.UUID, _ bool) string { return aad(id) })
}
