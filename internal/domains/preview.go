// A pull request's preview answers only at its Stackstead address, only
// over HTTPS, behind the app's preview password (always for an outside
// pull request), and never to search engines (#1306 step 4d, decision 0019
// "The address").
package domains

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// PreviewUser is the user name a preview's address asks for.
const PreviewUser = "preview"

// previewAccess says whether env is a preview copy and, if so, the password
// its addresses ask for. serve is false when a password is needed and none
// was made: the preview then has no route at all, rather than an open one.
func previewAccess(ctx context.Context, q db.Querier, env uuid.UUID) (preview, serve bool, auth *proto.BasicAuth, err error) {
	var asks bool
	var hash string
	err = q.QueryRow(ctx, `select e.pull_request is not null,
			coalesce(r.password, true) or coalesce((select p.copy_outside or p.outside from previews p where p.environment_id = e.id), true),
			coalesce(r.password_hash, '')
		from environments e left join preview_rules r on r.project_id = e.project_id and r.workspace_id = e.workspace_id
		where e.id = $1`, env).Scan(&preview, &asks, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil, nil
	}
	if err != nil || !preview {
		return preview, false, nil, err
	}
	if !asks {
		return true, true, nil, nil
	}
	if hash == "" {
		return true, false, nil, nil
	}
	return true, true, &proto.BasicAuth{Username: PreviewUser, PasswordHash: hash}, nil
}

// previewRoutes is a preview part's one route: its Stackstead address,
// HTTPS only, behind the preview password when the rules or an outside
// pull request ask for one, and marked noindex. A preview has no own
// domains and no kept addresses (decision 0019: "No own domains").
func previewRoutes(service uuid.UUID, host string, up []string, serve bool, auth *proto.BasicAuth) []proto.Route {
	if !serve || host == "" {
		return nil
	}
	return []proto.Route{{ServiceID: service.String(), Hosts: []string{host}, Upstreams: up, ForceHTTPS: true, BasicAuth: auth, NoIndex: true}}
}
