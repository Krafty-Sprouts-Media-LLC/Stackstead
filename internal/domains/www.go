package domains

// The other www name of a site (#2267): www.example.com for example.com and the
// other way round. The switch sends its visitors to the domain; without it that
// name, when it points at the server, leads nowhere.

import (
	"context"
	"errors"
	"net"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/net/publicsuffix"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// SiteTwin is the other www name of host when host is a site's own name
// (example.com, example.com.ng) or its www name, else "": nobody types
// www.app.example.com.
func SiteTwin(host string) string {
	bare := strings.TrimPrefix(host, "www.")
	if top, err := publicsuffix.EffectiveTLDPlusOne(bare); err != nil || top != bare {
		return ""
	}
	return twin(host)
}

// Twin is how a domain's other www name does.
type Twin struct {
	Host string `json:"host"`
	// On: it sends visitors to the domain.
	On bool `json:"on"`
	// Here: its DNS points straight at this server. Proxied: at Cloudflare,
	// where a rule may send it on, so where it leads is not known.
	Here    bool `json:"here"`
	Proxied bool `json:"proxied"`
}

// TwinOf is the other www name of d, or nil when there is none to speak of:
// not a site's own name, only a path of one, or a name that is an address of
// its own already.
func TwinOf(ctx context.Context, q db.Querier, r Resolver, ws uuid.UUID, d Domain, ours []net.IP) *Twin {
	host := SiteTwin(d.Host)
	if d.WWWRedirect {
		host = twin(d.Host)
	}
	if host == "" || d.PathPrefix != "" || domainExists(ctx, q, ws, host) {
		return nil
	}
	state := Check(ctx, r, host, ours).State
	return &Twin{Host: host, On: d.WWWRedirect, Here: state == PointsHere, Proxied: state == ProxiedCloudflare}
}

// registerWWW adds domain.www: the switch for a domain that is already there.
func registerWWW(reg *actions.Registry, push func(context.Context, uuid.UUID)) {
	reg.Register(actions.Definition{
		Name: "domain.www", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID
				On bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var svc uuid.UUID
			err := tx.QueryRow(ctx, `select service_id from domains where workspace_id = $1 and id = $2`, c.WorkspaceID, in.ID).Scan(&svc)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, svc)
			if err != nil {
				return actions.Result{}, err
			}
			// The app's row first, then the domain's, as every address change (#1174).
			if _, err := tx.Exec(ctx, `select 1 from services where id = $1 for update`, s.ID); err != nil {
				return actions.Result{}, err
			}
			var host, prefix string
			err = tx.QueryRow(ctx, `select host, coalesce(path_prefix, '') from domains where workspace_id = $1 and id = $2 and service_id = $3 for update`,
				c.WorkspaceID, in.ID, s.ID).Scan(&host, &prefix)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			other := twin(host)
			if in.On {
				switch {
				case other == "":
					return actions.Result{}, actions.Invalid(host + " has no other www name.")
				case prefix != "":
					return actions.Result{}, actions.Invalid(host + prefix + " is only part of a site. Turn it on for the address that serves the rest of " + host + ".")
				case domainExists(ctx, tx, c.WorkspaceID, other):
					return actions.Result{}, actions.Invalid(other + " is already an address of its own, so it does what that address says. Remove it there first to send it here.")
				}
			}
			if _, err := tx.Exec(ctx, `update domains set www_redirect = $2 where id = $1`, in.ID, in.On); err != nil {
				return actions.Result{}, err
			}
			summary := other + " sends visitors to " + host + " now, once it points to the server."
			if !in.On {
				summary = other + " no longer sends visitors to " + host + "."
			}
			_, _, server := where(ctx, tx, s)
			return actions.Result{Output: map[string]any{"on": in.On, "host": other},
				Activity:    activity.Entry{Summary: summary, TargetKind: "domain", TargetID: in.ID.String()},
				AfterCommit: func() { push(context.Background(), server) }}, nil
		},
	})
}
