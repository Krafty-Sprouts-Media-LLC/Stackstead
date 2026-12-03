// The GitHub app's keys, opened, for masking the control server's own log (#1259).
package github

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is the connected GitHub app's private key, webhook secret and
// client secret, in the forms a log may show them.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	return secrets.OpenRows(ctx, q, box, `select id, private_key, false from github_apps
		union all select id, webhook_secret, false from github_apps
		union all select id, client_secret, false from github_apps`, func(id uuid.UUID, _ bool) string { return aad(id) })
}
