package domains

// #1351 (owner, 2026-12-04, "Approve as proposed"): a part's bare
// Stackstead address follows the copy marked production. Moving the mark
// first lists what moves (addresses, the DNS records Stackstead makes under
// the app domain, the sslip.io certificates new addresses need, and own
// domains that reach the app through a moving address), and waits for the
// owner's "Move production" with the list's hash. Kept addresses are the
// <part>-<copy> addresses a marked copy answered at before the upgrade:
// they keep answering beside the bare one until the owner removes them.

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// CNAMEResolver looks up the name a host is an alias of (net.DefaultResolver).
type CNAMEResolver interface {
	LookupCNAME(ctx context.Context, host string) (string, error)
}

// CopyRef names one copy of an app.
type CopyRef struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
}

// AddressMove is one part's Stackstead address before and after the move.
type AddressMove struct {
	Part string `json:"part"`
	Copy string `json:"copy"`
	From string `json:"from"`
	To   string `json:"to"`
}

// RecordChange is a DNS record Stackstead makes (pointing at IP) or removes
// under the workspace's app domain.
type RecordChange struct {
	Change string `json:"change"` // make or remove
	Host   string `json:"host"`
	IP     string `json:"ip,omitempty"`
}

// OwnDomainWarning is an own domain that reaches its part through a
// Stackstead address that moves to another server, and what to do first.
type OwnDomainWarning struct {
	Host string `json:"host"`
	Via  string `json:"via"`
	Fix  string `json:"fix"`
}

// ProductionMove is what moving production to another copy changes.
type ProductionMove struct {
	From         CopyRef            `json:"from"`
	To           CopyRef            `json:"to"`
	Addresses    []AddressMove      `json:"addresses"`
	Records      []RecordChange     `json:"records"`
	Certificates []string           `json:"certificates"`
	OwnDomains   []OwnDomainWarning `json:"ownDomains"`
	// SameServer: both copies run on the same server, so no record moves.
	SameServer bool `json:"sameServer"`
	// Hash is what the owner confirms: the list above, as shown.
	Hash string `json:"hash"`
}

// partPlace is one app part of the two copies, with its addresses.
type partPlace struct {
	svc                   services.Service
	copyName              string
	ip                    net.IP
	beforeSlot, afterSlot string
	afterLabel            string
	before, after         string
}

// PlanProductionMove works out what moving app project's production mark to
// copy to changes. r may also be a CNAMEResolver, for own domains.
func PlanProductionMove(ctx context.Context, q db.Querier, r Resolver, ws, project, to uuid.UUID) (ProductionMove, error) {
	plan, _, err := planMove(ctx, q, r, ws, project, to)
	return plan, err
}

func planMove(ctx context.Context, q db.Querier, r Resolver, ws, project, to uuid.UUID) (ProductionMove, []partPlace, error) {
	var plan ProductionMove
	var from *uuid.UUID
	err := q.QueryRow(ctx, `select p.production_env_id, e.id, e.name from projects p join environments e on e.project_id = p.id
		where p.workspace_id = $1 and p.id = $2 and e.id = $3`, ws, project, to).Scan(&from, &plan.To.ID, &plan.To.Name)
	if errors.Is(err, pgx.ErrNoRows) {
		return plan, nil, projects.ErrNotFound
	}
	if err != nil {
		return plan, nil, err
	}
	var preview bool
	_ = q.QueryRow(ctx, `select pull_request is not null from environments where id = $1`, to).Scan(&preview)
	if preview {
		return plan, nil, actions.Invalid(plan.To.Name + " is a preview of a pull request, and a preview is never production.")
	}
	if from != nil {
		if *from == to {
			return plan, nil, actions.Invalid(plan.To.Name + " is already production.")
		}
		plan.From.ID = *from
		_ = q.QueryRow(ctx, `select name from environments where id = $1`, *from).Scan(&plan.From.Name)
	}
	domain := appDomainOf(ctx, q, ws)
	var places []partPlace
	servers := map[string]bool{}
	for _, c := range []struct {
		env    uuid.UUID
		name   string
		before string // its address copy now
		after  string // and after the move
	}{{plan.From.ID, plan.From.Name, "", plan.From.Name}, {plan.To.ID, plan.To.Name, plan.To.Name, ""}} {
		if c.env == uuid.Nil {
			continue
		}
		var ip *string
		_ = q.QueryRow(ctx, `select sv.public_ip from environments e join servers sv on sv.id = e.server_id where e.id = $1`, c.env).Scan(&ip)
		var addr net.IP
		if ip != nil {
			addr = net.ParseIP(*ip)
			servers[*ip] = true
		}
		parts, err := services.InEnvironment(ctx, q, ws, c.env)
		if err != nil {
			return plan, nil, err
		}
		for _, s := range parts {
			if s.Kind != services.KindApp || s.Settings.Port == 0 || s.Settings.Schedule != "" {
				continue
			}
			places = append(places, partPlace{svc: s, copyName: c.name, ip: addr, beforeSlot: c.before, afterSlot: c.after})
		}
	}
	// The parts' own labels are given up and given again, in this order,
	// so the move gives exactly what the list shows.
	slices.SortFunc(places, func(a, b partPlace) int {
		return strings.Compare(a.copyName+"\x00"+a.svc.Name, b.copyName+"\x00"+b.svc.Name)
	})
	release := make([]uuid.UUID, 0, len(places))
	for _, p := range places {
		release = append(release, p.svc.ID)
	}
	claimed := map[string]bool{}
	host := func(label string, ip net.IP) string {
		if ip == nil && domain == "" {
			return ""
		}
		return keptHost(label, domain, ip)
	}
	for i := range places {
		p := &places[i]
		p.afterLabel = planLabel(ctx, q, p.svc, p.afterSlot, release, claimed)
		if p.afterLabel == "" {
			// Never a name another part holds (owner's review of #1370).
			return plan, nil, actions.Invalid("Every name " + p.copyName + "'s " + p.svc.Name + " could have is another app's. Rename the part first.")
		}
		claimed[p.afterLabel] = true
		if l := planLabel(ctx, q, p.svc, p.beforeSlot, nil, nil); l != "" {
			p.before = host(l, p.ip)
		}
		p.after = host(p.afterLabel, p.ip)
		if p.before != "" || p.after != "" {
			plan.Addresses = append(plan.Addresses, AddressMove{Part: p.svc.Name, Copy: p.copyName, From: p.before, To: p.after})
		}
	}
	plan.SameServer = len(servers) <= 1
	ipOf := func(p partPlace) string {
		if p.ip == nil {
			return ""
		}
		return p.ip.String()
	}
	before, after := map[string]string{}, map[string]string{}
	for _, p := range places {
		// Kept addresses answer before and after alike: no record or
		// certificate is new for them, and none of theirs goes.
		for _, l := range keptLabels(ctx, q, p.svc) {
			if h := keptHost(l, domain, p.ip); h != "" {
				before[h], after[h] = ipOf(p), ipOf(p)
			}
		}
	}
	for _, p := range places {
		if p.before != "" {
			before[p.before] = ipOf(p)
		}
		if p.after != "" {
			after[p.after] = ipOf(p)
		}
	}
	for _, p := range places {
		if p.after == "" || before[p.after] == after[p.after] {
			continue // the same name at the same server: nothing new
		}
		if domain != "" {
			plan.Records = append(plan.Records, RecordChange{Change: "make", Host: p.after, IP: after[p.after]})
		} else {
			plan.Certificates = append(plan.Certificates, p.after)
		}
	}
	if domain != "" {
		for _, p := range places {
			if _, still := after[p.before]; p.before != "" && !still {
				plan.Records = append(plan.Records, RecordChange{Change: "remove", Host: p.before})
			}
		}
	}
	// Own domains whose name is an alias of a moving address now reach the
	// other copy's server, which doesn't serve them. Behind a proxy (or a
	// flattened alias) the alias can't be seen: say so rather than nothing
	// (owner's review of #1370).
	if r != nil {
		cr, _ := r.(CNAMEResolver)
		for _, p := range places {
			if p.before == "" {
				continue
			}
			if was, now := before[p.before], after[p.before]; now != "" && now == was {
				continue // its address still reaches the same server
			}
			own, err := OfService(ctx, q, p.svc.ID)
			if err != nil {
				return plan, nil, err
			}
			for _, d := range own {
				target := ""
				if cr != nil {
					lctx, cancel := context.WithTimeout(ctx, 2*time.Second)
					t, err := cr.LookupCNAME(lctx, d.Host)
					cancel()
					if err == nil {
						target = strings.ToLower(strings.TrimSuffix(t, "."))
					}
				}
				if target != "" && target != d.Host {
					if target == p.before {
						plan.OwnDomains = append(plan.OwnDomains, OwnDomainWarning{Host: d.Host, Via: target,
							Fix: d.Host + " points to " + target + ", which moves to " + plan.To.Name + "'s server: it will stop reaching " + p.copyName + "'s " + p.svc.Name +
								". Point it to " + p.after + " first."})
					}
					continue
				}
				// No alias seen: a plain record at this server is fine; a
				// proxy hides what is behind it.
				var ours []net.IP
				if p.ip != nil {
					ours = []net.IP{p.ip}
				}
				lctx, cancel := context.WithTimeout(ctx, 2*time.Second)
				res := Check(lctx, r, d.Host, ours)
				cancel()
				then := " If it points to " + p.before + ", point it to " + p.after + " first: " + p.before + " moves to " + plan.To.Name + "'s server."
				switch {
				case res.State == ProxiedCloudflare || res.State == Elsewhere && len(res.Elsewhere) == len(res.Records):
					plan.OwnDomains = append(plan.OwnDomains, OwnDomainWarning{Host: d.Host, Via: p.before,
						Fix: "Can't tell: " + d.Host + " is behind a proxy; check where it points." + then})
				case res.State == PointsHere && apex(d.Host):
					// A bare domain's alias is flattened to an address, so it
					// looks the same as a record pointed straight here.
					plan.OwnDomains = append(plan.OwnDomains, OwnDomainWarning{Host: d.Host, Via: p.before,
						Fix: "Can't tell: " + d.Host + " may be a flattened alias; check where it points." + then})
				}
			}
		}
	}
	sortPlan(&plan)
	// Own domains are warnings from a DNS lookup, not what Stackstead
	// changes: they stay out of the hash, so a flaky lookup never refuses
	// the move, and the move looks nothing up while it holds the lock.
	raw, _ := json.Marshal(struct {
		To           uuid.UUID
		Addresses    []AddressMove
		Records      []RecordChange
		Certificates []string
	}{plan.To.ID, plan.Addresses, plan.Records, plan.Certificates})
	sum := sha256.Sum256(raw)
	plan.Hash = hex.EncodeToString(sum[:])
	return plan, places, nil
}

func sortPlan(p *ProductionMove) {
	slices.SortFunc(p.Addresses, func(a, b AddressMove) int {
		return strings.Compare(a.Copy+"\x00"+a.Part+"\x00"+a.From, b.Copy+"\x00"+b.Part+"\x00"+b.From)
	})
	slices.SortFunc(p.Records, func(a, b RecordChange) int { return strings.Compare(a.Change+a.Host, b.Change+b.Host) })
	slices.Sort(p.Certificates)
	slices.SortFunc(p.OwnDomains, func(a, b OwnDomainWarning) int { return strings.Compare(a.Host, b.Host) })
	if p.Addresses == nil {
		p.Addresses = []AddressMove{}
	}
	if p.Records == nil {
		p.Records = []RecordChange{}
	}
	if p.Certificates == nil {
		p.Certificates = []string{}
	}
	if p.OwnDomains == nil {
		p.OwnDomains = []OwnDomainWarning{}
	}
}

// keptLabels are s's kept address labels (#1351).
func keptLabels(ctx context.Context, q db.Querier, s services.Service) []string {
	rows, err := q.Query(ctx, `select label from address_labels where workspace_id = $1 and service_id = $2 and kept order by created_at, label`, s.WorkspaceID, s.ID)
	if err != nil {
		return nil
	}
	labels, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil
	}
	return labels
}

// keptHost is a kept label as an address: under the workspace's app domain,
// else on the server's IP through sslip.io.
func keptHost(label, appDomain string, ip net.IP) string {
	if appDomain != "" {
		return label + "." + appDomain
	}
	return TemporaryHost(label, "", ip)
}

// keptHosts are the kept addresses s answers at beside its own (#1351).
func keptHosts(ctx context.Context, q db.Querier, s services.Service) []string {
	if s.Kind != services.KindApp || s.Settings.Port == 0 || s.Settings.Schedule != "" {
		return nil
	}
	labels := keptLabels(ctx, q, s)
	if len(labels) == 0 {
		return nil
	}
	_, ip, _ := where(ctx, q, s)
	own := Temporary(ctx, q, s)
	var out []string
	for _, l := range labels {
		h := keptHost(l, appDomainOf(ctx, q, s.WorkspaceID), ip)
		if h != "" && h != own && !slices.Contains(out, h) {
			out = append(out, h)
		}
	}
	return out
}

// appDomainOf is the workspace's app domain, or "".
func appDomainOf(ctx context.Context, q db.Querier, ws uuid.UUID) string {
	var app *string
	_ = q.QueryRow(ctx, `select app_domain from workspaces where id = $1`, ws).Scan(&app)
	if app == nil {
		return ""
	}
	return *app
}

// KeptHosts is keptHosts for the API.
func KeptHosts(ctx context.Context, q db.Querier, s services.Service) []string {
	return keptHosts(ctx, q, s)
}

// registerProduction adds project.production.move and address.kept.remove.
func registerProduction(reg *actions.Registry, d *Deps, push func(context.Context, uuid.UUID)) {
	reg.Register(actions.Definition{
		Name: "project.production.move", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ProjectID     uuid.UUID
				EnvironmentID uuid.UUID
				Hash          string
			}
			if err := json.Unmarshal(c.Input, &in); err != nil {
				return actions.Result{}, actions.Invalid("Send the copy to make production and the list's hash.")
			}
			// One move at a time per app: the list is worked out under the lock.
			if _, err := tx.Exec(ctx, `select 1 from projects where workspace_id = $1 and id = $2 for update`, c.WorkspaceID, in.ProjectID); err != nil {
				return actions.Result{}, err
			}
			plan, places, err := planMove(ctx, tx, nil, c.WorkspaceID, in.ProjectID, in.EnvironmentID)
			if err != nil {
				return actions.Result{}, err
			}
			if in.Hash == "" || in.Hash != plan.Hash {
				return actions.Result{}, actions.Invalid("What would move has changed. Check the list again.")
			}
			if _, err := tx.Exec(ctx, `update projects set production_env_id = $3 where workspace_id = $1 and id = $2`,
				c.WorkspaceID, in.ProjectID, in.EnvironmentID); err != nil {
				return actions.Result{}, err
			}
			// Production's secrets never reach a preview (#1306 [R6]): the new
			// production copy's secrets leave previews.
			if _, err := tx.Exec(ctx, `update variables set in_previews = false where workspace_id = $1 and environment_id = $2 and in_previews`,
				c.WorkspaceID, in.EnvironmentID); err != nil {
				return actions.Result{}, err
			}
			// The two copies' parts take the labels the list showed. Every
			// part of both copies gives up its own name, those with no
			// address too, so none keeps a name it no longer fits.
			if _, err := tx.Exec(ctx, `delete from address_labels a using services h
				where a.workspace_id = $1 and not a.kept and h.id = a.service_id and h.environment_id = any($2)`,
				c.WorkspaceID, []uuid.UUID{plan.From.ID, plan.To.ID}); err != nil {
				return actions.Result{}, err
			}
			for _, p := range places {
				if !giveLabel(ctx, tx, p.svc, p.afterLabel) {
					return actions.Result{}, actions.Invalid("What would move has changed. Check the list again.")
				}
			}
			var moved []string
			for _, a := range plan.Addresses {
				if a.To != "" {
					moved = append(moved, a.To+" now answers for "+a.Copy+"'s "+a.Part)
				}
			}
			summary := "Production is now " + plan.To.Name
			if plan.From.Name != "" {
				summary += " (was " + plan.From.Name + ")"
			}
			summary += "."
			if len(moved) > 0 {
				summary += " " + strings.Join(moved, "; ") + "."
			}
			var servers []uuid.UUID
			rows, err := tx.Query(ctx, `select distinct server_id from environments where id = any($1)`, []uuid.UUID{plan.From.ID, plan.To.ID})
			if err != nil {
				return actions.Result{}, err
			}
			if servers, err = pgx.CollectRows(rows, pgx.RowTo[uuid.UUID]); err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: plan,
				Activity: activity.Entry{Summary: summary, TargetKind: "project", TargetID: in.ProjectID.String(),
					Detail: map[string]any{"moved": plan}},
				AfterCommit: func() {
					for _, s := range servers {
						push(context.Background(), s)
					}
					if certs := d.Certs; certs != nil {
						go certs.SyncRecords(context.Background())
					}
				},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "address.kept.remove", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID uuid.UUID
				Host      string
			}
			if err := json.Unmarshal(c.Input, &in); err != nil {
				return actions.Result{}, actions.Invalid("Send the part and the kept address.")
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			host := strings.ToLower(strings.TrimSpace(in.Host))
			_, ip, server := where(ctx, tx, s)
			app := appDomainOf(ctx, tx, s.WorkspaceID)
			for _, l := range keptLabels(ctx, tx, s) {
				h := keptHost(l, app, ip)
				if !strings.EqualFold(h, host) {
					continue
				}
				if _, err := tx.Exec(ctx, `delete from address_labels where workspace_id = $1 and service_id = $2 and label = $3 and kept`, c.WorkspaceID, s.ID, l); err != nil {
					return actions.Result{}, err
				}
				// The name stays free: no part's own address changes for it.
				return actions.Result{
					Output:   map[string]any{"host": h},
					Activity: activity.Entry{Summary: "Removed the kept address " + h + " from " + s.Name + ": visitors to it get nothing any more.", TargetKind: "service", TargetID: s.ID.String()},
					AfterCommit: func() {
						push(context.Background(), server)
						if certs := d.Certs; certs != nil {
							go certs.SyncRecords(context.Background())
						}
					},
				}, nil
			}
			return actions.Result{}, projects.ErrNotFound
		},
	})
}
