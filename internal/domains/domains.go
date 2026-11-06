// Own domains: adding and removing them, the proxy routes of a server (each
// app's temporary address and its own domains), the PUBLIC_URL variable, the
// pre-deploy DNS warning, and certificate state reported by the proxy.
package domains

import (
	"context"
	"encoding/json"
	"errors"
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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Domain is one own domain of a service.
type Domain struct {
	ID          uuid.UUID        `json:"id"`
	ServiceID   uuid.UUID        `json:"serviceId"`
	Host        string           `json:"host"`
	ForceHTTPS  bool             `json:"forceHttps"`
	WWWRedirect bool             `json:"wwwRedirect"`
	BasicAuth   string           `json:"basicAuthUser,omitempty"`
	PathPrefix  string           `json:"pathPrefix,omitempty"`
	Cert        *proto.CertState `json:"cert,omitempty"`
	authHash    string
}

// OfService lists a service's own domains, oldest first.
func OfService(ctx context.Context, q db.Querier, serviceID uuid.UUID) ([]Domain, error) {
	rows, err := q.Query(ctx, `select id, service_id, host, force_https, www_redirect, coalesce(basic_auth_user, ''), coalesce(basic_auth_hash, ''),
		coalesce(path_prefix, ''), cert from domains where service_id = $1 order by created_at`, serviceID)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (Domain, error) {
		var d Domain
		var cert []byte
		err := r.Scan(&d.ID, &d.ServiceID, &d.Host, &d.ForceHTTPS, &d.WWWRedirect, &d.BasicAuth, &d.authHash, &d.PathPrefix, &cert)
		if err == nil && cert != nil {
			var c proto.CertState
			if json.Unmarshal(cert, &c) == nil {
				d.Cert = &c
			}
		}
		return d, err
	})
}

// where tells a service's temporary address: its environment's name and the
// server's IP.
func where(ctx context.Context, q db.Querier, s services.Service) (env string, ip net.IP, server uuid.UUID) {
	var addr *string
	_ = q.QueryRow(ctx, `select e.name, e.server_id, sv.public_ip from environments e join servers sv on sv.id = e.server_id where e.id = $1`,
		s.EnvironmentID).Scan(&env, &server, &addr)
	if addr != nil {
		ip = net.ParseIP(*addr)
	}
	return env, ip, server
}

// Temporary is a service's temporary address, or "" if it has none (no
// port, or the server has not connected yet).
func Temporary(ctx context.Context, q db.Querier, s services.Service) string {
	if s.Kind != services.KindApp || s.Settings.Port == 0 || s.Settings.Schedule != "" {
		return ""
	}
	env, ip, _ := where(ctx, q, s)
	return TemporaryHost(s.Name, env, ip)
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
		if t := Temporary(ctx, q, s); t != "" {
			out = append(out, proto.Route{Hosts: []string{t}, Upstreams: up, ForceHTTPS: true})
		}
		own, err := OfService(ctx, q, s.ID)
		if err != nil {
			return nil, err
		}
		for _, d := range own {
			r := proto.Route{Hosts: []string{d.Host}, Upstreams: up, ForceHTTPS: d.ForceHTTPS, WWWRedirect: d.WWWRedirect, PathPrefix: d.PathPrefix}
			if d.BasicAuth != "" {
				r.BasicAuth = &proto.BasicAuth{Username: d.BasicAuth, PasswordHash: d.authHash}
			}
			out = append(out, r)
		}
	}
	return out, nil
}

// Automatic gives PUBLIC_URL: the first own domain, else the temporary address.
func Automatic(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
	own, err := OfService(ctx, q, s.ID)
	if err != nil {
		return nil, err
	}
	host := Temporary(ctx, q, s)
	if len(own) > 0 {
		host = own[0].Host
	}
	if host == "" {
		return nil, nil
	}
	return map[string]variables.Automatic{"PUBLIC_URL": {Value: "https://" + host}}, nil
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

// SaveCerts stores the certificate state a server's proxy reported.
func SaveCerts(ctx context.Context, q db.Querier, serverID uuid.UUID, certs []proto.CertState) {
	for _, c := range certs {
		b, _ := json.Marshal(c)
		_, _ = q.Exec(ctx, `update domains d set cert = $3 from services s join environments e on e.id = s.environment_id
			where d.service_id = s.id and e.server_id = $1 and lower(d.host) = lower($2)`, serverID, c.Host, b)
	}
}

var hostRE = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)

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

// RegisterActions adds domain.add and domain.remove. push sends a server
// its desired state again (after the change is saved).
func RegisterActions(reg *actions.Registry, push func(ctx context.Context, serverID uuid.UUID)) {
	reg.Register(actions.Definition{
		Name: "domain.add", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ServiceID   uuid.UUID
				Host        string
				ForceHTTPS  *bool
				WWWRedirect bool
				BasicAuth   *struct{ Username, Password string }
				PathPrefix  string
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
			id := uuid.Must(uuid.NewV7())
			_, err = tx.Exec(ctx, `insert into domains (id, workspace_id, service_id, host, force_https, www_redirect, basic_auth_user, basic_auth_hash, path_prefix)
				values ($1, $2, $3, $4, $5, $6, $7, $8, $9)`, id, c.WorkspaceID, s.ID, host, force, in.WWWRedirect, user, hash, prefix)
			if err != nil {
				if strings.Contains(err.Error(), "domains_host") {
					return actions.Result{}, actions.Invalid(host + " is already in use. A domain can belong to one service.")
				}
				return actions.Result{}, err
			}
			_, _, server := where(ctx, tx, s)
			return actions.Result{
				Output:      map[string]any{"id": id, "host": host},
				Activity:    activity.Entry{Summary: "Added " + host + " to " + s.Name + ". Its HTTPS certificate is requested when it points to the server.", TargetKind: "domain", TargetID: id.String()},
				AfterCommit: func() { push(context.Background(), server) },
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
			var host string
			err := tx.QueryRow(ctx, `select service_id, host from domains where workspace_id = $1 and id = $2`, c.WorkspaceID, in.ID).Scan(&svc, &host)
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
			if _, err := tx.Exec(ctx, `delete from domains where id = $1`, in.ID); err != nil {
				return actions.Result{}, err
			}
			_, _, server := where(ctx, tx, s)
			return actions.Result{
				Output:      map[string]any{"ok": true},
				Activity:    activity.Entry{Summary: "Removed " + host + " from " + s.Name, TargetKind: "domain", TargetID: in.ID.String()},
				AfterCommit: func() { push(context.Background(), server) },
			}, nil
		},
	})
}
