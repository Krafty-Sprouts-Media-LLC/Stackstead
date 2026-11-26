// Package devseed fills a development installation with the sample workspace
// in redesign/v6/data.js, so the dashboard has apps, servers, deployments and
// alerts to compare with the drawing. It is for local development only
// (STACKSTEAD_DEV_SEED, which the control server accepts on localhost alone).
//
// Everything a person can do goes through actions.Registry.Execute, so the one
// write path holds and Activity records it. Three kinds of fact have no
// action, because only a helper or the engine ever reports them, and the seed
// writes them the way those do: a server joining (the join endpoint), its
// samples (metrics ingest), and the history of deployments and alerts.
package devseed

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/base32"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"math"
	mrand "math/rand"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Deps are what the seed needs from a running control server.
type Deps struct {
	Pool *pgxpool.Pool
	// Reg is the full action registry: the seed never writes around it.
	Reg   *actions.Registry
	Store *tenancy.Store
	// Setup completes first-time setup when nobody has set the installation up.
	Setup   *auth.Setup
	Servers *servers.Store
	// Join is the helper port's POST /join handler.
	Join http.Handler
	// Alerts opens and resolves the sample alerts. Its Notify must be set.
	Alerts *alerts.Engine
	Now    func() time.Time
	Logf   func(string, ...any)
}

func (d Deps) logf(format string, args ...any) {
	if d.Logf != nil {
		d.Logf(format, args...)
	}
}

func (d Deps) now() time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

// seeder carries the ids made so far.
type seeder struct {
	Deps
	ws    uuid.UUID
	actor actions.Actor
	// servers by name; services and environments by "app/part" and "app".
	server map[string]uuid.UUID
	env    map[string]uuid.UUID
	proj   map[string]uuid.UUID
	svc    map[string]uuid.UUID
	// public is each app's service that answers on its address.
	public map[string]string
}

// Run loads the sample workspace once. It does nothing when the installation
// already has a workspace with projects in it, so it never touches real data.
func Run(ctx context.Context, d Deps) error {
	s := &seeder{Deps: d, server: map[string]uuid.UUID{}, env: map[string]uuid.UUID{}, proj: map[string]uuid.UUID{},
		svc: map[string]uuid.UUID{}, public: map[string]string{}}
	if err := s.workspace(ctx); err != nil {
		return err
	}
	var projects int
	if err := d.Pool.QueryRow(ctx, `select count(*) from projects`).Scan(&projects); err != nil {
		return err
	}
	if projects > 0 {
		d.logf("Dev seed: this installation already has projects, so nothing was added.")
		return nil
	}
	for _, step := range []func(context.Context) error{s.addServers, s.addApps, s.addDeployments, s.addAlerts, s.addBackups} {
		if err := step(ctx); err != nil {
			return err
		}
	}
	d.logf("Dev seed: loaded %d servers and %d apps (workspace %q).", len(sampleServers), len(sampleApps), workspaceName)
	return nil
}

// workspace finds the first workspace and its owner, or makes both through
// first-time setup.
func (s *seeder) workspace(ctx context.Context) error {
	var done bool
	if err := s.Pool.QueryRow(ctx, `select setup_completed_at is not null from instance where id = 1`).Scan(&done); err != nil {
		return err
	}
	if !done {
		token, _, err := s.Setup.EnsureToken(ctx)
		if err != nil {
			return err
		}
		pw := make([]byte, 20)
		_, _ = rand.Read(pw)
		// Nobody needs this password: the dev sign-in page signs in without one.
		u, w, err := s.Setup.Complete(ctx, token, ownerEmail, base32.StdEncoding.EncodeToString(pw), workspaceName)
		if err != nil {
			return err
		}
		s.ws, s.actor = w.ID, ownerActor(u)
		return nil
	}
	var userID uuid.UUID
	var email string
	err := s.Pool.QueryRow(ctx, `select w.id, u.id, u.email from workspaces w join memberships m on m.workspace_id = w.id and m.role = 'owner'
		join users u on u.id = m.user_id order by w.created_at, m.created_at limit 1`).Scan(&s.ws, &userID, &email)
	if err != nil {
		return fmt.Errorf("finding the workspace to seed: %w", err)
	}
	s.actor = ownerActor(tenancy.User{ID: userID, Email: email})
	return nil
}

func ownerActor(u tenancy.User) actions.Actor {
	return actions.Actor{Kind: actions.ActorPerson, UserID: u.ID, Label: u.Email, Role: tenancy.RoleOwner, InstanceAdmin: true}
}

// exec runs one action as the owner and returns its output as JSON fields.
func (s *seeder) exec(ctx context.Context, name string, in any) (map[string]any, error) {
	raw, err := json.Marshal(in)
	if err != nil {
		return nil, err
	}
	out, err := s.Reg.Execute(ctx, name, actions.Call{Actor: s.actor, WorkspaceID: s.ws, Input: raw})
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	b, err := json.Marshal(out)
	if err != nil {
		return nil, err
	}
	var m map[string]any
	_ = json.Unmarshal(b, &m)
	return m, nil
}

func idOf(m map[string]any) (uuid.UUID, error) {
	str, _ := m["id"].(string)
	return uuid.Parse(str)
}

// csr makes a certificate request, as a helper does when it joins.
func csr() (string, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return "", err
	}
	der, err := x509.CreateCertificateRequest(rand.Reader, &x509.CertificateRequest{}, key)
	if err != nil {
		return "", err
	}
	return string(pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE REQUEST", Bytes: der})), nil
}

// addServers has each sample server join the way a helper does: a join code
// from the registry, then the helper port's join endpoint.
func (s *seeder) addServers(ctx context.Context) error {
	for _, sv := range sampleServers {
		out, err := s.exec(ctx, "server.join_code.create", map[string]any{"name": sv.name})
		if err != nil {
			return err
		}
		code, _ := out["code"].(string)
		req, err := csr()
		if err != nil {
			return err
		}
		hello := s.hello(sv)
		body, _ := json.Marshal(proto.JoinRequest{Code: code, CSRPEM: req, Hello: hello})
		rec := httptest.NewRecorder()
		s.Join.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodPost, "/join", bytes.NewReader(body)))
		if rec.Code != http.StatusOK {
			return fmt.Errorf("joining %s: %d %s", sv.name, rec.Code, rec.Body.String())
		}
		var res proto.JoinResponse
		if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
			return err
		}
		id, err := uuid.Parse(res.ServerID)
		if err != nil {
			return err
		}
		s.server[sv.name] = id
		if err := s.Servers.ApplyHello(ctx, id, hello, s.now()); err != nil {
			return err
		}
		if err := s.history(ctx, sv, id); err != nil {
			return err
		}
	}
	return nil
}

func (s *seeder) hello(sv sampleServer) proto.Hello {
	return proto.Hello{AgentVersion: "dev", Hostname: sv.hostname, OS: "linux", OSVersion: "Ubuntu 24.04", Arch: sv.arch,
		CPUCount: sv.cpus, MemTotalBytes: uint64(sv.ramMB) << 20, DiskTotalBytes: uint64(sv.diskGB) << 30,
		ProtocolLevel: proto.ProtocolLevel, DockerVersion: servers.DockerCurrent}
}

// sample is one reading of a server, near its usual load.
func sample(sv sampleServer, at time.Time, r *mrand.Rand) proto.Metrics {
	wander := func(base, spread float64) float64 { return math.Max(0, base+(r.Float64()*2-1)*spread) }
	cpu := wander(sv.cpuPct, math.Max(1, sv.cpuPct*0.3))
	load := cpu / 100 * float64(sv.cpus)
	rate := uint64(wander(sv.netMBps, sv.netMBps*0.2) * (1 << 20))
	return proto.Metrics{At: at, CPUPct: cpu, MemUsedBytes: uint64(float64(sv.ramMB)*0.45) << 20,
		DiskUsedBytes: uint64(sv.diskUsedGB * (1 << 30)), Load1: load, Load5: load, Load15: load, NetRxBps: rate, NetTxBps: rate / 3}
}

// history is the last hour of samples, one a minute, as the helper reported them.
func (s *seeder) history(ctx context.Context, sv sampleServer, id uuid.UUID) error {
	r := mrand.New(mrand.NewSource(int64(len(sv.name)) * 7919)) //nolint:gosec // sample data, not security
	now := s.now()
	for i := 59; i >= 0; i-- {
		if err := metrics.Insert(ctx, s.Pool, id, sample(sv, now.Add(-time.Duration(i)*time.Minute), r)); err != nil {
			return err
		}
	}
	return nil
}

// KeepOnline has the sample servers keep reporting while the control server
// runs, so they stay online and their charts keep moving. It returns when ctx ends.
func KeepOnline(ctx context.Context, d Deps) {
	r := mrand.New(mrand.NewSource(1)) //nolint:gosec // sample data, not security
	t := time.NewTicker(15 * time.Second)
	defer t.Stop()
	last := map[uuid.UUID]time.Time{}
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		rows, err := d.Pool.Query(ctx, `select id, name from servers where removed_at is null`)
		if err != nil {
			continue
		}
		type row struct {
			id   uuid.UUID
			name string
		}
		var all []row
		for rows.Next() {
			var x row
			if rows.Scan(&x.id, &x.name) == nil {
				all = append(all, x)
			}
		}
		rows.Close()
		now := d.now()
		for _, x := range all {
			if _, err := d.Servers.Touch(ctx, x.id, now); err != nil {
				continue
			}
			if now.Sub(last[x.id]) < time.Minute {
				continue
			}
			last[x.id] = now
			for _, sv := range sampleServers {
				if sv.name == x.name {
					_ = metrics.Insert(ctx, d.Pool, x.id, sample(sv, now, r))
				}
			}
		}
	}
}

// addApps makes each app a project with a production environment, its parts
// as services, its databases, its variables and its address, all as actions.
func (s *seeder) addApps(ctx context.Context) error {
	for _, a := range sampleApps {
		p, err := s.exec(ctx, "project.create", map[string]any{"name": a.name})
		if err != nil {
			return err
		}
		pid, err := idOf(p)
		if err != nil {
			return err
		}
		s.proj[a.name] = pid
		if _, err := s.exec(ctx, "project.describe", map[string]any{"projectId": pid, "description": a.what}); err != nil {
			return err
		}
		e, err := s.exec(ctx, "environment.create", map[string]any{"projectId": pid, "name": "production", "serverId": s.server[a.server]})
		if err != nil {
			return err
		}
		eid, err := idOf(e)
		if err != nil {
			return err
		}
		s.env[a.name] = eid
		for _, part := range a.parts {
			if err := s.addPart(ctx, a, eid, part); err != nil {
				return err
			}
		}
		for _, part := range a.parts {
			if err := s.link(ctx, a, part); err != nil {
				return err
			}
		}
		for _, v := range a.vars {
			if _, err := s.exec(ctx, "variable.set", map[string]any{"environmentId": eid, "name": v.name, "value": v.value, "secret": v.secret}); err != nil {
				return err
			}
		}
		if name := s.public[a.name]; name != "" {
			if _, err := s.exec(ctx, "domain.add", map[string]any{"serviceId": s.svc[a.name+"/"+name], "host": a.address}); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *seeder) addPart(ctx context.Context, a sampleApp, env uuid.UUID, p samplePart) error {
	key := a.name + "/" + p.name
	if p.kind == kindManaged {
		out, err := s.exec(ctx, "database.create", map[string]any{"environmentId": env, "name": p.name, "engine": p.engine, "version": p.version})
		if err != nil {
			return err
		}
		id, err := idOf(out)
		s.svc[key] = id
		return err
	}
	out, err := s.exec(ctx, "service.create", map[string]any{"environmentId": env, "name": p.name, "image": p.image, "tag": p.tag})
	if err != nil {
		return err
	}
	id, err := idOf(out)
	if err != nil {
		return err
	}
	s.svc[key] = id
	settings := map[string]any{"replicas": max(p.copies, 1), "memoryBytes": int64(p.memMB) << 20}
	if p.port > 0 {
		settings["port"] = p.port
	}
	if _, err := s.exec(ctx, "service.update_settings", map[string]any{"serviceId": id, "settings": settings}); err != nil {
		return err
	}
	if p.public && s.public[a.name] == "" {
		s.public[a.name] = p.name
	}
	return nil
}

// link gives an app's part the databases Stackstead runs that it reaches. A
// plain part such as Meilisearch is not a database to link.
func (s *seeder) link(ctx context.Context, a sampleApp, p samplePart) error {
	for _, to := range p.reaches {
		if !a.managed(to) {
			continue
		}
		if _, err := s.exec(ctx, "database.link", map[string]any{"databaseId": s.svc[a.name+"/"+to], "serviceIds": []uuid.UUID{s.svc[a.name+"/"+p.name]}}); err != nil {
			return err
		}
	}
	return nil
}
