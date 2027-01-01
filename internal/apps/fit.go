package apps

import (
	"context"
	"fmt"
	"net"
	"slices"
	"sort"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/room"
)

// ServerFit is whether an app fits on one server, and why not.
type ServerFit struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Spec string    `json:"spec"`
	// FreeMB is the server's room for new apps (#2050): its memory less the
	// most it really used this week and its margin. NeedMB is the new app's
	// memory limits, for each copy.
	FreeMB int  `json:"freeMb"`
	NeedMB int  `json:"needMb"`
	Fits   bool `json:"fits"`
	// Tight is set when the new app's limits are more than the room: it may
	// still be put there; the page says so (#2050).
	Tight bool `json:"tight"`
	// TotalMB is the server's memory, 0 while it has not said; MarginMB is
	// what it keeps free for the system, the helper and builds; UsedMB the
	// most it really used this week; CeilingMB the new app's memory limits.
	TotalMB   int `json:"totalMb"`
	MarginMB  int `json:"marginMb"`
	UsedMB    int `json:"usedMb"`
	CeilingMB int `json:"ceilingMb"`
	// Online is whether the server's helper has reported lately (#1617). An
	// app is never put on a server that is not, by itself.
	Online bool   `json:"online"`
	Why    string `json:"why"`
	// BuildsOff is set when builds are turned off on the server, so an app
	// built from its repository cannot be deployed there (#780).
	BuildsOff bool `json:"buildsOff"`
	// AppsOff is set on the control server's own machine until an instance
	// admin allows apps there: a deploy to it is refused, so nothing is made
	// for it either (#2505).
	AppsOff bool `json:"appsOff,omitempty"`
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

// Fits says, for each of the workspace's servers, whether p can go there:
// online, built for its processor, and its largest limit within the
// server's memory less the margin. Memory short of p's limits is said, not
// refused (#2050): limits are ceilings, and the server's room is measured.
// Servers that are online come first, those p fits on first, the roomiest
// first; a server that is not reporting comes last (#1617).
func Fits(ctx context.Context, q db.Querier, ws uuid.UUID, p Proposal) ([]ServerFit, error) {
	var appDomain *string
	if err := q.QueryRow(ctx, `select app_domain from workspaces where id = $1`, ws).Scan(&appDomain); err != nil {
		return nil, err
	}
	rows, err := q.Query(ctx, `select v.id, v.name, coalesce(v.cpu_count, 0), coalesce(v.mem_total_bytes, 0),
			coalesce((v.build_limits ->> 'off')::boolean, false), coalesce(v.public_ip, ''), coalesce(v.last_seen_at > now() - make_interval(secs => $2), false), coalesce(v.arch, ''),
			v.control_machine and not v.control_apps, `+room.Used("v.id")+`
		from servers v where v.workspace_id = $1 and v.removed_at is null`, ws, fleet.OfflineAfter.Seconds())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	need := p.CeilingMB()
	largest, largestMB := p.LargestCeiling()
	var out []ServerFit
	for rows.Next() {
		var f ServerFit
		var cpus int
		var total, used int64
		var ip, arch string
		if err := rows.Scan(&f.ID, &f.Name, &cpus, &total, &f.BuildsOff, &ip, &f.Online, &arch, &f.AppsOff, &used); err != nil {
			return nil, err
		}
		switch {
		case appDomain != nil && *appDomain != "":
			f.AddressDomain = *appDomain
		case net.ParseIP(ip) != nil:
			// domains.TemporaryHost, less the name.
			f.AddressDomain = strings.TrimPrefix(domains.TemporaryHost("x", "", net.ParseIP(ip)), "x.")
		}
		r := room.New(total, used)
		f.TotalMB, f.UsedMB, f.CeilingMB = int(total>>20), int(used>>20), p.CeilingMB()
		f.MarginMB = int(r.MarginBytes >> 20)
		f.FreeMB = int(r.RoomBytes >> 20)
		f.NeedMB = need
		f.Spec = fmt.Sprintf("%d vCPU, %s", cpus, gb(int(total>>20)))
		known := total > 0
		tooBig := known && largestMB > 0 && int64(largestMB)<<20 > total-r.MarginBytes
		f.Fits = known && !tooBig
		f.Tight = f.Fits && need > f.FreeMB
		// An image not built for the server's processor cannot run there, and
		// app.create refuses it: it does not fit (#1955). A server that has
		// not said its processor is read for any, as create does.
		wrongArch := arch != "" && len(p.platforms) > 0 && !slices.Contains(p.platforms, "linux/"+arch)
		if wrongArch || f.AppsOff {
			f.Fits = false
		}
		switch {
		case f.AppsOff:
			f.Why = "The control server runs here. An instance admin allows apps on it first, in " + f.Name + "'s Settings, Apps on this machine."
		case wrongArch:
			f.Why = fmt.Sprintf("Not this server: the image is built for %s only, and %s is %s.", arches(p.platforms), f.Name, arch)
		case !f.Online && f.Fits:
			f.Why = fmt.Sprintf("Offline: %s is not reporting, so %s is not put there by itself.", f.Name, p.Name)
		case !f.Online && !known:
			f.Why = fmt.Sprintf("Offline: %s is not reporting, and has not said yet how much memory it has.", f.Name)
		case !f.Online:
			f.Why = "Offline. " + noRoom(f, p.Name, largest, largestMB, tooBig)
		case !known:
			f.Why = fmt.Sprintf("Waiting: %s has not said yet how much memory it has.", f.Name)
		case f.Tight:
			f.Why = fmt.Sprintf("Tight: its limits add up to %s, and %s has %s of room. It can go here; it may run short when every app is busy.", gb(need), f.Name, gb(f.FreeMB))
		case f.Fits:
			f.Why = "Fits."
		default:
			f.Why = noRoom(f, p.Name, largest, largestMB, tooBig)
		}
		out = append(out, f)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Online != out[j].Online {
			return out[i].Online
		}
		if out[i].Fits != out[j].Fits {
			return out[i].Fits
		}
		if out[i].Tight != out[j].Tight {
			return !out[i].Tight
		}
		return out[i].FreeMB > out[j].FreeMB
	})
	return out, rows.Err()
}

// noRoom says why app cannot go on f's server: a part's limit larger than
// the server can give.
func noRoom(f ServerFit, _ string, largest string, largestMB int, tooBig bool) string {
	if tooBig {
		return fmt.Sprintf("Does not fit: %s may use up to %s, more than %s can give.", largest, gb(largestMB), f.Name)
	}
	return fmt.Sprintf("%s has %s of room.", f.Name, gb(f.FreeMB))
}

// TakenNames are the Stackstead address names the workspace's parts hold
// (#1351, domains.TakenLabels): a new app's part whose name is one of them
// gets its project's short id in its address, so the page cannot say it
// before the app exists (#1005).
func TakenNames(ctx context.Context, q db.Querier, ws uuid.UUID) ([]string, error) {
	return domains.TakenLabels(ctx, q, ws)
}
