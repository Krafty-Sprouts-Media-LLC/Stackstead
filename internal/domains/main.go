// An app's main address (#1089, #1161): which of its addresses is main, the
// proxy routes that send the others there, and the action that changes it.
// Redirect targets come only from the app's own addresses as stored here,
// never from anything a visitor sends.
package domains

import (
	"context"
	"errors"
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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// mainOf is the app's main own domain, or nil when the Stackstead address is
// main.
func mainOf(own []Domain) *Domain {
	for i := range own {
		if own[i].Role == RoleMain {
			return &own[i]
		}
	}
	return nil
}

// certReady reports whether an address works over HTTPS: the proxy served it
// a certificate that has not expired. Until then nobody is sent to it.
func certReady(c *proto.CertState) bool {
	return c != nil && c.LastError == "" && !c.NotAfter.IsZero() && time.Now().Before(c.NotAfter)
}

// twin is the other www name of host: www.example.com for example.com and
// the other way round.
func twin(host string) string {
	if strings.HasPrefix(host, "*.") {
		return ""
	}
	if bare, ok := strings.CutPrefix(host, "www."); ok {
		if !strings.Contains(bare, ".") {
			return ""
		}
		return bare
	}
	return "www." + host
}

// TemporaryRole is how the Stackstead address answers while an own domain is
// main: redirect or serves.
func TemporaryRole(ctx context.Context, q db.Querier, service uuid.UUID) string {
	role := RoleRedirect
	_ = q.QueryRow(ctx, `select temporary_role from services where id = $1`, service).Scan(&role)
	return role
}

// Target is where an app's other addresses send visitors: its main address
// when it works over HTTPS (the Stackstead address always does), else "",
// and they serve the app instead, so nobody is sent to a broken address.
// A target that is not a plain host name (a wildcard, a host that came in
// unchecked) is never used: the helper would refuse the whole configuration.
func Target(temporary string, own []Domain) string {
	t := temporary
	if m := mainOf(own); m != nil {
		t = ""
		if certReady(m.Cert) {
			t = m.Host
		}
	}
	if !hostRE.MatchString(t) {
		return ""
	}
	return t
}

// appRoutes are one app's routes: its Stackstead address, each own domain,
// and the www twin of each domain with the www switch on.
func appRoutes(ctx context.Context, q db.Querier, s services.Service, up []string, own []Domain) ([]proto.Route, error) {
	var out []proto.Route
	t := Temporary(ctx, q, s)
	if preview, serve, auth, err := previewAccess(ctx, q, s.EnvironmentID); err != nil {
		return nil, err
	} else if preview {
		return previewRoutes(s.ID, t, up, serve, auth), nil
	}
	target := Target(t, own)
	taken := map[string]bool{t: true}
	for _, d := range own {
		taken[d.Host] = true
	}
	// The app's password covers every address that shows it (#1181): its
	// own domains' (#103), or for a restore's test copy the password the
	// restore showed once.
	app, err := appPasswordOf(ctx, q, s.ID, own)
	if err != nil {
		return nil, err
	}
	// Kept addresses (#1351) answer as the Stackstead address does, also
	// when the part has no name of its own (every form held).
	var hosts []string
	if t != "" {
		hosts = append(hosts, t)
	}
	for _, h := range keptHosts(ctx, q, s) {
		taken[h] = true
		hosts = append(hosts, h)
	}
	if len(hosts) > 0 {
		temp := proto.Route{ServiceID: s.ID.String(), Hosts: hosts, Upstreams: up, ForceHTTPS: true, BasicAuth: app}
		// A redirect keeps the password while it still carries the
		// upstreams: a helper that knows RedirectTo skips it, and one that
		// does not (an older helper during a rollout) asks for it before
		// serving the app here, instead of serving it open (#1174).
		if mainOf(own) != nil && target != "" && TemporaryRole(ctx, q, s.ID) == RoleRedirect {
			temp.RedirectTo = target
		}
		out = append(out, temp)
	}
	for _, d := range own {
		r := proto.Route{ServiceID: s.ID.String(), Hosts: []string{d.Host}, Upstreams: up, ForceHTTPS: d.ForceHTTPS, PathPrefix: d.PathPrefix,
			MaxBodyBytes: d.MaxBodyBytes}
		// Its own password, or the app's: an app's password covers every
		// address that shows it, unless this one was made public on purpose
		// (#1181). One that redirects keeps it for older helpers (#1174).
		r.BasicAuth, _ = passwordFor(app, d)
		// An address that asks for a password is reached only over HTTPS,
		// whatever its Force HTTPS, so the password never crosses the
		// network unencrypted (#1185).
		r.ForceHTTPS = d.ForceHTTPS || r.BasicAuth != nil
		if d.Role == RoleRedirect && target != "" && target != d.Host {
			// The password stays, as on the Stackstead address (#1174).
			r.RedirectTo = target
		}
		out = append(out, r)
		// The www switch: the domain's other www name sends visitors on, to
		// this domain, or straight to the main address when this one
		// redirects too. A name that is an address of its own, of this app
		// or another, is left to it.
		if w := twin(d.Host); d.WWWRedirect && w != "" && !taken[w] && !domainExists(ctx, q, s.WorkspaceID, w) {
			taken[w] = true
			to := d.Host
			if r.RedirectTo != "" {
				to = r.RedirectTo
			}
			// It carries the upstreams for an older helper, so it carries the
			// domain's password too (#1174), and its path prefix, so such a
			// helper serves the app there only where the domain does (#1179).
			out = append(out, proto.Route{ServiceID: s.ID.String(), Hosts: []string{w}, Upstreams: up, ForceHTTPS: r.ForceHTTPS, RedirectTo: to,
				BasicAuth: r.BasicAuth, PathPrefix: d.PathPrefix})
		}
	}
	return out, nil
}

// domainExists reports whether host is an own domain of any app in workspace
// ws. Another workspace's domains are on its own servers, and are not asked
// about (#104).
func domainExists(ctx context.Context, q db.Querier, ws uuid.UUID, host string) bool {
	var ok bool
	_ = q.QueryRow(ctx, `select exists (select 1 from domains where workspace_id = $2 and lower(host) = lower($1))`, host, ws).Scan(&ok)
	return ok
}

// errTwoMains is said when the database refused a second main address,
// because two changes of the main address crossed.
var errTwoMains = actions.Invalid("Another change of the main address happened at the same time. Nothing was changed; look again and try once more.")

// isTwoMains reports whether err is the one-main index refusing a write.
func isTwoMains(err error) bool {
	return err != nil && strings.Contains(err.Error(), "domains_one_main")
}

// stepDown makes the app's current main own domain redirect, returning its
// host, or "" when the Stackstead address was main.
func stepDown(ctx context.Context, tx pgx.Tx, service uuid.UUID) (string, error) {
	var host string
	err := tx.QueryRow(ctx, `update domains set role = 'redirect', no_password = false where service_id = $1 and role = 'main' returning host`, service).Scan(&host)
	if errors.Is(err, pgx.ErrNoRows) {
		// The Stackstead address was main; it now sends visitors on.
		_, err = tx.Exec(ctx, `update services set temporary_role = 'redirect' where id = $1`, service)
		return "", err
	}
	return host, err
}

// registerMainAddress adds domain.set_role.
func registerMainAddress(reg *actions.Registry, push func(context.Context, uuid.UUID)) {
	// An address's role (#1089, #1161). It applies at once, like any domain
	// change; nothing is deployed. With id, an own domain; with serviceId
	// alone, the app's Stackstead address, which is never removed.
	reg.Register(actions.Definition{
		Name: "domain.set_role", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID        uuid.UUID
				ServiceID uuid.UUID
				Role      string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if !validRole(in.Role) {
				return actions.Result{}, actions.Invalid("An address is main, redirect or serves.")
			}
			var host, role, prefix string
			svc := in.ServiceID
			if in.ID != uuid.Nil {
				// Which app it is, without a lock yet: the app's row is
				// locked first, then the domain's, the same order as
				// domain.remove, so the two never deadlock (#1174).
				err := tx.QueryRow(ctx, `select service_id from domains where workspace_id = $1 and id = $2`, c.WorkspaceID, in.ID).Scan(&svc)
				if errors.Is(err, pgx.ErrNoRows) {
					return actions.Result{}, projects.ErrNotFound
				}
				if err != nil {
					return actions.Result{}, err
				}
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, svc)
			if err != nil {
				return actions.Result{}, err
			}
			// One change of an app's addresses at a time.
			if _, err := tx.Exec(ctx, `select 1 from services where id = $1 for update`, s.ID); err != nil {
				return actions.Result{}, err
			}
			if in.ID != uuid.Nil {
				// Read again under the lock: it may have gone meanwhile.
				err := tx.QueryRow(ctx, `select host, role, coalesce(path_prefix, '') from domains where workspace_id = $1 and id = $2 and service_id = $3 for update`,
					c.WorkspaceID, in.ID, s.ID).Scan(&host, &role, &prefix)
				if errors.Is(err, pgx.ErrNoRows) {
					return actions.Result{}, projects.ErrNotFound
				}
				if err != nil {
					return actions.Result{}, err
				}
			}
			var hasMain bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from domains where service_id = $1 and role = 'main')`, s.ID).Scan(&hasMain); err != nil {
				return actions.Result{}, err
			}
			var summary string
			if in.ID == uuid.Nil {
				if s.Kind != services.KindApp || s.Settings.Port == 0 || s.Settings.Schedule != "" {
					return actions.Result{}, actions.Invalid(s.Name + " has no Stackstead address: it needs a port, in its settings.")
				}
				host = "its Stackstead address"
				switch {
				case in.Role == RoleMain:
					if hasMain {
						old, err := stepDown(ctx, tx, s.ID)
						if err != nil {
							return actions.Result{}, err
						}
						summary = "Made the Stackstead address the main address of " + s.Name + "; " + old + " now sends visitors there."
					} else {
						summary = "The Stackstead address is already the main address of " + s.Name + "."
					}
				case !hasMain:
					return actions.Result{}, actions.Invalid("The Stackstead address is the main address of " + s.Name + ", so it cannot send visitors elsewhere. Make another address main first; this one then sends visitors there.")
				default:
					if _, err := tx.Exec(ctx, `update services set temporary_role = $2 where id = $1`, s.ID, in.Role); err != nil {
						return actions.Result{}, err
					}
					summary = roleSummary("The Stackstead address of "+s.Name, in.Role)
				}
			} else {
				switch {
				case in.Role == role:
					summary = roleSummary(host, in.Role)
				case in.Role == RoleMain:
					if prefix != "" {
						return actions.Result{}, actions.Invalid(host + prefix + " is only part of a site, so it cannot be the main address. Add " + host + " without a path for that.")
					}
					if !hostRE.MatchString(host) {
						return actions.Result{}, actions.Invalid(host + " is not a single domain name, so visitors cannot be sent to it. Make a domain like shop.example.com main.")
					}
					old, err := stepDown(ctx, tx, s.ID)
					if err != nil {
						return actions.Result{}, err
					}
					if _, err := tx.Exec(ctx, `update domains set role = 'main' where id = $1`, in.ID); err != nil {
						if isTwoMains(err) {
							return actions.Result{}, errTwoMains
						}
						return actions.Result{}, err
					}
					if old == "" {
						old = "the Stackstead address"
					}
					summary = "Made " + host + " the main address of " + s.Name + "; " + old + " now sends visitors there."
				case role == RoleMain:
					return actions.Result{}, actions.Invalid(host + " is the main address of " + s.Name + ". Make another address main first; this one then sends visitors there.")
				default:
					// A redirect never keeps the switch "No password on this
					// address": made to serve again, it asks for the app's
					// password until someone chooses otherwise (#1181).
					if _, err := tx.Exec(ctx, `update domains set role = $2, no_password = no_password and $2 <> 'redirect' where id = $1`, in.ID, in.Role); err != nil {
						return actions.Result{}, err
					}
					summary = roleSummary(host, in.Role)
				}
			}
			_, _, server := where(ctx, tx, s)
			target, kind := in.ID.String(), "domain"
			if in.ID == uuid.Nil {
				target, kind = s.ID.String(), "service"
			}
			return actions.Result{
				Output:      map[string]any{"ok": true},
				Activity:    activity.Entry{Summary: summary, TargetKind: kind, TargetID: target},
				AfterCommit: func() { push(context.Background(), server) },
			}, nil
		},
	})
}

// roleSummary says what an address now does, for Activity.
func roleSummary(what, role string) string {
	switch role {
	case RoleRedirect:
		return what + " now sends visitors to the main address, keeping the page they asked for."
	case RoleServes:
		return what + " now serves the app too."
	}
	return what + " is the main address."
}

// promoteNext makes the oldest own domain without a path main, after the main
// one went, and returns its host ("" when the Stackstead address is main now).
// Like migration 00082 it takes only a plain host name: never a wildcard or a
// host that came in unchecked (an import), which the helper could not send
// visitors to (#1174).
func promoteNext(ctx context.Context, tx pgx.Tx, service uuid.UUID) (string, error) {
	rows, err := tx.Query(ctx, `select id, host from domains where service_id = $1 and coalesce(path_prefix, '') = ''
		and host not like '*.%' order by created_at, id`, service)
	if err != nil {
		return "", err
	}
	var next uuid.UUID
	for rows.Next() {
		var id uuid.UUID
		var host string
		if err := rows.Scan(&id, &host); err != nil {
			rows.Close()
			return "", err
		}
		if hostRE.MatchString(host) {
			next = id
			break
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return "", err
	}
	if next == uuid.Nil {
		return "", nil
	}
	var host string
	err = tx.QueryRow(ctx, `update domains set role = 'main' where id = $2
		and not exists (select 1 from domains where service_id = $1 and role = 'main')
		returning host`, service, next).Scan(&host)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil
	}
	if isTwoMains(err) {
		return "", errTwoMains
	}
	return host, err
}

// DashboardHost reports whether host is an address of this Stackstead
// dashboard, which is no app's domain (#104): an app answering there would
// take the sign-in page's place.
func DashboardHost(ctx context.Context, q db.Querier, host string) (bool, error) {
	var own bool
	err := q.QueryRow(ctx, `select exists (select 1 from instance where id = 1 and $1 = any(select lower(h) from unnest(public_hosts) h))`,
		strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")).Scan(&own)
	return own, err
}
