// Every alert channel's and mail service's secret, opened, for masking the
// control server's own log (#1259).
package notify

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is every alert channel's secret (a Telegram bot token, an
// email password) and every mail service's passwords (its own and the apps'
// login), in the forms a log may show them.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	out, err := secrets.OpenRows(ctx, q, box, `select id, secret_sealed, false from notification_channels where secret_sealed is not null`,
		func(id uuid.UUID, _ bool) string { return channelAAD(id) })
	if err != nil {
		return nil, err
	}
	mail, err := secrets.OpenRows(ctx, q, box, `select id, secret_sealed, legacy_aad from notification_mail where secret_sealed is not null`,
		func(id uuid.UUID, legacy bool) string { return (&Mail{ID: id, legacyAAD: legacy}).aad() })
	if err != nil {
		return nil, err
	}
	apps, err := secrets.OpenRows(ctx, q, box, `select id, apps_secret_sealed, false from notification_mail where apps_secret_sealed is not null`,
		func(id uuid.UUID, _ bool) string { return appsAAD(id) })
	return append(append(out, mail...), apps...), err
}
