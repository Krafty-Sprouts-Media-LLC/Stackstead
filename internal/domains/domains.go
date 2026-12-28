// Own domains: adding and removing them, the proxy routes of a server (each
// app's temporary address and its own domains), the PUBLIC_URL variable, the
// pre-deploy DNS warning, and certificate state reported by the proxy.
package domains

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Domain is one own domain of a service.
type Domain struct {
	ID          uuid.UUID `json:"id"`
	ServiceID   uuid.UUID `json:"serviceId"`
	Host        string    `json:"host"`
	ForceHTTPS  bool      `json:"forceHttps"`
	WWWRedirect bool      `json:"wwwRedirect"`
	BasicAuth   string    `json:"basicAuthUser,omitempty"`
	PathPrefix  string    `json:"pathPrefix,omitempty"`
	// MaxBodyBytes is its upload limit; 0 is the proxy's standard 100 MB (#726).
	MaxBodyBytes int64            `json:"maxBodyBytes,omitempty"`
	Cert         *proto.CertState `json:"cert,omitempty"`
	// Role is main, redirect or serves (#1089, #1161).
	Role string `json:"role"`
	// NoPassword is the switch "No password on this address" (#1181): this
	// address shows the app without the app's password, on purpose.
	NoPassword bool `json:"noPassword"`
	authHash   string
}

// An address's role: the app's main address, one that sends visitors to the
// main address (301, path and query kept), or one that serves the app too.
// At most one own domain of an app is main (the database index
// domains_one_main); with none, the Stackstead address is main.
const (
	RoleMain     = "main"
	RoleRedirect = "redirect"
	RoleServes   = "serves"
)

// validRole reports whether role is one of the three.
func validRole(role string) bool {
	return role == RoleMain || role == RoleRedirect || role == RoleServes
}

// OfService lists a service's own domains, oldest first.
func OfService(ctx context.Context, q db.Querier, serviceID uuid.UUID) ([]Domain, error) {
	rows, err := q.Query(ctx, `select id, service_id, host, force_https, www_redirect, coalesce(basic_auth_user, ''), coalesce(basic_auth_hash, ''),
		coalesce(path_prefix, ''), max_body_bytes, cert, role, no_password from domains where service_id = $1 order by created_at, id`, serviceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Domain, error) {
		var d Domain
		var cert []byte
		err := r.Scan(&d.ID, &d.ServiceID, &d.Host, &d.ForceHTTPS, &d.WWWRedirect, &d.BasicAuth, &d.authHash, &d.PathPrefix, &d.MaxBodyBytes, &cert, &d.Role, &d.NoPassword)
		if err == nil && cert != nil {
			var c proto.CertState
			if json.Unmarshal(cert, &c) == nil {
				d.Cert = &c
			}
		}
		return d, err
	})
}

// where tells a service's temporary address: its address copy (copyKey:
// "" for the copy marked production, else the copy's name) and the server's
// IP (#1351).
func where(ctx context.Context, q db.Querier, s services.Service) (slot string, ip net.IP, server uuid.UUID) {
	var addr *string
	_ = q.QueryRow(ctx, `select `+copyKey+`, e.server_id, sv.public_ip from environments e join projects p on p.id = e.project_id
		join servers sv on sv.id = e.server_id where e.id = $1`,
		s.EnvironmentID).Scan(&slot, &server, &addr)
	if addr != nil {
		ip = net.ParseIP(*addr)
	}
	return slot, ip, server
}

// copyKey is an environment e's place in the address scheme, in SQL (e and
// its project p joined): "" for the copy marked production, whose parts get
// the bare <part>.<domain>, else its name, for <part>-<copy>.<domain>. The
// bare address follows the mark, never the name (#1351, owner 2026-12-04).
const copyKey = `(case when e.id is not distinct from p.production_env_id then '' else e.name end)`

// Temporary is a service's temporary address, or "" if it has none (no
// port, or the server has not connected yet). With a workspace app domain,
// it is <service>[-copy].<app domain>, the copy left out for production.
func Temporary(ctx context.Context, q db.Querier, s services.Service) string {
	host, _ := TemporaryWithNote(ctx, q, s)
	return host
}

// TemporaryRecord is TemporaryWithNote, and the app-domain name whose
// record the owner removed at Cloudflare, to offer adding it back (#1249).
func TemporaryRecord(ctx context.Context, q db.Querier, s services.Service) (host, note, addBack string) {
	if !hasAddress(s) {
		return "", "", ""
	}
	slot, ip, _ := where(ctx, q, s)
	label, ok := temporaryLabel(ctx, q, s, slot)
	if !ok {
		// Every name it could have is another part's, or it could not be
		// stored just now: it has no address rather than another's.
		return "", "No address yet: every name " + s.Name + " could have is another app's. Rename the part to give it one.", ""
	}
	var app *string
	_ = q.QueryRow(ctx, `select app_domain from workspaces where id = $1`, s.WorkspaceID).Scan(&app)
	if app != nil && *app != "" {
		h := appHost(label, slot, *app)
		problem := recordProblem(ctx, q, s.WorkspaceID, recordApp, h)
		if problem == "" || ip == nil {
			return h, "", ""
		}
		if recordRemoved(ctx, q, s.WorkspaceID, recordApp, h) {
			addBack = h
		}
		return TemporaryHost(label, slot, ip), problem + " So the app answers at this address instead of " + h + ".", addBack
	}
	return TemporaryHost(label, slot, ip), "", ""
}

// TemporaryWithNote is Temporary, and why the app-domain address is not
// used when its DNS record is not Stackstead's (#562): the sslip.io address
// is given then, since the app-domain name points somewhere else.
func TemporaryWithNote(ctx context.Context, q db.Querier, s services.Service) (host, note string) {
	host, note, _ = TemporaryRecord(ctx, q, s)
	return host, note
}

// appHost is an app's address under the workspace's app domain: copy is
// "" for the copy marked production (copyKey).
func appHost(service, slot, domain string) string {
	label := service
	if slot != "" {
		label += "-" + slot
	}
	return label + "." + domain
}

// Routes are a server's web routes: for every app it runs with a port, its
// temporary address and each own domain, pointing at the running version.
func Routes(ctx context.Context, q db.Querier, serverID uuid.UUID, svcs []proto.DesiredService) ([]proto.Route, error) {
	var out []proto.Route
	for _, ds := range svcs {
		id, err := uuid.Parse(ds.ID)
		if err != nil || ds.Schedule != "" {
			continue
		}
		var ws uuid.UUID
		if err := q.QueryRow(ctx, `select workspace_id from services where id = $1`, id).Scan(&ws); err != nil {
			continue
		}
		s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, id)
		if err != nil || s.Kind != services.KindApp {
			continue
		}
		port := s.Settings.Port
		if s.LiveSettings != nil {
			port = s.LiveSettings.Port
		}
		if port == 0 {
			continue
		}
		up := []string{proto.UpstreamAlias(ds) + ":" + itoa(port)}
		own, err := OfService(ctx, q, s.ID)
		if err != nil {
			return nil, err
		}
		routes, err := appRoutes(ctx, q, s, up, own)
		if err != nil {
			return nil, err
		}
		out = append(out, routes...)
	}
	return out, nil
}

// address is a part's public address: its main address (its main own
// domain, else its temporary address), else "".
func address(ctx context.Context, q db.Querier, s services.Service) (string, error) {
	h, _, err := addressOf(ctx, q, s)
	return h, err
}

// addressOf is a part's address, and whether it is a domain of its own.
func addressOf(ctx context.Context, q db.Querier, s services.Service) (string, bool, error) {
	own, err := OfService(ctx, q, s.ID)
	if err != nil {
		return "", false, err
	}
	if m := mainOf(own); m != nil {
		return m.Host, true, nil
	}
	return Temporary(ctx, q, s), false, nil
}

// addressed is another part's address, for working out an app's.
type addressed struct {
	host, name string
	own        bool // a domain of its own, not Stackstead's address
}

// appAddress is the app's address among its parts with one: the only one;
// else the part named web; else the only one with a domain of its own (the
// address people use). With none of these, "": an address is never guessed.
func appAddress(parts []addressed) string {
	if len(parts) == 1 {
		return parts[0].host
	}
	for _, pick := range []func(addressed) bool{
		func(a addressed) bool { return a.name == "web" },
		func(a addressed) bool { return a.own },
	} {
		var found []string
		for _, a := range parts {
			if pick(a) {
				found = append(found, a.host)
			}
		}
		if len(found) == 1 {
			return found[0]
		}
	}
	return ""
}

// URLName is the variable that carries a part's address to the other parts
// of its environment: STACKSTEAD_URL_ and its name in capitals, other
// characters as _ ("web-api" gives STACKSTEAD_URL_WEB_API).
func URLName(part string) string {
	var b strings.Builder
	b.WriteString("STACKSTEAD_URL_")
	for _, r := range strings.ToUpper(part) {
		if (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// Automatic gives PUBLIC_URL, the part's own address (or, for a part with
// none, its app's), and STACKSTEAD_URL_<PART> for every part of its
// environment with an address, itself included, so a worker can build links
// to the web part (#717). A part points its own
// variable at one with a reference: APP_URL=${STACKSTEAD_URL_WEB}.
func Automatic(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
	out := map[string]variables.Automatic{}
	host, err := address(ctx, q, s)
	if err != nil {
		return nil, err
	}
	if host != "" {
		out["PUBLIC_URL"] = variables.Automatic{Value: "https://" + host}
	}
	parts, err := services.InEnvironment(ctx, q, s.WorkspaceID, s.EnvironmentID)
	if err != nil {
		return nil, err
	}
	// inGroup is the other app parts with an address in this part's deploy group.
	var inGroup []addressed
	for _, p := range parts {
		h, own := host, false
		if p.ID != s.ID {
			if h, own, err = addressOf(ctx, q, p); err != nil {
				return nil, err
			}
		}
		if h != "" {
			out[URLName(p.Name)] = variables.Automatic{Value: "https://" + h}
			if p.ID != s.ID && p.Kind == services.KindApp {
				if s.GroupID != nil && p.GroupID != nil && *p.GroupID == *s.GroupID {
					inGroup = append(inGroup, addressed{host: h, name: p.Name, own: own})
				}
			}
		}
	}
	// A part with no address of its own (a worker) gets its app's address as
	// PUBLIC_URL, so a value Add an app saved once for the environment
	// (BETTER_AUTH_URL=${PUBLIC_URL}) is the web part's address on it too, and
	// follows a domain change (#1196). The app's parts are those in its deploy
	// group (Add an app puts an app's parts in one). Outside a group nothing
	// says which app a part belongs to, and an environment may hold another
	// app's web part, so none is taken (#1216): a deploy that needs it is held.
	if host == "" && s.Kind == services.KindApp {
		if h := appAddress(inGroup); h != "" {
			out["PUBLIC_URL"] = variables.Automatic{Value: "https://" + h}
		}
	}
	if len(out) == 0 {
		return nil, nil
	}
	return out, nil
}

// DNSWarnings is the pre-deploy check that own domains point here. It only
// warns: DNS is often pointed after the app is up.
func DNSWarnings(r Resolver) deploys.Check {
	return func(ctx context.Context, q db.Querier, p deploys.Plan) []deploys.Problem {
		own, err := OfService(ctx, q, p.Service.ID)
		if err != nil || len(own) == 0 {
			return nil
		}
		_, ip, _ := where(ctx, q, p.Service)
		if ip == nil {
			return nil
		}
		var out []deploys.Problem
		for _, d := range own {
			cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			res := Check(cctx, r, d.Host, []net.IP{ip})
			cancel()
			if res.State == Missing || res.State == Elsewhere {
				out = append(out, deploys.Problem{What: d.Host + " does not point to this server yet", Matters: "People visiting " + d.Host + " will not reach this app, and its HTTPS certificate cannot be issued.",
					ToDo: res.Fix, Warning: true})
			}
		}
		return out
	}
}

// ServerCert is the certificate a server's web proxy last reported for a
// domain of the workspace, or nil when it has none that works.
func ServerCert(ctx context.Context, q db.Querier, wsID uuid.UUID, host string) (*proto.CertState, error) {
	var raw []byte
	err := q.QueryRow(ctx, `select cert from domains where workspace_id = $1 and lower(host) = lower($2) and cert is not null
		order by created_at limit 1`, wsID, host).Scan(&raw)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var c proto.CertState
	if err := json.Unmarshal(raw, &c); err != nil {
		return nil, err
	}
	if c.LastError != "" || c.NotAfter.IsZero() {
		return nil, nil
	}
	return &c, nil
}

// SaveCerts stores the certificate state a server's proxy reported. It
// reports whether a main address there started or stopped working over
// HTTPS, which changes where the other addresses send visitors, so the
// server's routes are due again.
func SaveCerts(ctx context.Context, q db.Querier, serverID uuid.UUID, certs []proto.CertState) bool {
	before := mainsReady(ctx, q, serverID)
	for _, c := range certs {
		b, _ := json.Marshal(c)
		_, _ = q.Exec(ctx, `update domains d set cert = $3 from services s join environments e on e.id = s.environment_id
			where d.service_id = s.id and e.server_id = $1 and lower(d.host) = lower($2)`, serverID, c.Host, b)
	}
	return !maps.Equal(before, mainsReady(ctx, q, serverID))
}

// mainsReady tells, for each main own domain on a server, whether it works
// over HTTPS.
func mainsReady(ctx context.Context, q db.Querier, serverID uuid.UUID) map[uuid.UUID]bool {
	out := map[uuid.UUID]bool{}
	rows, err := q.Query(ctx, `select d.id, d.cert from domains d join services s on s.id = d.service_id join environments e on e.id = s.environment_id
		where e.server_id = $1 and d.role = 'main'`, serverID)
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var raw []byte
		if rows.Scan(&id, &raw) != nil {
			continue
		}
		var c *proto.CertState
		if raw != nil {
			c = &proto.CertState{}
			if json.Unmarshal(raw, c) != nil {
				c = nil
			}
		}
		out[id] = certReady(c)
	}
	return out
}

var hostRE = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

// ValidHost reports whether host is a single domain name an app can be
// known by: no wildcard, no scheme, path or port.
func ValidHost(host string) bool { return hostRE.MatchString(host) }

func normalize(in string) string {
	h := strings.ToLower(strings.TrimSpace(in))
	if i := strings.Index(h, "://"); i >= 0 {
		h = h[i+3:]
	}
	if i := strings.IndexAny(h, "/?#"); i >= 0 {
		h = h[:i]
	}
	return strings.TrimSuffix(h, ".")
}

func itoa(n int) string { return strconv.Itoa(n) }

// Deps are what the domain actions use. Box, Certs and CloudflareURL are
// for the Cloudflare connector; without them domains still work (HTTP-01).
type Deps struct {
	Push          func(ctx context.Context, serverID uuid.UUID) // send a server its desired state again
	Box           *secrets.Box
	Certs         *Certs
	CloudflareURL string
}

// addLockWait is how long domain.add waits for a DNS record sync running
// at that moment before it asks to be tried again.
const addLockWait = 2 * time.Minute

// syncLockBefore takes the DNS record sync's lock before an action's
// transaction begins, for an action that changes a record (#1204): the wait
// holds no database connection, and is given up after a while rather than
// hanging the request. Without the record sync there is nothing to wait for.
func (d *Deps) syncLockBefore(ctx context.Context, _ actions.Call) (func(), error) {
	if d.Certs == nil {
		return func() {}, nil
	}
	wait, cancel := context.WithTimeout(ctx, addLockWait)
	defer cancel()
	if err := d.Certs.lockSyncCtx(wait); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, actions.Invalid("Stackstead is updating DNS records in Cloudflare. Try again in a minute.")
	}
	return d.Certs.unlockSync, nil
}

// RegisterActions adds domain.add, domain.remove, domain.set_role,
// domain.upload_limit, workspace.set_app_domain, dns.add_back,
// project.production.move and address.kept.remove.
func RegisterActions(reg *actions.Registry, d *Deps) {
	push := func(ctx context.Context, id uuid.UUID) {
		if d.Push != nil {
			d.Push(ctx, id)
		}
	}
	registerProduction(reg, d, push)
	reg.Register(actions.Definition{
		Name: "domain.add", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		// The DNS record sync's lock, taken before the transaction begins and
		// held until it ends (#1204): Cloudflare is changed and the record
		// tracked while no sweep or move can act on the host, and the domain
		// is saved before one can. The wait holds no database connection,
		// and is given up after a while rather than hanging the request.
		Before: d.syncLockBefore,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID   uuid.UUID
				Host        string
				ForceHTTPS  *bool
				WWWRedirect bool
				BasicAuth   *struct{ Username, Password string }
				PathPrefix  string
				Proxied     bool // the Cloudflare proxy, when Stackstead makes the record
				// Role is main, redirect or serves. Left out: the app's first
				// own domain is main, a later one redirects, one with a path
				// serves (#1089).
				Role string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.ServiceID)
			if err != nil {
				return actions.Result{}, err
			}
			if s.Kind != services.KindApp || s.Settings.Port == 0 {
				return actions.Result{}, actions.Invalid("Set the port " + s.Name + " listens on first, in its settings.")
			}
			host := normalize(in.Host)
			switch {
			case !hostRE.MatchString(host):
				return actions.Result{}, actions.Invalid(in.Host + " is not a domain name. Use one like shop.example.com.")
			case strings.HasSuffix(host, ".sslip.io") || strings.HasSuffix(host, ".nip.io"):
				return actions.Result{}, actions.Invalid("That is a temporary address; every app gets one by itself. Add a domain you own.")
			}
			// The dashboard's own address is no app's (#104): an app answering
			// there would take the sign-in page's place.
			if own, err := DashboardHost(ctx, tx, host); err != nil {
				return actions.Result{}, err
			} else if own {
				return actions.Result{}, actions.Invalid(host + " is the address of this Stackstead dashboard, so it cannot be an app's domain.")
			}
			force := in.ForceHTTPS == nil || *in.ForceHTTPS
			var user, hash any
			if in.BasicAuth != nil && in.BasicAuth.Username != "" {
				if len(in.BasicAuth.Password) < 12 {
					return actions.Result{}, actions.Invalid("Use a password of at least 12 characters to protect the site.")
				}
				h, err := bcrypt.GenerateFromPassword([]byte(in.BasicAuth.Password), bcrypt.DefaultCost)
				if err != nil {
					return actions.Result{}, err
				}
				user, hash = in.BasicAuth.Username, string(h)
			}
			var prefix any
			if p := strings.Trim(in.PathPrefix, "/"); p != "" {
				prefix = "/" + p
			}
			if in.Role != "" && !validRole(in.Role) {
				return actions.Result{}, actions.Invalid("An address is main, redirect or serves.")
			}
			if in.Role == RoleMain && prefix != nil {
				return actions.Result{}, actions.Invalid(host + prefix.(string) + " is only part of a site, so it cannot be the main address. Add " + host + " without a path for that.")
			}
			// One change of an app's addresses at a time.
			if _, err := tx.Exec(ctx, `select 1 from services where id = $1 for update`, s.ID); err != nil {
				return actions.Result{}, err
			}
			// A host may be on two parts of one app copy when their paths
			// differ (#2062): its DNS record points at one server, and its
			// proxy sends each path to its part. Two adds of one host wait
			// for each other.
			path := ""
			if prefix != nil {
				path = prefix.(string)
			}
			if err := hostShared(ctx, tx, c.WorkspaceID, s, host, path); err != nil {
				return actions.Result{}, err
			}
			// An address that asks for a password is reached only over HTTPS
			// (#1185): Force HTTPS cannot be off for one, whether the
			// password is its own or the app's.
			if !force {
				own, err := OfService(ctx, tx, s.ID)
				if err != nil {
					return actions.Result{}, err
				}
				app, err := appPasswordOf(ctx, tx, s.ID, own)
				if err != nil {
					return actions.Result{}, err
				}
				switch {
				case user != nil:
					return actions.Result{}, actions.Invalid(host + " asks for a password, so it is reached only over HTTPS and the password never crosses the network unencrypted. Leave Force HTTPS on, or add it without a password.")
				case app != nil:
					return actions.Result{}, actions.Invalid(host + " would ask for " + s.Name + "'s password, so it is reached only over HTTPS and the password never crosses the network unencrypted. Leave Force HTTPS on.")
				}
			}
			role := in.Role
			if role == "" {
				var whole bool // the app has an own domain without a path
				if err := tx.QueryRow(ctx, `select exists (select 1 from domains where service_id = $1 and coalesce(path_prefix, '') = '')`, s.ID).Scan(&whole); err != nil {
					return actions.Result{}, err
				}
				switch {
				case prefix != nil:
					role = RoleServes
				case !whole:
					role = RoleMain
				default:
					role = RoleRedirect
				}
			}
			stepped := ""
			if role == RoleMain {
				if stepped, err = stepDown(ctx, tx, s.ID); err != nil {
					return actions.Result{}, err
				}
				if stepped == "" {
					stepped = "the Stackstead address"
				}
			}
			// The domain is saved first: a host another service already has is
			// refused before Cloudflare is touched, so a failed add never moves
			// a live record (#1082). Its insert also waits for a concurrent add
			// of the same host, so only one of them reaches Cloudflare.
			id := uuid.Must(uuid.NewV7())
			_, err = tx.Exec(ctx, `insert into domains (id, workspace_id, service_id, host, force_https, www_redirect, basic_auth_user, basic_auth_hash, path_prefix, role)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`, id, c.WorkspaceID, s.ID, host, force, in.WWWRedirect, user, hash, prefix, role)
			if isTwoMains(err) {
				return actions.Result{}, errTwoMains
			}
			if err != nil {
				if strings.Contains(err.Error(), "domains_host") {
					return actions.Result{}, actions.Invalid(host + path + " is already on one of your apps.")
				}
				return actions.Result{}, err
			}
			// Another part already has the host (#2062): its certificate is this
			// address's too. The proxy reports a certificate when it changes, so
			// this one would say it is being issued until then (#2093).
			if _, err := tx.Exec(ctx, `update domains set cert = (select o.cert from domains o where o.workspace_id = $1 and lower(o.host) = lower($2)
				and o.id <> $3 and o.cert is not null order by o.created_at limit 1) where id = $3`, c.WorkspaceID, host, id); err != nil {
				return actions.Result{}, err
			}
			// With a connected Cloudflare zone, the record is made or fixed now,
			// so a problem is said at once, and the certificate comes through DNS.
			note := " Its HTTPS certificate is requested when it points to the server."
			viaDNS, forgot := false, false
			_, ip, _ := where(ctx, tx, s)
			if d.Box != nil {
				cf, zone, ok, err := integrations.CloudflareForFresh(ctx, tx, d.Box, c.WorkspaceID, host, d.CloudflareURL)
				if err != nil {
					return actions.Result{}, err
				}
				if ok {
					viaDNS = d.Certs != nil
					if ip == nil {
						note = " Its DNS record is made once the server has connected."
						if err := forgetRemoved(ctx, tx, c.WorkspaceID, recordDomain, host, in.Proxied); err != nil {
							return actions.Result{}, err
						}
						forgot = true
					} else {
						// With the record sync (d.Certs), whose lock Before took,
						// the record is tracked before it is made, outside the
						// transaction (#1204): should the commit fail, it is
						// still tracked, and the next sweep removes it.
						var q db.Querier = tx
						if d.Certs != nil {
							q = d.Certs.Pool
						}
						if err := forgetRemoved(ctx, q, c.WorkspaceID, recordDomain, host, in.Proxied); err != nil {
							return actions.Result{}, err
						}
						forgot = true
						if d.Certs != nil {
							if err := trackBefore(ctx, q, c.WorkspaceID, recordDomain, host, ip.String(), in.Proxied); errors.Is(err, errTrackedElsewhere) {
								return actions.Result{}, actions.Invalid("Stackstead already keeps the DNS record for " + host + " for another address, so it was not changed. Remove that address first, or try again in a few minutes.")
							} else if err != nil {
								return actions.Result{}, err
							}
						}
						// Only a record at an address this workspace set is its own to
						// point here (#104): one of Stackstead's at any other address
						// is another workspace's in the same zone, and is left alone.
						var was string
						var moving []string
						if err := q.QueryRow(ctx, `select ip, moving_ips from dns_records where host = $1 and workspace_id = $2 and kind = $3`,
							host, c.WorkspaceID, recordDomain).Scan(&was, &moving); err != nil && !errors.Is(err, pgx.ErrNoRows) {
							return actions.Result{}, err
						}
						from := append([]string{}, olds(ip.String(), append([]string{was}, moving...)...)...)
						what, _, err := cf.EnsureFrom(ctx, zone, host, from, ip.String(), &in.Proxied)
						switch {
						case errors.Is(err, integrations.ErrNotOurs):
							noteRecord(ctx, q, c.WorkspaceID, recordDomain, host, ip.String(), err)
							note = " " + host + " already has a DNS record Stackstead did not make, so it was left alone: point it to " + ip.String() + " yourself."
						case err != nil:
							noteRecord(ctx, q, c.WorkspaceID, recordDomain, host, ip.String(), err)
							return actions.Result{}, actions.Invalid("Cloudflare refused the DNS record for " + host + ": " + err.Error())
						default:
							// Kept, so the record goes when the domain does (#559).
							noteRecord(ctx, q, c.WorkspaceID, recordDomain, host, ip.String(), nil)
							note = " Its DNS record was " + what + " in Cloudflare, and its certificate comes through DNS."
						}
					}
				}
			}
			if !forgot {
				// No zone to make it in: still a new address, not the one
				// whose record the owner removed (#1249).
				if err := forgetRemoved(ctx, tx, c.WorkspaceID, recordDomain, host, in.Proxied); err != nil {
					return actions.Result{}, err
				}
			}
			_, _, server := where(ctx, tx, s)
			return actions.Result{
				Output:   map[string]any{"id": id, "host": host},
				Activity: activity.Entry{Summary: "Added " + host + " to " + s.Name + "." + addedRole(role, stepped) + note, TargetKind: "domain", TargetID: id.String()},
				AfterCommit: func() {
					push(context.Background(), server)
					if viaDNS {
						// Read once here: the goroutine never reads Deps again.
						ws, certs := c.WorkspaceID, d.Certs
						go func() {
							if err := certs.Obtain(context.Background(), ws, []string{host}); err != nil && certs.Logf != nil {
								certs.Logf("certificate for %s: %v", host, err)
							}
						}()
					}
				},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "domain.remove", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ ID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			var svc uuid.UUID
			var host, role string
			err := tx.QueryRow(ctx, `select service_id, host, role from domains where workspace_id = $1 and id = $2`, c.WorkspaceID, in.ID).Scan(&svc, &host, &role)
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
			// The app's row first, then the domain's: the same order as
			// domain.set_role, so the two never deadlock (#1174). Its role
			// is read again as it is deleted, since it may have changed
			// while this waited.
			if _, err := tx.Exec(ctx, `select 1 from services where id = $1 for update`, s.ID); err != nil {
				return actions.Result{}, err
			}
			err = tx.QueryRow(ctx, `delete from domains where id = $1 returning role`, in.ID).Scan(&role)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, projects.ErrNotFound
			}
			if err != nil {
				return actions.Result{}, err
			}
			summary := "Removed " + host + " from " + s.Name
			if role == RoleMain {
				// The main address went: the next own domain is main, or the
				// Stackstead address, which is never removed.
				next, err := promoteNext(ctx, tx, s.ID)
				if err != nil {
					return actions.Result{}, err
				}
				if next == "" {
					next = "the Stackstead address"
				}
				summary += "; " + next + " is its main address now"
			}
			// Its last password may have gone with it (#1185).
			cleared, err := clearNoPassword(ctx, tx, c.WorkspaceID, s.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if cleared {
				summary += "; " + s.Name + " has no password now, so \"No password on this address\" was turned off: a password added later covers every address"
			}
			_, _, server := where(ctx, tx, s)
			return actions.Result{
				Output: map[string]any{"ok": true},
				// The address is gone, so the part says which app it was on (#2514).
				Activity: activity.Entry{Summary: summary, TargetKind: "domain", TargetID: in.ID.String(), Detail: map[string]any{"serviceId": s.ID}},
				AfterCommit: func() {
					push(context.Background(), server)
					// Its DNS record goes too, while it is still Stackstead's (#559).
					if d.Certs != nil {
						go d.Certs.sweepAfterRemove(context.Background())
					}
				},
			}, nil
		},
	})

	registerMainAddress(reg, push)
	registerNoPassword(reg, push)
	registerWWW(reg, push)
	registerAddBack(reg, d)

	// An address's upload limit (#726): how big a request's body may be.
	// It applies at once, like any domain change; it is not staged.
	reg.Register(actions.Definition{
		Name: "domain.upload_limit", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID    uuid.UUID
				Bytes int64
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			if in.Bytes != 0 && (in.Bytes < 1<<20 || in.Bytes > MaxUploadBytes) {
				return actions.Result{}, actions.Invalid("An upload limit is between 1 MB and 10 GB, or 0 for the standard 100 MB.")
			}
			var svc uuid.UUID
			var host string
			err := tx.QueryRow(ctx, `update domains set max_body_bytes = $3 where workspace_id = $1 and id = $2 returning service_id, host`,
				c.WorkspaceID, in.ID, in.Bytes).Scan(&svc, &host)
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
			_, _, server := where(ctx, tx, s)
			what := "the standard 100 MB"
			if in.Bytes > 0 {
				what = sizeWords(in.Bytes)
			}
			return actions.Result{
				Output:      map[string]any{"ok": true},
				Activity:    activity.Entry{Summary: "Set uploads to " + host + " to at most " + what, TargetKind: "domain", TargetID: in.ID.String()},
				AfterCommit: func() { push(context.Background(), server) },
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "workspace.set_app_domain", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ Domain string }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			domain := normalize(in.Domain)
			if domain == "" {
				if _, err := tx.Exec(ctx, `update workspaces set app_domain = null where id = $1`, c.WorkspaceID); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{Output: map[string]any{"ok": true}, Activity: activity.Entry{Summary: "Apps use temporary sslip.io addresses again", TargetKind: "workspace", TargetID: c.WorkspaceID.String()}}, nil
			}
			if !hostRE.MatchString(domain) {
				return actions.Result{}, actions.Invalid(in.Domain + " is not a domain name. Use one like apps.example.com.")
			}
			if d.Box == nil || d.Certs == nil {
				return actions.Result{}, actions.Invalid("An app domain needs the Cloudflare connector (Settings, General), for its wildcard certificate.")
			}
			if _, _, ok, err := integrations.CloudflareForFresh(ctx, tx, d.Box, c.WorkspaceID, domain, d.CloudflareURL); err != nil || !ok {
				if err != nil {
					return actions.Result{}, err
				}
				return actions.Result{}, actions.Invalid(domain + " is not in a domain connected to Cloudflare. Connect its zone in Settings, General first.")
			}
			if _, err := tx.Exec(ctx, `update workspaces set app_domain = $2 where id = $1`, c.WorkspaceID, domain); err != nil {
				return actions.Result{}, err
			}
			ws := c.WorkspaceID
			return actions.Result{
				Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: "Apps now get addresses under " + domain + " (for example web." + domain + "), with one wildcard certificate",
					TargetKind: "workspace", TargetID: ws.String()},
				AfterCommit: func() {
					d.Certs.background(func(ctx context.Context) {
						if err := d.Certs.Obtain(ctx, ws, []string{"*." + domain}); err != nil && d.Certs.Logf != nil {
							d.Certs.Logf("wildcard certificate for %s: %v", domain, err)
						}
						d.Certs.syncAppRecords(ctx)
					})
				},
			}, nil
		},
	})
}

// addedRole says what a new domain does, for Activity.
func addedRole(role, stepped string) string {
	switch role {
	case RoleMain:
		return " It is the main address; " + stepped + " sends visitors to it once it works over HTTPS."
	case RoleRedirect:
		return " It sends visitors to the main address."
	}
	return " It serves the app too."
}

// MaxUploadBytes is the largest upload limit an address may have (#726).
const MaxUploadBytes = 10 << 30

// sizeWords says a size as people read it: "250 MB", "2 GB".
func sizeWords(n int64) string {
	if n >= 1<<30 && n%(1<<30) == 0 {
		return strconv.FormatInt(n>>30, 10) + " GB"
	}
	return strconv.FormatInt(n>>20, 10) + " MB"
}

// hostShared refuses host (with path, "" for none) for part s when the host is
// on another app copy, or on any part with the same path (#2062). Parts of one
// app copy share a host when their paths differ.
func hostShared(ctx context.Context, tx pgx.Tx, ws uuid.UUID, s services.Service, host, path string) error {
	if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtext($1))`, "domain-host:"+ws.String()+":"+host); err != nil {
		return err
	}
	rows, err := tx.Query(ctx, `select s.id, s.name, s.environment_id, coalesce(d.path_prefix, '') from domains d join services s on s.id = d.service_id
		where d.workspace_id = $1 and lower(d.host) = lower($2) order by d.created_at`, ws, host)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var name, p string
		var id, env uuid.UUID
		if err := rows.Scan(&id, &name, &env, &p); err != nil {
			return err
		}
		switch {
		case env != s.EnvironmentID:
			return actions.Invalid(host + " is already on one of your other apps. One address can be shared only by parts of the same app, each with its own path.")
		case p == path && path == "" && id != s.ID:
			return actions.Invalid(host + " is already on " + name + ". To share it, give this part its own path, such as /api, with Only this path.")
		case p == path:
			return actions.Invalid(host + path + " is already on " + name + ".")
		}
	}
	return rows.Err()
}
