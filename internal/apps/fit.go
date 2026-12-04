package apps

import (
	"context"
	"fmt"
	"net"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
)

// unlimitedMB is what a running part with no memory limit is counted as.
const unlimitedMB = 256

// ServerFit is whether an app fits on one server, and why not.
type ServerFit struct {
	ID     uuid.UUID `json:"id"`
	Name   string    `json:"name"`
	Spec   string    `json:"spec"`
	FreeMB int       `json:"freeMb"`
	NeedMB int       `json:"needMb"`
	Fits   bool      `json:"fits"`
	Why    string    `json:"why"`
	// BuildsOff is set when builds are turned off on the server, so an app
	// built from its repository cannot be deployed there (#780).
	BuildsOff bool `json:"buildsOff"`
	// AddressDomain is what follows the part's name in its Stackstead
	// address on this server: the workspace's app domain, or the server's
	// IP through sslip.io; "" while the server has no address (#1005).
	AddressDomain string `json:"addressDomain,omitempty"`
}

// gb is a size in MB as people say it: "1.9 GB", "16 GB".
func gb(mb int) string {
	g := float64(mb) / 1024
	if g == float64(int(g)) {
		return fmt.Sprintf("%d GB", int(g))
	}
	return fmt.Sprintf("%.1f GB", g)
}

// Fits says, for each of the workspace's servers, whether p fits in the
// memory its running parts' limits leave free; those it fits on first,
// the roomiest first.
func Fits(ctx context.Context, q db.Querier, ws uuid.UUID, p Proposal) ([]ServerFit, error) {
	var appDomain *string
	if err := q.QueryRow(ctx, `select app_domain from workspaces where id = $1`, ws).Scan(&appDomain); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `select v.id, v.name, coalesce(v.cpu_count, 0), coalesce(v.mem_total_bytes, 0),
			coalesce((v.build_limits ->> 'off')::boolean, false), coalesce(v.public_ip, ''),
			coalesce((select sum(coalesce(nullif((s.live_settings ->> 'memoryBytes')::bigint, 0), $2::bigint))
				from services s join environments e on e.id = s.environment_id
				where e.server_id = v.id and s.live_settings is not null and coalesce((s.live_settings ->> 'paused')::boolean, false) = false), 0)
		from servers v where v.workspace_id = $1 and v.removed_at is null`, ws, int64(unlimitedMB)<<20)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	need := p.NeedMB()
	var out []ServerFit
	for rows.Next() {
		var f ServerFit
		var cpus int
		var total, used int64
		var ip string
		if err := rows.Scan(&f.ID, &f.Name, &cpus, &total, &f.BuildsOff, &ip, &used); err != nil {
			return nil, err
		}
		switch {
		case appDomain != nil && *appDomain != "":
			f.AddressDomain = *appDomain
		case net.ParseIP(ip) != nil:
			// domains.TemporaryHost, less the name.
			f.AddressDomain = strings.TrimPrefix(domains.TemporaryHost("x", "", net.ParseIP(ip)), "x.")
		}
		f.FreeMB = max(int((total-used)>>20), 0)
		f.NeedMB = need
		f.Spec = fmt.Sprintf("%d vCPU, %s", cpus, gb(int(total>>20)))
		f.Fits = need <= f.FreeMB
		if f.Fits {
			f.Why = "Fits."
		} else {
			f.Why = fmt.Sprintf("Does not fit: %s needs about %s, %s has %s free.", p.Name, gb(need), f.Name, gb(f.FreeMB))
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Fits != out[j].Fits {
			return out[i].Fits
		}
		return out[i].FreeMB > out[j].FreeMB
	})
	return out, rows.Err()
}

// TakenNames are the names the parts of the workspace's production copies
// (the copies marked production, #1351) already have:
// a new app's part with one of them gets its project's short id in its
// Stackstead address (domains.temporaryLabel), so the page cannot say it
// before the app exists (#1005).
func TakenNames(ctx context.Context, q db.Querier, ws uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `select distinct s.name from services s join environments e on e.id = s.environment_id
		join projects p on p.id = e.project_id
		where s.workspace_id = $1 and e.id = p.production_env_id order by 1`, ws)
	if err != nil {
		return nil, err
	}
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			rows.Close()
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}
