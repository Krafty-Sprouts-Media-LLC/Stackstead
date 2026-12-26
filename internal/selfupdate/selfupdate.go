// Package selfupdate gives an app that updates itself (Teme from its own
// admin, for example) a deploy token of its own (#2473), so nobody makes one
// and pastes it in. One part of the app asks for it in its settings
// (services.SelfUpdate) and gets it in a variable at each deploy; the token
// deploys that part's app and nothing else.
//
// The token is not kept: it is worked out from the control server's master
// key, the part and a random key in the part's settings. So it ends with the
// setting, or with the part; a copy of the environment has one of its own;
// and switching it off and on again makes a new one. It belongs to no
// person, so it does not stop when someone leaves.
package selfupdate

import (
	"context"
	"crypto/hmac"
	"encoding/base32"
	"errors"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// prefix is a deploy token's (tokens.New) with a mark of its own, which
// base32 never holds, so the two are never taken for each other.
const prefix = "ss_d_0"

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// ErrInvalid means the token is not one an app has now.
var ErrInvalid = errors.New("this app's own deploy token is not valid: it may have been switched off")

// Token is the token of part service while its settings hold key.
func Token(box *secrets.Box, service uuid.UUID, key string) string {
	sum := box.Derive("selfupdate:" + service.String() + ":" + key)
	return prefix + strings.ToLower(b32.EncodeToString(append(service[:], sum...)))
}

// Looks reports whether raw has the shape of an app's own token.
func Looks(raw string) bool { return strings.HasPrefix(raw, prefix) }

// Holder is the part a token belongs to and what the token deploys.
type Holder struct {
	Service     uuid.UUID
	WorkspaceID uuid.UUID
	Name        string
	// Target is the part's deploy group now, or the part itself in none.
	Target uuid.UUID
}

// Lookup finds the part raw belongs to. The setting as it is now decides, not
// the one deployed: switching it off ends the token at once. A pull
// request's preview never has one.
func Lookup(ctx context.Context, q db.Querier, box *secrets.Box, raw string) (Holder, error) {
	if !Looks(raw) {
		return Holder{}, ErrInvalid
	}
	b, err := b32.DecodeString(strings.ToUpper(raw[len(prefix):]))
	if err != nil || len(b) <= 16 {
		return Holder{}, ErrInvalid
	}
	h := Holder{Service: uuid.UUID(b[:16])}
	var key string
	err = q.QueryRow(ctx, `select s.workspace_id, s.name, coalesce(s.group_id, s.id), s.settings->'selfUpdate'->>'key'
		from services s join environments e on e.id = s.environment_id
		where s.id = $1 and coalesce(s.settings->'selfUpdate'->>'key', '') <> '' and e.pull_request is null`, h.Service).
		Scan(&h.WorkspaceID, &h.Name, &h.Target, &key)
	if errors.Is(err, pgx.ErrNoRows) {
		return Holder{}, ErrInvalid
	}
	if err != nil {
		return Holder{}, err
	}
	if !hmac.Equal([]byte(raw), []byte(Token(box, h.Service, key))) {
		return Holder{}, ErrInvalid
	}
	return h, nil
}

// Values are the tokens an environment's parts have, next and live, for
// hiding them in what the parts print.
func Values(ctx context.Context, q db.Querier, box *secrets.Box, env uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `select id, k from services, unnest(array[settings->'selfUpdate'->>'key', live_settings->'selfUpdate'->>'key']) k
		where environment_id = $1 and coalesce(k, '') <> ''`, env)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id uuid.UUID
		var key string
		if err := rows.Scan(&id, &key); err != nil {
			return nil, err
		}
		out = append(out, Token(box, id, key))
	}
	return out, rows.Err()
}
