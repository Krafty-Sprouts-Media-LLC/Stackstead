// Signed deploy webhooks (#111). A deploy token may have a webhook secret:
// GitHub signs each delivery with it (X-Hub-Signature-256, an HMAC-SHA256 of
// the body), GitLab sends it as X-Gitlab-Token. Either way no token travels
// in the webhook's address, where proxies and providers log it. The secret
// is kept sealed with the master key (an HMAC needs the secret itself, not a
// hash of it), is shown once, and works only while its token does: revoking
// or expiring the token ends it, and making a new one replaces it.
package tokens

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// secretAAD ties a sealed webhook secret to its token, so it cannot be moved
// to another one.
func secretAAD(id uuid.UUID) string { return "api_tokens.webhook_secret:" + id.String() }

// NewWebhookSecret returns a fresh webhook secret: whsec_ and 32 random bytes.
// It is not a token (Looks is false), so it never signs anyone in.
func NewWebhookSecret() string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	return "whsec_" + strings.ToLower(b32.EncodeToString(b))
}

// Sender says which form a signed webhook came in.
type Sender int

// The signed forms.
const (
	// GitHub: X-Hub-Signature-256 is "sha256=" and the hex HMAC-SHA256 of
	// the raw body, keyed with the secret.
	GitHub Sender = iota
	// GitLab: X-Gitlab-Token is the secret itself.
	GitLab
)

// ByWebhookSecret finds the deploy token for target whose webhook secret
// proves the delivery: proof is X-Hub-Signature-256 for GitHub (over body),
// or X-Gitlab-Token for GitLab. Every comparison takes the same time
// whatever the bytes (hmac.Equal, subtle.ConstantTimeCompare over digests).
// Only a token that works now counts: not revoked, not expired. ErrInvalid
// covers every refusal (no such target, no secret, wrong proof), so a
// sender learns nothing from it.
func ByWebhookSecret(ctx context.Context, q db.Querier, box *secrets.Box, target uuid.UUID, from Sender, proof string, body []byte) (Token, error) {
	var want []byte
	if from == GitHub {
		hexSig, ok := strings.CutPrefix(proof, "sha256=")
		if !ok {
			return Token{}, ErrInvalid
		}
		sig, err := hex.DecodeString(hexSig)
		if err != nil || len(sig) != sha256.Size {
			return Token{}, ErrInvalid
		}
		want = sig
	} else {
		if proof == "" {
			return Token{}, ErrInvalid
		}
		d := sha256.Sum256([]byte(proof))
		want = d[:]
	}
	// No workspace filter: the delivery is signed out and names only its
	// target, whose id is unique across workspaces; everything after this
	// is scoped to the token's own workspace.
	rows, err := q.Query(ctx, `select `+cols+`, webhook_secret_sealed from api_tokens
		where target_id = $1 and scope = $2 and webhook_secret_sealed is not null
		  and revoked_at is null and (expires_at is null or expires_at > now())`, target, ScopeDeploy)
	if err != nil {
		return Token{}, err
	}
	type cand struct {
		t      Token
		sealed []byte
	}
	var list []cand
	for rows.Next() {
		var c cand
		t := &c.t
		if err := rows.Scan(&t.ID, &t.WorkspaceID, &t.UserID, &t.Name, &t.Scope, &t.TargetID, &t.ExpiresAt, &t.LastUsedAt, &t.CreatedAt,
			&t.AllProjects, &t.ProjectIDs, &t.Logs, &t.HasWebhookSecret, &t.AddressUsedAt, &c.sealed); err != nil {
			rows.Close()
			return Token{}, err
		}
		list = append(list, c)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return Token{}, err
	}
	found := -1
	for i, c := range list {
		secret, err := box.Open(c.sealed, secretAAD(c.t.ID))
		if err != nil {
			continue
		}
		var got []byte
		if from == GitHub {
			m := hmac.New(sha256.New, secret)
			m.Write(body)
			got = m.Sum(nil)
		} else {
			d := sha256.Sum256(secret)
			got = d[:]
		}
		// Every candidate is checked, so the time taken does not say which.
		if subtle.ConstantTimeCompare(got, want) == 1 && found < 0 {
			found = i
		}
	}
	if found < 0 {
		return Token{}, ErrInvalid
	}
	t := list[found].t
	_, _ = q.Exec(ctx, `update api_tokens set last_used_at = now() where id = $1 and (last_used_at is null or last_used_at < now() - interval '1 minute')`, t.ID)
	return t, nil
}

// HasWebhookSecret says whether target has a live deploy token with a
// webhook secret, the same tokens ByWebhookSecret tries: without one, a
// signed delivery cannot be checked, so it is refused before its body is
// read (#1247).
func HasWebhookSecret(ctx context.Context, q db.Querier, target uuid.UUID) (bool, error) {
	var ok bool
	err := q.QueryRow(ctx, `select exists (select 1 from api_tokens
		where target_id = $1 and scope = $2 and webhook_secret_sealed is not null
		  and revoked_at is null and (expires_at is null or expires_at > now()))`, target, ScopeDeploy).Scan(&ok)
	return ok, err
}

// MarkAddressUsed records that t came in a webhook address (?t=), the old
// form, so the dashboard can say which webhooks still need switching (at
// most once a minute).
func MarkAddressUsed(ctx context.Context, q db.Querier, id uuid.UUID) {
	_, _ = q.Exec(ctx, `update api_tokens set address_used_at = now() where id = $1 and (address_used_at is null or address_used_at < now() - interval '1 minute')`, id)
}

// RegisterWebhookActions adds token.webhook_secret, which needs the master
// key to seal the secret.
func RegisterWebhookActions(reg *actions.Registry, box *secrets.Box) {
	reg.Register(actions.Definition{
		Name: "token.webhook_secret", Risk: actions.RiskNeverAI, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			t, err := mine(ctx, tx, c, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			// It hands out a secret that deploys, so only the token's owner
			// may make it, as for rotating (#88).
			if t.UserID != c.Actor.UserID {
				return actions.Result{}, projects.ErrNotFound
			}
			if t.Scope != ScopeDeploy {
				return actions.Result{}, actions.Invalid("Only a deploy token has a webhook secret: it can deploy its own target and nothing else.")
			}
			secret := NewWebhookSecret()
			sealed, err := box.Seal([]byte(secret), secretAAD(t.ID))
			if err != nil {
				return actions.Result{}, err
			}
			if _, err := tx.Exec(ctx, `update api_tokens set webhook_secret_sealed = $3 where workspace_id = $1 and id = $2`, c.WorkspaceID, t.ID, sealed); err != nil {
				return actions.Result{}, err
			}
			summary := "Made a webhook secret for deploy token " + t.Name + "."
			if t.HasWebhookSecret {
				summary = "Made a new webhook secret for deploy token " + t.Name + ". The old one stopped working."
			}
			return actions.Result{Output: map[string]any{"id": t.ID, "secret": secret},
				Activity: activity.Entry{Summary: summary, TargetKind: "token", TargetID: t.ID.String()}}, nil
		},
	})
}
