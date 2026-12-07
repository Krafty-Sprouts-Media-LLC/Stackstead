package domains

// After a move's switch (#546, the design's "Addresses"), the server the
// app moved from forwards every address of the environment to the one it
// moved to, so visitors whose DNS still points at the old server reach the
// app. The forward goes over HTTPS checked against Stackstead's own
// certificate authority, for a name of the new server's own, so it does
// not wait for the new server's public certificate; plain HTTP goes on as
// it is, so the new server answers certificate challenges for the hosts.

import (
	"context"
	"net"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// MoveServerName is the name a server answers forwarded requests as: its
// certificate for it comes from Stackstead's own authority.
func MoveServerName(server uuid.UUID) string {
	return "move-" + proto.ShortID(server.String(), 12) + ".stackstead.internal"
}

// forwardsSQL are the moves whose addresses are still forwarded: switched,
// waiting for the owner's choice, or done, and not past their forward time
// or ended (Keep A ends it), and only while the environment is not back
// on the server it left: moved back within the forward time, that server
// serves it itself again and must not also send its visitors away
// (#1434 item 3). Moved on again (A to B, then B to C), A still forwards
// to B, which forwards to C.
const forwardsSQL = `select mv.environment_id, mv.workspace_id, mv.to_server, coalesce(sv.public_ip, '')
	from moves mv join servers sv on sv.id = mv.to_server
	join environments e on e.id = mv.environment_id
	where mv.state in ('switched', 'choose', 'done') and (mv.detail->>'forwardUntil')::timestamptz > $2
	and not coalesce((mv.detail->>'forwardEnded')::boolean, false)
	and e.server_id is distinct from mv.from_server`

// MoveForwards are the routes serverID forwards for environments that
// moved off it (Route.Forward, without its authority, which the caller
// adds): one per environment, every host the environment serves now. A
// new server with no public address is left out: there is nowhere to send
// visitors.
func MoveForwards(ctx context.Context, q db.Querier, serverID uuid.UUID, now time.Time) ([]proto.Route, error) {
	rows, err := q.Query(ctx, forwardsSQL+` and mv.from_server = $1 order by mv.created_at, mv.id`, serverID, now)
	if err != nil {
		return nil, err
	}
	type fwd struct {
		env, ws, to uuid.UUID
		ip          string
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (fwd, error) {
		var f fwd
		return f, r.Scan(&f.env, &f.ws, &f.to, &f.ip)
	})
	if err != nil {
		return nil, err
	}
	// One per environment: moved A to B, back, and to B again, both moves
	// from A are within their forward time; the newest (last) one counts.
	last := map[uuid.UUID]int{}
	for i, f := range list {
		last[f.env] = i
	}
	var out []proto.Route
	for i, f := range list {
		if last[f.env] != i {
			continue
		}
		if net.ParseIP(f.ip) == nil {
			continue
		}
		hosts, err := envHosts(ctx, q, f.ws, f.env)
		if err != nil {
			return nil, err
		}
		if len(hosts) == 0 {
			continue
		}
		out = append(out, proto.Route{Hosts: hosts, Forward: &proto.RouteForward{
			HTTPS: net.JoinHostPort(f.ip, "443"), HTTP: net.JoinHostPort(f.ip, "80"), ServerName: MoveServerName(f.to)}})
	}
	return out, nil
}

// MovedTo reports whether serverID is where an environment that is still
// forwarded moved to: it then answers forwarded requests as MoveServerName.
func MovedTo(ctx context.Context, q db.Querier, serverID uuid.UUID, now time.Time) (bool, error) {
	var yes bool
	err := q.QueryRow(ctx, `select exists (`+forwardsSQL+` and mv.to_server = $1)`, serverID, now).Scan(&yes)
	return yes, err
}

// envHosts are the hosts an environment's app parts answer to now, with
// their www names.
func envHosts(ctx context.Context, q db.Querier, ws, env uuid.UUID) ([]string, error) {
	svcs, err := services.InEnvironment(ctx, q, ws, env)
	if err != nil {
		return nil, err
	}
	var hosts []string
	for _, s := range svcs {
		if s.Kind != services.KindApp {
			continue
		}
		s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, s.ID)
		if err != nil {
			return nil, err
		}
		port := s.Settings.Port
		if s.LiveSettings != nil {
			port = s.LiveSettings.Port
		}
		if port == 0 {
			continue
		}
		own, err := OfService(ctx, q, s.ID)
		if err != nil {
			return nil, err
		}
		routes, err := appRoutes(ctx, q, s, nil, own)
		if err != nil {
			return nil, err
		}
		for _, r := range routes {
			hosts = append(hosts, r.Hosts...)
			if r.WWWRedirect {
				for _, h := range r.Hosts {
					if len(h) > 0 && h[0] != '*' {
						hosts = append(hosts, "www."+h)
					}
				}
			}
		}
	}
	slices.Sort(hosts)
	return slices.Compact(hosts), nil
}
