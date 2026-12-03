package domains

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// registerAddBack adds dns.add_back (#1249): the one action an address
// offers once the owner removed its DNS record at Cloudflare and Stackstead
// stopped managing it. Stackstead manages the record again and makes it, as
// it was (proxied or not), at the server's address now. Only a record of the
// caller's workspace that the owner removed can be added back.
func registerAddBack(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "dns.add_back", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		// Under the sync lock, like every DNS record change, so no sync
		// reads the row half way.
		Before: d.syncLockBefore,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Host string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			host := strings.ToLower(strings.TrimSpace(in.Host))
			if d.Certs == nil {
				return actions.Result{}, actions.Invalid("DNS records are made only with the Cloudflare connector (Settings, Integrations).")
			}
			// Managed again, as a record not made yet: the next sync makes
			// it, which it does at once below.
			var kind string
			var proxied *bool
			err := tx.QueryRow(ctx, `select kind, proxied from dns_records where host = $1 and workspace_id = $2 and state = 'removed' for update`,
				host, c.WorkspaceID).Scan(&kind, &proxied)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, actions.Invalid("Stackstead has no DNS record for " + host + " that was removed at Cloudflare.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			if kind == recordDomain && proxied == nil {
				// Made unproxied, it could expose the server's address.
				return actions.Result{}, actions.Invalid("Stackstead does not know whether the DNS record for " + host + " was proxied through Cloudflare, so it cannot add it back. Remove the address and add it again, choosing whether it is proxied.")
			}
			// Its last address stays, so a record still there is found.
			if _, err := tx.Exec(ctx, `update dns_records set state = 'ours', detail = '', made = false, failures = 0, updated_at = now()
				where host = $1 and workspace_id = $2`, host, c.WorkspaceID); err != nil {
				return actions.Result{}, err
			}
			e := activity.Entry{Summary: "Stackstead manages the DNS record for " + host + " again, and makes it in Cloudflare."}
			if kind == recordDomain {
				var id uuid.UUID
				if tx.QueryRow(ctx, `select id from domains where host = $1 and workspace_id = $2`, host, c.WorkspaceID).Scan(&id) == nil {
					e.TargetKind, e.TargetID = "domain", id.String()
				}
			}
			certs := d.Certs
			return actions.Result{
				Output:      map[string]any{"ok": true},
				Activity:    e,
				AfterCommit: certs.syncSoon,
			}, nil
		},
	})
}
