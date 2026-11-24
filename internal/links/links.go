// Package links turns a dashboard link written with ids into the address the
// dashboard uses, with names (issue 453): /w/<workspace id>/... becomes
// /<workspace short name>/..., /projects/<id> becomes /apps/<app short name>,
// and /servers/<id> becomes /servers/<server name>. Code that makes a link
// (alerts, search) writes ids, which never change meaning; Named runs where
// the link is stored or sent. A link it cannot name is returned as it is.
package links

import (
	"context"
	"net/url"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

var (
	wsPrefix = regexp.MustCompile(`^/w/([0-9a-fA-F-]{36})(/.*)?$`)
	project  = regexp.MustCompile(`^/projects/([0-9a-fA-F-]{36})`)
	server   = regexp.MustCompile(`^/servers/([0-9a-fA-F-]{36})`)
)

// Named returns link with names in place of ids, or link itself when it is
// not a dashboard link written with ids, or the names cannot be read.
func Named(ctx context.Context, q db.Querier, link string) string {
	m := wsPrefix.FindStringSubmatch(link)
	if m == nil {
		return link
	}
	ws, err := uuid.Parse(m[1])
	if err != nil {
		return link
	}
	var slug string
	if err := q.QueryRow(ctx, `select slug from workspaces where id = $1`, ws).Scan(&slug); err != nil {
		return link
	}
	rest := m[2]
	if p := project.FindStringSubmatch(rest); p != nil {
		var app string
		if err := q.QueryRow(ctx, `select slug from projects where workspace_id = $1 and id = $2`, ws, p[1]).Scan(&app); err == nil {
			rest = "/apps/" + app + strings.TrimPrefix(rest, p[0])
		}
	} else if s := server.FindStringSubmatch(rest); s != nil {
		var name string
		if err := q.QueryRow(ctx, `select name from servers where workspace_id = $1 and id = $2`, ws, s[1]).Scan(&name); err == nil {
			rest = "/servers/" + name + strings.TrimPrefix(rest, s[0])
		}
	}
	return "/" + slug + partName(ctx, q, ws, rest)
}

// partName puts a part's name in place of its id in ?part=, as the dashboard
// reads either; a part's name is unique in its environment.
func partName(ctx context.Context, q db.Querier, ws uuid.UUID, rest string) string {
	path, query, ok := strings.Cut(rest, "?")
	if !ok {
		return rest
	}
	v, err := url.ParseQuery(query)
	if err != nil {
		return rest
	}
	id, err := uuid.Parse(v.Get("part"))
	if err != nil {
		return rest
	}
	var name string
	if err := q.QueryRow(ctx, `select name from services where workspace_id = $1 and id = $2`, ws, id).Scan(&name); err != nil {
		return rest
	}
	v.Set("part", name)
	return path + "?" + v.Encode()
}

// Base is a workspace's own address: /<its short name>.
func Base(ctx context.Context, q db.Querier, ws uuid.UUID) string {
	return Named(ctx, q, "/w/"+ws.String())
}
