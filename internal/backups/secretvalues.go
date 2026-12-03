// Every backup storage's secret key and the platform backup key, opened, for
// masking the control server's own log (#1259).
package backups

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"

	"github.com/google/uuid"
)

// SecretValues is every backup storage's secret key (R2 and other S3) and
// the platform backup key, in the forms a log may show them.
func SecretValues(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	out, err := secrets.OpenRows(ctx, q, box, `select id, secret_sealed, false from backup_storages`, func(id uuid.UUID, _ bool) string { return storageAAD(id) })
	if err != nil {
		return nil, err
	}
	key, err := secrets.OpenRows(ctx, q, box, `select '00000000-0000-0000-0000-000000000000'::uuid, key_sealed, false from instance_backup where key_sealed is not null`,
		func(uuid.UUID, bool) string { return platformAAD })
	return append(out, key...), err
}

// OpenPlans opens every deleted app's sealed plan, only to count each into
// the context's secrets.Tally (#1307): a plan is what restoring a deleted
// app needs, though it is no secret a log could show.
func OpenPlans(ctx context.Context, q secrets.Querier, box *secrets.Box) error {
	_, err := secrets.OpenRows(ctx, q, box, `select id, plan_sealed, false from deleted_apps where plan_sealed is not null`,
		func(id uuid.UUID, _ bool) string { return planAAD(id) })
	return err
}
