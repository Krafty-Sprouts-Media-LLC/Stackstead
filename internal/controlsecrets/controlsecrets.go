// Package controlsecrets lists every kind of secret the control server keeps
// sealed with its master key, beside the apps' variables: masking its own log
// opens them all (#1259), and a rehearsal of a rebuild proves each opens with
// the restored key (#1307). A new kind of sealed secret is added here.
package controlsecrets

import (
	"context"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tokens"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// Opener opens every secret of one kind, in the forms a log may show it.
type Opener func(context.Context, secrets.Querier, *secrets.Box) ([]string, error)

// Openers are every kind: backup storages' keys and the platform backup key,
// connections' tokens, alert channels' and mail services' secrets, the
// release source's key, the CA key, the GitHub app's keys, moves' keys and
// copied databases' passwords, API tokens' webhook secrets, assistant keys,
// database users' passwords, DNS-01 certificates' keys and people's two-step
// secrets.
var Openers = []Opener{
	backups.SecretValues, integrations.SecretValues, notify.SecretValues, update.SecretValues, pki.SecretValues,
	github.SecretValues, importer.SecretValues, tokens.SecretValues, assistant.SecretValues, databases.SecretValues,
	domains.SecretValues, auth.SecretValues,
}

// Counted are sealed values that are no secret a log could show, so they
// are never masked, but a rebuild needs them: a rehearsal opens them too.
var Counted = []func(context.Context, secrets.Querier, *secrets.Box) error{backups.OpenPlans, domains.OpenCerts}

// All opens every one.
func All(ctx context.Context, q secrets.Querier, box *secrets.Box) ([]string, error) {
	var out []string
	for _, of := range Openers {
		v, err := of(ctx, q, box)
		if err != nil {
			return nil, err
		}
		out = append(out, v...)
	}
	return out, nil
}
