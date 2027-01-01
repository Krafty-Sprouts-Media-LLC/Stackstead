// brain serve: wires the stores, actions, API, install routes and the helper
// port together, runs the hourly metrics clean-up, and shuts down gracefully.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/airequests"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/alerts"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/apps"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/assistant"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/bucketrules"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/control"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/dbupdates"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/devseed"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/diskuse"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/github"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/install"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/machine"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/mcp"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/movecheck"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/previews"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/reach"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/registry"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/rehearsal"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/sftpaccess"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/terminals"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tlsx"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/uptime"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/web"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

// shutdownTimeout bounds how long open requests get to finish on shutdown.
const shutdownTimeout = 10 * time.Second

// pruneEvery is how often old metric samples and roll-ups are deleted.
const pruneEvery = time.Hour

// rollupEvery is how often finished minutes are rolled up for the charts.
const rollupEvery = time.Minute

// ownSampleEvery is how often the control server samples its own machine
// (#827), as often as a helper samples its server.
const ownSampleEvery = 15 * time.Second

type serveOptions struct {
	Logf func(string, ...any)
	// Ready, if set, is called with the bound dashboard and helper addresses.
	Ready func(httpAddr, helperAddr string)
	// MetricsInterval overrides how often helpers report (tests); zero means the default.
	MetricsInterval time.Duration
	// OwnLog is the control server's own log, which instance admins read
	// in the dashboard (#880); nil shows that none is kept.
	OwnLog *logkeep.Own
}

// serve runs the control server until ctx ends.
func serve(ctx context.Context, cfg config.Config, o serveOptions) error {
	logf := o.Logf
	// A machine that holds a rehearsal of a rebuild (#1307) never serves:
	// its copy would reach the live helpers, buckets and DNS.
	if rehearsal.Marked(cfg.DataDir) {
		return errors.New("this machine holds a rehearsal of a rebuild; remove it with install-control.sh --remove-rehearsal")
	}
	box, err := secrets.LoadOrCreateKey(filepath.Join(cfg.DataDir, "master.key"))
	if err != nil {
		return fmt.Errorf("master key: %w", err)
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("could not connect to the database: %w", err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		return fmt.Errorf("database update failed: %w", err)
	}
	ca, err := pki.LoadOrCreateCA(ctx, pool, box)
	if err != nil {
		return fmt.Errorf("internal certificate authority: %w", err)
	}
	moveCerts := &pki.PEMCache{CA: ca} // a moved app's new server's name for the forwarded leg (#546)
	// The installer checks HTTPS against this file instead of switching checks off.
	if err := os.WriteFile(filepath.Join(cfg.DataDir, "ca.pem"), ca.CertPEM(), 0o644); err != nil {
		return fmt.Errorf("write ca.pem: %w", err)
	}
	address, err := control.Load(ctx, pool, cfg.PublicURL)
	if err != nil {
		return fmt.Errorf("dashboard address: %w", err)
	}
	// Helpers follow the dashboard to its own domain unless the helper address
	// was fixed by hand (issue 882).
	address.SetHelper(cfg.HelperPublicURL, cfg.HelperPublicURLSet)
	store := tenancy.NewStore(pool)
	setup := auth.NewSetup(pool, store, cfg.DataDir, cfg.PublicURL, logf)
	setup.UseAddress(address.PublicURL)
	if _, _, err := setup.EnsureToken(ctx); err != nil {
		return fmt.Errorf("first-time setup: %w", err)
	}

	// Helper connections are long-lived websockets that Shutdown does not wait
	// for; deriving their context from runCtx ends them when serving stops.
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	dashReady := make(chan string, 1)
	web443, err := tlsx.New(tlsx.Options{
		Mode: cfg.TLS, HTTPAddr: cfg.HTTPAddr, HTTPSAddr: cfg.HTTPSAddr, DataDir: cfg.DataDir,
		Email: cfg.ACMEEmail, Staging: cfg.ACMEStaging, CA: ca, Hosts: address.Hosts, Logf: logf, BaseContext: runCtx,
		TrustedProxies: cfg.TrustedProxies,
		Ready: func(httpAddr, httpsAddr string) {
			if httpsAddr != "" {
				httpAddr = httpsAddr
			}
			dashReady <- httpAddr
		},
	})
	if err != nil {
		return err
	}

	reg := actions.NewRegistry(pool)
	srvStore := servers.NewStore(pool)
	fd := fleet.Deps{Pool: pool, Servers: srvStore, CA: ca, HelperPublicURL: cfg.HelperPublicURL, HelperURL: address.HelperURL, HelperOlderURLs: address.HelperLastResortURLs, Now: time.Now, MetricsInterval: o.MetricsInterval, Logf: logf}
	// The last lines of a stopped copy are masked with the part's secrets as
	// they are stored, so a secret rotated later is not left in clear (#1014).
	fd.StoppedCleaner = func(ctx context.Context, svc uuid.UUID) (func(string) string, error) {
		var ws uuid.UUID
		if err := pool.QueryRow(ctx, `select workspace_id from services where id = $1`, svc).Scan(&ws); err != nil {
			return nil, err
		}
		return variables.CleanerFor(ctx, pool, box, ws, svc)
	}
	// The deploy engine takes the helper messages the hub does not handle
	// itself; it is made right after the hub, before any helper connects.
	var engine *deploys.Engine
	var tunnels *fleet.Tunnels
	var terms *terminals.Manager
	var rollout *fleet.Rollout
	fd.OnMessage = func(ctx context.Context, id uuid.UUID, env proto.Envelope) {
		if engine != nil {
			engine.HandleMessage(ctx, id, env)
		}
	}
	// Files transfers (downloads, uploads) arrive as frames on their own ids.
	filesStreams := filesvc.NewStreams()
	// What SFTP containers say, for Activity (#815).
	sftpRec := &sftpaccess.Recorder{Pool: pool, Logf: logf}
	fd.OnFrame = func(id uuid.UUID, stream uint32, p []byte) {
		switch {
		case stream >= proto.FilesStreamBase:
			filesStreams.Frame(id, stream, p)
		case stream >= proto.TermStreamBase && stream < proto.CopyStreamBase:
			if terms != nil {
				terms.Frame(id, stream, p)
			}
		case tunnels != nil:
			tunnels.Frame(id, stream, p)
		}
	}
	// A helper whose connection ended took its terminals and tunnels with
	// it (#1138: tunnel places are freed now, not after the idle timer).
	fd.OnGone = func(id uuid.UUID) {
		if terms != nil {
			terms.ServerGone(id)
		}
		if tunnels != nil {
			tunnels.ServerGone(id)
		}
	}
	// Helper connections the port turns away are said in the log and on
	// their server's page (#1138).
	helperRefusals := fleet.NewRefusals(logf, time.Now)
	// Visitors' reach is checked right after a helper connects (issue 455).
	var reacher *reach.Checker
	// A helper that connects is asked again for the quiet times it may
	// still hold for moves that ended (#546, #1433 review).
	var movesBack atomic.Pointer[backups.Deps]
	// And for the output people are watching on it (#2296).
	var watched atomic.Pointer[fleet.Logs]
	fd.OnHello = func(id uuid.UUID) {
		if l := watched.Load(); l != nil {
			go l.HelperBack(runCtx, id)
		}
		if reacher != nil {
			reacher.Kick(id)
		}
		if d := movesBack.Load(); d != nil {
			d.HelperBack(id)
		}
	}
	// A server that connects from a new address takes its DNS records along (#1082).
	var dnsRecords *domains.Certs
	fd.OnAddress = func(uuid.UUID) {
		if dnsRecords != nil {
			go dnsRecords.SyncRecords(runCtx)
		}
	}
	hub := fleet.NewHub(fd)
	// A server's helper that is connected and cannot do MariaDB and MySQL
	// parts' jobs: no such part is made or deployed there (#1463 item 5).
	helperRunsMySQL := func(server uuid.UUID) (known, can bool) {
		h, ok := hub.Hello(server)
		return ok, ok && h.RunsMySQLParts()
	}
	databases.HelperRunsMySQL = helperRunsMySQL
	databases.HelperRunsClickHouse = func(server uuid.UUID) (known, can bool) {
		h, ok := hub.Hello(server)
		return ok, ok && h.RunsClickHouseParts()
	}
	tunnels = fleet.NewTunnels(hub)
	terms = terminals.New(pool, hub)
	terms.Logf = logf
	terms.Box = box
	// The control server's own machine: named in its settings once it runs
	// apps, or said by the helper that found the control server there (#1445).
	onControlMachine := func(server uuid.UUID) bool {
		if cfg.LocalServerID != uuid.Nil && server == cfg.LocalServerID {
			return true
		}
		h, ok := hub.Hello(server)
		return ok && h.ControlMachine
	}
	terms.ControlMachine = onControlMachine
	terms.Register(reg)
	logs := fleet.NewLogs(hub)
	watched.Store(logs)
	// Helpers update themselves to this version, in stages (#52).
	helperSums := agentSums(cfg.DataDir)
	rollout = &fleet.Rollout{
		Target: func() (string, map[string]string) { return Version, helperSums },
		URL: func(arch string) string {
			return strings.TrimRight(address.HelperURL(), "/") + "/downloads/agent/linux/" + arch
		},
		URLOn: func(host, arch string) string {
			if u := address.HelperURLOn(host); u != "" {
				return strings.TrimRight(u, "/") + "/downloads/agent/linux/" + arch
			}
			return ""
		},
		Helpers: hub.Helpers,
		Send: func(id uuid.UUID, u proto.Update) error {
			return hub.Send(context.Background(), id, proto.TypeUpdate, u)
		},
		Record: fleet.RecordUpdates(pool, logf),
	}
	fleet.RegisterRolloutActions(reg, rollout)
	go rollout.Run(runCtx.Done())
	behind := sharedProxy(cfg, address)
	// Certificates through DNS (the Cloudflare connector); Push is set once the engine exists.
	certs := &domains.Certs{Pool: pool, Box: box, Issuer: domains.ACME{DataDir: cfg.DataDir, Email: cfg.ACMEEmail, Staging: cfg.ACMEStaging}, Logf: logf}
	// One GitHub client and one access (the app and its tokens) for the
	// pipeline and the webhook.
	ghClient := github.NewClient(cfg.GitHubURL)
	ghAccess := &github.Access{Pool: pool, Box: box, Client: ghClient}
	// Registry logins: the saved ones, and for ghcr.io the GitHub App's
	// installation token when none is saved (Build on GitHub, #1800).
	logins := registry.Logins{Box: box, GitHub: ghAccess}
	// Where GitHub sends the app's pushes: read as the server starts, never
	// changed then (a rehearsal holds the live key); changed only when this
	// server changes its own address (#1657).
	ghFollow := &github.Follower{Pool: pool, Box: box, Client: ghClient, PublicURL: address.PublicURL, Previous: address.PublicURL(), Logf: logf}
	go (&github.HookWatch{Pool: pool, Box: box, Client: ghClient, Logf: logf}).Run(runCtx)
	// The backups' handle on helpers' reports of sending database changes,
	// set once the backups are made below.
	var walDeps atomic.Pointer[backups.Deps]
	// The values Stackstead fills in for a part: used by deploys and by the
	// variables list, so the list shows what a deploy would set (#909).
	automatic := func(ctx context.Context, q db.Querier, s services.Service) (map[string]variables.Automatic, error) {
		out, err := databases.Automatic(box)(ctx, q, s)
		if err != nil {
			return nil, err
		}
		public, err := domains.Automatic(ctx, q, s)
		if err != nil {
			return nil, err
		}
		if out == nil {
			out = map[string]variables.Automatic{}
		}
		maps.Copy(out, public)
		// The workspace's mail, for a part with the switch on (Phase 10).
		appMail, err := notify.AppMailAutomatic(box)(ctx, q, s)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, appMail)
		// PORT and STACKSTEAD_APP, _PART and _ENVIRONMENT (the app standard).
		standard, err := services.StandardVariables(ctx, q, s)
		if err != nil {
			return nil, err
		}
		maps.Copy(out, standard)
		return out, nil
	}
	// Each linked app's own database user; made below, once the engine is
	// there to send its jobs. A deploy makes a MariaDB or MySQL app's user
	// before the app starts (#96).
	var dbUsers *databases.Users
	engine, err = deploys.NewEngine(ctx, deploys.EngineDeps{Pool: pool, Box: box, Hub: hub, Logf: logf, Connected: hub.Connected, ControlMachine: onControlMachine, Dashboard: behind.route,
		DBUsers: func(ctx context.Context, ws, app uuid.UUID, deploying []uuid.UUID) (bool, error) {
			if dbUsers == nil {
				return false, nil
			}
			return dbUsers.MakeForApp(ctx, ws, app, deploying...)
		},
		PreviewWalls: func(server uuid.UUID) bool { h, ok := hub.Hello(server); return ok && h.HasPreviewWalls() },
		PGVector:     func(server uuid.UUID) bool { h, ok := hub.Hello(server); return ok && h.MakesPGVector() },
		// SFTP to one volume (#815): what each server answers it for.
		SFTP: func(ctx context.Context, q db.Querier, server uuid.UUID) ([]proto.SFTPAccess, error) {
			return sftpaccess.ForServer(ctx, q, box, server, time.Now())
		},
		PreviewBuilder: func(server uuid.UUID) bool {
			h, ok := hub.Hello(server)
			return ok && h.HasPreviewBuilder()
		},
		// Builds are also pushed to the registry set to take them, if any.
		BuildPush: integrations.PushTarget(box),
		GitHub: &deploys.GitHub{Client: ghClient, Tokens: ghAccess,
			Slug: func(ctx context.Context) string {
				if app, err := ghAccess.App(ctx); err == nil {
					return app.Slug
				}
				return ""
			},
			// The deployment's page in the dashboard (the pipeline screen).
			DetailsURL: func(ws, dep uuid.UUID) string {
				return strings.TrimRight(address.PublicURL(), "/") + "/w/" + ws.String() + "/deployments/" + dep.String()
			},
		},
		Auth: func(ctx context.Context, q db.Querier, ws uuid.UUID, image string) (*proto.RegistryAuth, error) {
			return logins.For(ctx, q, ws, image)
		},
		// Where each database that keeps every change sends it (Phase 9
		// point-in-time): its storage and the key wrapped to its server.
		Archive: (&backups.Deps{Pool: pool, Box: box, Logf: logf}).ArchiveFor,
		// A moment before each release step (Phase 9 point-in-time, task 4).
		Moment: func(ctx context.Context, ws uuid.UUID, db services.Service, name string) error {
			bd := walDeps.Load()
			if bd == nil {
				return errors.New("the control server is still starting")
			}
			_, err := bd.NameMoment(ctx, bd.Pool, actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead"}, ws, db.ID, name, true)
			return err
		},
		BackupFirst: func(ctx context.Context, ws, db uuid.UUID) error {
			bd := walDeps.Load()
			if bd == nil {
				return errors.New("the control server is still starting")
			}
			return bd.BackupBeforeUpdate(ctx, ws, db)
		},
		Checks:    []deploys.Check{registry.ImageCheck(registry.ClientFromEnv(), box, ghAccess), domains.DNSWarnings(net.DefaultResolver), mailStoppedCheck, deploys.MySQLHelperCheck(helperRunsMySQL)},
		Automatic: automatic,
		// Every app part gets the dashboard's address as it is now, so a
		// change of address reaches each at its next deploy (#1689).
		PanelURL: address.PublicURL,
		Routes:   domains.Routes,
		Certs: func(ctx context.Context, q db.Querier, id uuid.UUID) ([]proto.CertBundle, error) {
			return certs.Bundles(ctx, q, id)
		},
		// A moved app's addresses, forwarded from the server it left to
		// the one it moved to, checked against Stackstead's own authority
		// (#546).
		Forwards: func(ctx context.Context, q db.Querier, id uuid.UUID) ([]proto.Route, []proto.CertBundle, error) {
			now := time.Now()
			routes, err := domains.MoveForwards(ctx, q, id, now)
			if err != nil {
				return nil, nil, err
			}
			for i := range routes {
				routes[i].Forward.CAPEM = string(ca.CertPEM())
			}
			here, err := domains.MovedTo(ctx, q, id, now)
			if err != nil || !here {
				return routes, nil, err
			}
			name := domains.MoveServerName(id)
			cert, key, err := moveCerts.Get(name)
			if err != nil {
				return nil, nil, err
			}
			return routes, []proto.CertBundle{{Hosts: []string{name}, CertPEM: cert, KeyPEM: key}}, nil
		},
		OnActual: func(ctx context.Context, id uuid.UUID, a proto.Actual) {
			// A main address that started or stopped working over HTTPS
			// changes where the app's other addresses send visitors (#1089).
			if domains.SaveCerts(ctx, pool, id, a.Certs) {
				if err := engine.PushDesired(ctx, id, nil); err != nil {
					logf("routes after a certificate change on %s: %v", id, err)
				}
			}
			if a.CaddyVersion != "" {
				_, _ = pool.Exec(ctx, `update servers set caddy_version = $2 where id = $1 and caddy_version is distinct from $2`, id, a.CaddyVersion)
			}
			_ = srvStore.SaveCacheUsed(ctx, id, a.CacheUsedBytes)
			if bd := walDeps.Load(); bd != nil && len(a.WAL) > 0 {
				bd.WALReport(ctx, id, a)
			}
		},
		OnMessage: func(ctx context.Context, id uuid.UUID, env proto.Envelope) {
			tunnels.Handle(ctx, id, env)
			filesStreams.Handle(ctx, id, env)
			terms.Handle(ctx, id, env)
			logs.Handle(ctx, id, env)
			sftpRec.Handle(ctx, id, env)
			if env.Type == proto.TypeUpdateResult {
				var r proto.UpdateResult
				if json.Unmarshal(env.Body, &r) == nil {
					rollout.Result(id, r)
				}
			}
		},
		Digest: func(ctx context.Context, ws uuid.UUID, image string) (string, error) {
			auth, err := logins.For(ctx, pool, ws, image)
			if err != nil {
				return "", err
			}
			return registry.ClientFromEnv().Digest(ctx, image, auth)
		},
		AppImage: apps.AppImage,
		ImageDigest: func(ctx context.Context, ws uuid.UUID, image string) (string, bool, error) {
			auth, err := logins.For(ctx, pool, ws, image)
			if err != nil {
				return "", false, err
			}
			digest, err := registry.ClientFromEnv().Digest(ctx, image, auth)
			if errors.Is(err, registry.ErrNotFound) {
				return "", false, nil
			}
			return digest, err == nil, err
		},
	})
	if err != nil {
		return err
	}
	// Every helper gets its desired state built afresh when it next connects:
	// the control server's own setup may have changed while it was down
	// (for example the dashboard moving behind the shared proxy, or back).
	if _, err := pool.Exec(ctx, `update servers set desired_revision = desired_revision + 1 where removed_at is null`); err != nil {
		return err
	}
	certs.Push = func(ctx context.Context, id uuid.UUID) {
		if err := engine.PushDesired(ctx, id, nil); err != nil {
			logf("could not update server %s: %v", id, err)
		}
	}
	dnsRecords = certs
	go certs.Loop(runCtx)
	// What fills each server's disk, measured once a day and when looked at (#2521, #2524).
	disk := &diskuse.Keeper{Pool: pool, Jobs: engine, Connected: hub.Connected, Now: time.Now, Logf: logf}
	go disk.Loop(runCtx)
	// Previews follow their pull requests (#1306): each nudged one is read
	// from GitHub, and waiting ones move on when there is room.
	go (&previews.Engine{Pool: pool, Pull: ghAccess.Pull, Box: box, Gone: func(ctx context.Context, server uuid.UUID) error {
		// Its app-domain DNS records go too: the record sync removes those
		// of parts that are gone.
		if dnsRecords != nil {
			go dnsRecords.SyncRecords(context.WithoutCancel(ctx))
		}
		return engine.PushDesired(ctx, server, nil)
	}, Deploy: engine.DeployPreview,
		// Each pull request is told how its preview goes in one comment, and
		// each repository's open pull requests are listed once a day.
		Comment: ghAccess.PreviewComment, Open: ghAccess.OpenPulls,
		DetailsURL: func(ws, dep uuid.UUID) string {
			return strings.TrimRight(address.PublicURL(), "/") + "/w/" + ws.String() + "/deployments/" + dep.String()
		},
		Logf: logf}).Run(runCtx)
	watcher := &registry.Watcher{Pool: pool, Box: box, Client: registry.ClientFromEnv(), Deploy: engine.Deploy, Logf: logf}
	go watcher.Run(runCtx)
	// Newer database versions within their major, once a day (#710).
	go (&dbupdates.Checker{Pool: pool, Box: box, Registry: registry.ClientFromEnv(), Logf: logf}).Loop(runCtx)
	obtain := web443.Obtain
	if behind.on() {
		obtain = func(ctx context.Context, host string) error { return behind.obtain(ctx, engine, host) }
	}
	engine.RegisterActions(reg)
	// Moves from Dokploy: the target server's helper copies, one move at a
	// time per workspace.
	moves := &importer.Runner{Pool: pool, Jobs: engine, Engine: engine, Box: box, Logf: logf,
		Push:       func(ctx context.Context, server uuid.UUID) error { return engine.PushDesired(ctx, server, nil) },
		MoveRecord: certs.MoveRecord}
	moves.Recover(ctx) // moves a restart interrupted
	go moves.WatchDNS(runCtx, net.DefaultResolver)
	// The MCP call log keeps 90 days, and so do the assistant's
	// conversations after their last message.
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if err := mcp.Prune(runCtx, pool, time.Now()); err != nil {
				logf("mcp: pruning the call log: %v", err)
			}
			if err := assistant.Prune(runCtx, pool, time.Now()); err != nil {
				logf("assistant: pruning conversations: %v", err)
			}
			// The sending domains' mail records: looked up, never changed.
			if err := notify.CheckAllRecords(runCtx, pool, net.DefaultResolver, time.Now()); err != nil && runCtx.Err() == nil {
				logf("notify: looking up the mail records: %v", err)
			}
			select {
			case <-runCtx.Done():
				return
			case <-t.C:
			}
		}
	}()
	servers.RegisterActions(reg, servers.ActionDeps{
		Store: srvStore, CA: ca, PublicURL: cfg.PublicURL, PublicURLFunc: address.PublicURL,
		HelperPublicURL: cfg.HelperPublicURL, HelperURLFunc: address.HelperURL, OnRemove: hub.Disconnect,
		Connected: hub.Connected, ClearBuildCache: engine.ClearBuildCache,
		RestartProxy: engine.RestartProxy, ClearDisk: engine.DiskClear,
		UnusedVolumes: engine.UnusedVolumes, RemoveVolumes: engine.RemoveVolumes,
		OnProxyRestarted: func(id uuid.UUID) {
			if reacher != nil {
				reacher.Kick(id)
			}
		},
		// New limits reach the helper with its next desired state, which
		// recreates its builder once no build runs.
		OnBuildLimits: func(id uuid.UUID) {
			if err := engine.PushDesired(ctx, id, nil); err != nil {
				logf("could not send new build limits to server %s: %v", id, err)
			}
		},
		OnTerminalsOff: terms.ServerOff,
	})
	// SFTP to one volume (#815, decision 0021): ended after 7 days; its
	// sign-ins and changes recorded.
	sftpPush := func(ctx context.Context, server uuid.UUID) {
		if err := engine.PushDesired(ctx, server, nil); err != nil {
			logf("sftp: could not send server %s what it runs: %v", server, err)
		}
	}
	// Its actions are registered with the Files tab's (internal/api).
	go sftpaccess.Run(runCtx, pool, sftpRec, sftpPush, logf)
	control.RegisterActions(reg, control.Deps{
		Address: address, Resolver: net.DefaultResolver, OurIPs: ourIPs(cfg, address), Obtain: obtain,
		// Connected helpers are told the new helper address (issue 882), and
		// GitHub where to send the app's pushes (#1657).
		OnMoved: func() { hub.AnnounceAddress(); ghFollow.Moved() },
	})
	// Backups (Phase 4): helpers run them; the control server orchestrates
	// and never holds the backup key.
	notifyDeps := &notify.Deps{Pool: pool, Box: box, Senders: notify.DefaultSenders(), Now: time.Now, Logf: logf, URL: address.PublicURL,
		Probe: notify.ProbePorts, Resolver: net.DefaultResolver}
	alertEngine := &alerts.Engine{Pool: pool, Notify: notifyDeps, Now: time.Now, Logf: logf}
	// A channel that cannot deliver opens its own alert (notify never imports alerts).
	notifyDeps.Trouble, notifyDeps.Fine = alertEngine.ChannelTrouble, alertEngine.ChannelFine
	notifyDeps.SecurityUndelivered = alertEngine.SecurityUndelivered
	// What an AI asked for: one that ran when this server stopped has ended,
	// and one nobody decided ends after a week.
	aiAsks := &airequests.Deps{Pool: pool, Box: box, Logf: logf, Settled: func(ctx context.Context, r airequests.Request) {
		alerts.AISettled(ctx, alertEngine, r.WorkspaceID, r.ID, "The request of "+r.Who()+" was "+r.How()+": "+r.Title+".")
	}}
	if err := aiAsks.Recover(runCtx); err != nil {
		logf("airequests: ending what a restart cut short: %v", err)
	}
	// "Assistant paused" ends when the month turns, asked or not.
	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if err := aiAsks.Expire(runCtx); err != nil && runCtx.Err() == nil {
				logf("airequests: ending old requests: %v", err)
			}
			if err := assistant.RecheckCaps(runCtx, pool, time.Now(), &alerts.Assistant{E: alertEngine}); err != nil && runCtx.Err() == nil {
				logf("assistant: rechecking the spending caps: %v", err)
			}
			select {
			case <-runCtx.Done():
				return
			case <-t.C:
			}
		}
	}()
	go notifyDeps.Run(runCtx)
	gate := &alerts.Gate{Pool: pool, E: alertEngine}
	rules := &alerts.Rules{E: alertEngine, Actual: engine.Actual, Gate: gate, Started: time.Now()}
	engine.Watch(rules)
	go alerts.Run(runCtx, gate, rules, logf)
	reacher = &reach.Checker{Pool: pool, Alerts: alertEngine, Gate: gate, Actual: engine.Actual, Logf: logf}
	go reacher.Run(runCtx)
	go uptime.Run(runCtx, pool, &uptime.Prober{Pool: pool, Alerts: alertEngine, Gate: gate, Cause: rules.SiteCause}, logf)
	moveChecker := &movecheck.Checker{Pool: pool, Jobs: engine, Hello: hub.Hello}
	backupDeps := &backups.Deps{Pool: pool, Box: box, Jobs: engine, Online: hub.Connected, ConnectedSince: hub.ConnectedSince, Now: time.Now, Logf: logf,
		Notify: &alerts.Backups{E: alertEngine}, Actual: engine.Actual, CopyImage: engine.CopyRunning, MayDeploy: engine.MayDeploy, MayDeployServer: engine.MayDeployServer,
		CheckMove: moveChecker.Check, MoveStorageOK: moveChecker.StorageOK, SyncDNS: func(context.Context) { certs.SyncSoon() },
		Push: func(ctx context.Context, server uuid.UUID) error { return engine.PushDesired(ctx, server, nil) },
		Deploy: func(ctx context.Context, ws uuid.UUID, actor actions.Actor, ids []uuid.UUID) error {
			// A restore's volume switch, deployed like any change; it waits
			// for the deploy to end, because what follows depends on it.
			dep, err := engine.Deploy(ctx, deploys.Request{WorkspaceID: ws, ServiceIDs: ids, IncludeStaged: true,
				Trigger: deploys.TriggerRestore, Actor: actor})
			if err != nil {
				return err
			}
			for deadline := time.Now().Add(30 * time.Minute); time.Now().Before(deadline); time.Sleep(2 * time.Second) {
				var status, reason string
				if err := pool.QueryRow(ctx, `select status, coalesce(reason, '') from deployments where id = $1`, dep).Scan(&status, &reason); err != nil {
					return err
				}
				switch status {
				case "succeeded":
					return nil
				case "failed", "cancelled":
					return fmt.Errorf("the deploy %s: %s", status, reason)
				}
			}
			return fmt.Errorf("the deploy did not finish within 30 minutes")
		},
		// A conversion's or an import's apps (#1463 item 31): each starts
		// again as it runs now with its variables read again, so the new
		// database's link reaches it and nothing staged goes live with it.
		// The caller says what the deploy was for (#1865).
		DeployLive: func(ctx context.Context, ws uuid.UUID, _ actions.Actor, ids []uuid.UUID, label string) error {
			var errs []error
			for _, id := range ids {
				if err := engine.RestartWithVariables(ctx, ws, id, label); err != nil {
					errs = append(errs, err)
				}
			}
			return errors.Join(errs...)
		}}
	// Its jobs take the server's backup slot with limits, before anything else holds the Deps (#1950).
	backupDeps.WithSlots()
	walDeps.Store(backupDeps)
	movesBack.Store(backupDeps)
	// The control server's own hourly backup, with restic run on this machine.
	platform := &backups.Platform{Pool: pool, Box: box, DataDir: cfg.DataDir, MasterKeyPath: filepath.Join(cfg.DataDir, "master.key"),
		Restic: (&backups.LocalRestic{Dir: filepath.Join(cfg.DataDir, "tools")}).Run, Dump: backups.PgDump(cfg.DatabaseURL),
		Now: time.Now, Logf: logf, Notify: &alerts.Backups{E: alertEngine}, Expiry: bucketrules.Check,
		PutMap: bucketrules.PutFiles, Version: Version}
	// A backup key change waits for a control server backup taken after its
	// switch, and tells the workspace's owners as it goes (#251).
	backupDeps.PlatformBackUp = func(ctx context.Context) error { return platform.BackUp(ctx, "key-change") }
	backupDeps.TellOwners = func(ctx context.Context, q db.Querier, ws uuid.UUID, m notify.Message) error {
		_, err := notifyDeps.TellWorkspaceOwners(ctx, q, ws, m)
		return err
	}
	go backups.NewScheduler(backupDeps).Run(runCtx)
	go platform.Run(runCtx)
	// Changes to a database that ran out (15 minutes, or the page closed) end.
	go databases.EndRunOut(runCtx, pool, reg, databases.StopChangesWith(engine), logf)
	// Each linked app its own database user, proved once an hour.
	dbUsers = &databases.Users{Pool: pool, Box: box, Reg: reg, Jobs: engine, Alerts: alertEngine, Restart: engine, Logf: logf}
	go dbUsers.Run(runCtx)
	// Major versions: tried on a copy, upgraded, gone back; leftovers of a
	// restart undone; old data removed after 7 days.
	dbUpgrades := &databases.Upgrades{Pool: pool, Rehearse: backupDeps, Upgrade: backupDeps, Users: dbUsers, Logf: logf}
	go func() {
		dbUpgrades.CleanLeftovers(runCtx)
		dbUpgrades.Run(runCtx)
	}()
	// An undone conversion whose old part could not be made writable is
	// asked again every minute: its apps wait on it (#1463 item 41).
	go func() {
		t := time.NewTicker(time.Minute)
		defer t.Stop()
		for {
			select {
			case <-runCtx.Done():
				return
			case <-t.C:
			}
			if err := backupDeps.RetryWritable(runCtx); err != nil {
				logf("managed database conversions: %v", err)
			}
		}
	}()
	// Make it a managed database (#96): a conversion a restart cut short is
	// undone (or finished, once switched); old parts go after 30 days.
	go func() {
		backupDeps.ConvertLeftovers(runCtx)
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			if err := backupDeps.CleanConverted(runCtx, time.Now()); err != nil {
				logf("managed database conversions: %v", err)
			}
			select {
			case <-runCtx.Done():
				return
			case <-t.C:
			}
		}
	}()
	// A Compose import's MariaDB or MySQL database (#96): the look for data
	// an earlier run of the stack left, and its copy. One a restart cut
	// short is held stopped; new ones start within seconds.
	go func() {
		backupDeps.ImportLeftovers(runCtx)
		t := time.NewTicker(5 * time.Second)
		defer t.Stop()
		for {
			backupDeps.StartImports(runCtx)
			select {
			case <-runCtx.Done():
				return
			case <-t.C:
			}
		}
	}()
	// The control server updating itself (design 2026-11-20): the hourly
	// check of the release bucket, starting an update (backing Stackstead up
	// first) and the automatic window. The router registers the actions.
	// A finished (or undone) update is reported once, as soon as its result
	// appears: it is written after this server has restarted.
	go update.WatchResults(runCtx, pool, update.DefaultResultPath, filepath.Join(cfg.DataDir, "updates"), 15*time.Second, logf)
	updates := &update.Checker{Pool: pool, Box: box, Running: Version, Keys: update.TrustedKeys, Now: time.Now, Logf: logf}
	updater := &update.Starter{Checker: updates, Registry: reg,
		Dir: filepath.Join(cfg.DataDir, "updates"), RequestDir: filepath.Join(cfg.DataDir, "update-requests"),
		Backup:   func(ctx context.Context) error { return platform.BackUp(ctx, "update") },
		Recent:   func(ctx context.Context) (bool, error) { return platform.BackedUpWithin(ctx, update.RecentBackup) },
		NoBackup: func(err error) bool { return errors.Is(err, backups.ErrNoPlatformBackup) },
		// Deploys an update would cut short (#1741).
		Deploying: func(ctx context.Context) (int, error) {
			var n int
			err := pool.QueryRow(ctx, `select count(*) from deployments where status in ('queued', 'running', 'waiting')`).Scan(&n)
			return n, err
		}}
	go updates.Run(runCtx, func(ctx context.Context, _ update.State) {
		if _, why := updater.MaybeAuto(ctx, time.Now(), platform.Configured); why != "" {
			logf("automatic update: %s", why)
		}
	})
	// The window is tried again every few minutes while it is open, so
	// deploys running at the hourly check do not skip it (#1753).
	go updater.RunAuto(runCtx, platform.Configured, logf)
	// The control server measures its own machine like a helper measures a server (#827).
	ownMachine := machine.NewSampler("")
	// Facts are read at most once in 10 s, however many pages ask.
	controlMachine := &api.ControlMachine{Facts: machine.CachedFacts(ownMachine.Facts, 10*time.Second, time.Now), Samples: &metrics.Control{}}
	mux := api.NewRouter(api.Deps{
		ControlMachine: controlMachine,
		DBUsers:        dbUsers, DBUpgrades: dbUpgrades, Automatic: engine.Automatic, // the engine's: with the panel's address (#1689)
		Imports: moves,
		Pool:    pool, Store: store, Sessions: auth.NewSessions(pool), TOTP: auth.NewTOTP(box, pool), Box: box,
		Limiter: auth.NewLimiter(5, 15*time.Minute, time.Now), Setup: setup, Actions: reg, Servers: srvStore,
		PublicURL: cfg.PublicURL, PublicURLFunc: address.PublicURL, Control: address, HelperLink: helperLink(hub), HelperAnswersIn: hub.AnswersIn, HelperMoveDamaged: func(id uuid.UUID) string {
			// The latest report, which a "move end" clears; the hello only until one comes.
			if a, ok := engine.Actual(id); ok {
				return a.MoveDamaged
			}
			if h, ok := hub.Hello(id); ok && h.MoveLease != nil {
				return h.MoveLease.Damaged
			}
			return ""
		}, ControlMachineServer: onControlMachine, HelperRefused: helperRefused(pool, helperRefusals), TLSMode: string(cfg.TLS), DevSignIn: cfg.DevSignIn,
		Secure: cfg.TLS.SecureCookies(), SecureFunc: func() bool { return cfg.TLS.SecureCookiesFor(address.PublicURL()) }, Now: time.Now, Logf: logf, Engine: engine, Backups: backupDeps, Notify: notifyDeps, Alerts: alertEngine, Gate: gate, Platform: platform, Tunnels: tunnels, Terminals: terms, Certs: certs, Logs: logs, LogJobs: engine, Disk: disk, Moves: moveChecker, OwnLog: o.OwnLog, OwnSecrets: ownSecrets(cfg), Files: &filesvc.Transport{Jobs: engine, Starter: engine, Hub: hub, Streams: filesStreams}, FilesUploadMax: cfg.FilesUploadMax, HelperUpdates: rollout,
		Updates: updates, Updater: updater, UpdateBackupSet: platform.Configured,
		Assistant: &assistant.Runner{Providers: assistant.NewProvider, Now: time.Now},
		GitHubURL: cfg.GitHubURL, GitHubClient: ghClient, GitHubHandler: engine,
		// Add an app proposes an image's own port (issue 454), read for the
		// platform of the server it runs on, or any the image offers (#1924).
		ImagePorts: func(ctx context.Context, ws uuid.UUID, image, platform string) ([]int, error) {
			auth, err := logins.For(ctx, pool, ws, image)
			if err != nil {
				return nil, err
			}
			return registry.ClientFromEnv().Ports(ctx, image, auth, platform)
		},
		// Add an app from an image reads the same registry, with its folders too (#192).
		ImageConfig: func(ctx context.Context, ws uuid.UUID, image, platform string) (registry.ImageConfig, error) {
			auth, err := logins.For(ctx, pool, ws, image)
			if err != nil {
				return registry.ImageConfig{}, err
			}
			return registry.ClientFromEnv().Config(ctx, image, auth, platform)
		},
	})
	// Expired sessions, invites and password links are cleared hourly (issue 46).
	go auth.RunSweeper(runCtx, pool, logf)
	if cfg.DevSeed {
		seed := devseed.Deps{Pool: pool, Reg: reg, Store: store, Setup: setup, Servers: srvStore,
			Join: fleet.JoinHandler(fd), Alerts: alertEngine, Now: time.Now, Logf: logf}
		if err := devseed.Run(ctx, seed); err != nil {
			return fmt.Errorf("dev seed: %w", err)
		}
		go devseed.KeepOnline(runCtx, seed)
	}
	inst := install.LiveHandler(address.PublicURL, cfg.DataDir, ca)
	mux.Handle("GET /install.sh", inst)
	mux.Handle("GET /install-control.sh", inst)
	mux.Handle("GET /install-cli.sh", inst)
	mux.Handle("GET /ca.pem", inst)
	mux.Handle("GET /downloads/", inst)
	// Everything else is the dashboard; its handler answers /api paths with a JSON 404.
	mux.Handle("/", web.Handler())

	helperTLS, err := ca.HelperPortTLSFor(address.HelperHosts)
	if err != nil {
		return fmt.Errorf("helper port certificate: %w", err)
	}
	helperMux := http.NewServeMux()
	helperMux.Handle("POST /join", fleet.JoinHandler(fd))
	helperMux.Handle("GET /connect", hub.ConnectHandler())
	helperMux.Handle("GET /downloads/", inst) // helpers fetch updates over their pinned connection
	helperLn, err := net.Listen("tcp", cfg.HelperAddr)
	if err != nil {
		return fmt.Errorf("could not listen on %s for helpers: %w", cfg.HelperAddr, err)
	}
	// Limits on the helper port (#47): connections in all and per address,
	// and how long a request may take to arrive or a kept-alive connection
	// may sit idle. A helper's WebSocket is not affected once open (the
	// server clears its deadlines when it takes the connection over), and
	// downloads have no write limit, as a slow server must still update.
	helperLn = fleet.LimitListener(helperLn, fleet.HelperConnsTotal, fleet.HelperConnsPerAddr, helperRefusals.Note)
	helper := &http.Server{
		Handler: helperMux, TLSConfig: helperTLS, ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, IdleTimeout: 2 * time.Minute,
		BaseContext: func(net.Listener) context.Context { return runCtx },
	}

	errc := make(chan error, 2)
	go func() { errc <- web443.Serve(runCtx, mux) }()
	go func() { errc <- helper.ServeTLS(helperLn, "", "") }()
	go prune(runCtx, pool, logf)
	go sampleSelf(runCtx, pool, ownMachine, controlMachine.Samples, logf)

	var dashAddr string
	select {
	case dashAddr = <-dashReady:
	case err := <-errc:
		_ = helperLn.Close()
		return err
	}
	logf("Dashboard at %s (listening on %s, HTTPS: %s); helpers connect to %s (%s)",
		address.PublicURL(), dashAddr, cfg.TLS, helperLn.Addr(), address.HelperURL())
	if cfg.DevSignIn {
		logf("Local development: the sign-in page offers signing in as the first instance admin without a password (STACKSTEAD_DEV_SIGNIN).")
	}
	if o.Ready != nil {
		o.Ready(dashAddr, helperLn.Addr().String())
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errc:
	}
	stop()
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutErr := helper.Shutdown(sctx)
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	// The dashboard server shuts itself down when runCtx ends; wait for it.
	select {
	case err := <-errc:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			shutErr = errors.Join(shutErr, err)
		}
	case <-sctx.Done():
	}
	return shutErr
}

// ourIPs returns this server's public addresses: STACKSTEAD_PUBLIC_IP if set,
// otherwise whatever the current dashboard address resolves to.
func ourIPs(cfg config.Config, address *control.Address) func(context.Context) ([]net.IP, error) {
	return func(ctx context.Context) ([]net.IP, error) {
		if cfg.PublicIP != nil {
			return []net.IP{cfg.PublicIP}, nil
		}
		found, err := net.DefaultResolver.LookupIPAddr(ctx, address.Primary())
		if err != nil {
			return nil, err
		}
		ips := make([]net.IP, len(found))
		for i, a := range found {
			ips[i] = a.IP
		}
		return ips, nil
	}
}

// helperLink tells the servers page which helpers reach the control server
// through an older address, from what each said when it connected.
func helperLink(hub *fleet.Hub) func(uuid.UUID) *proto.LinkNote {
	return func(id uuid.UUID) *proto.LinkNote {
		if h, ok := hub.Hello(id); ok {
			return h.Link
		}
		return nil
	}
}

// helperRefused finds the last time the helper port turned away a
// connection from a server's address, for its page (#1138).
func helperRefused(pool *pgxpool.Pool, r *fleet.Refusals) func(context.Context, uuid.UUID) *fleet.Refusal {
	return func(ctx context.Context, id uuid.UUID) *fleet.Refusal {
		if !r.Any() {
			return nil // nothing turned away lately: no lookup
		}
		var ip *string
		if err := pool.QueryRow(ctx, `select public_ip from servers where id = $1`, id).Scan(&ip); err != nil || ip == nil {
			return nil
		}
		if x, ok := r.Recent(*ip); ok {
			return &x
		}
		return nil
	}
}

// sampleSelf samples the control server's own machine every ownSampleEvery
// and keeps the samples for its page (#827). A failed write is said once
// until one succeeds again, so a database that is away does not fill the log.
func sampleSelf(ctx context.Context, pool *pgxpool.Pool, m *machine.Sampler, c *metrics.Control, logf func(string, ...any)) {
	t := time.NewTicker(ownSampleEvery)
	defer t.Stop()
	failing := false
	for {
		err := c.Record(ctx, pool, m.Sample(ctx))
		if err != nil && ctx.Err() == nil && !failing {
			logf("Could not keep the control server's own figures: %v", err)
		}
		failing = err != nil
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// prune rolls finished minutes and hours up for the charts every minute, and
// at start and hourly learns the usual levels and deletes samples and
// roll-ups past their retention.
func prune(ctx context.Context, pool *pgxpool.Pool, logf func(string, ...any)) {
	t := time.NewTicker(rollupEvery)
	defer t.Stop()
	var pruned time.Time
	for {
		now := time.Now()
		if err := metrics.Rollup(ctx, pool, now); err != nil && ctx.Err() == nil {
			logf("Could not roll up metric samples: %v", err)
		}
		if now.Sub(pruned) >= pruneEvery {
			// Hourly, every raw sample still kept is rolled up again, for
			// samples a helper sent late after a reconnect.
			if err := metrics.RollupAll(ctx, pool, now); err != nil && ctx.Err() == nil {
				logf("Could not roll up late metric samples: %v", err)
			}
			// Then each web part's usual levels, from the hour roll-ups.
			if err := alerts.ComputeUsual(ctx, pool, now); err != nil && ctx.Err() == nil {
				logf("Could not learn the usual levels: %v", err)
			}
			if _, err := metrics.Prune(ctx, pool, now); err != nil && ctx.Err() == nil {
				logf("Could not delete old metric samples: %v", err)
			} else {
				pruned = now
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// proxied is the dashboard behind Stackstead's own web proxy, when apps run
// on the control server's machine (STACKSTEAD_TLS=proxy).
type proxied struct {
	cfg     config.Config
	address *control.Address
	mu      sync.Mutex
	pending string // an address being switched to, routed before it is primary
}

func sharedProxy(cfg config.Config, address *control.Address) *proxied {
	return &proxied{cfg: cfg, address: address}
}

func (p *proxied) on() bool { return p.cfg.TLS == tlsx.Proxy && p.cfg.LocalServerID != uuid.Nil }

// route gives the local server's proxy the dashboard's addresses.
func (p *proxied) route(serverID uuid.UUID) (string, []string) {
	if !p.on() || serverID != p.cfg.LocalServerID {
		return "", nil
	}
	hosts := p.address.Hosts()
	p.mu.Lock()
	if p.pending != "" && !slices.Contains(hosts, p.pending) {
		hosts = append(hosts, p.pending)
	}
	p.mu.Unlock()
	return p.cfg.HTTPAddr, hosts
}

// obtain is "get a certificate before switching" behind the proxy: the
// proxy gets the new address, and it must serve the dashboard over HTTPS
// with a trusted certificate within 90 seconds.
func (p *proxied) obtain(ctx context.Context, engine *deploys.Engine, host string) error {
	p.mu.Lock()
	p.pending = host
	p.mu.Unlock()
	if err := engine.PushDesired(ctx, p.cfg.LocalServerID, nil); err != nil {
		return fmt.Errorf("could not give the web proxy the new address: %w", err)
	}
	c := &http.Client{Timeout: 10 * time.Second}
	deadline := time.Now().Add(90 * time.Second)
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+host+"/api/v1/setup/status", nil)
		if res, err := c.Do(req); err == nil {
			_ = res.Body.Close()
			if res.StatusCode == http.StatusOK {
				return nil
			}
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("the web proxy did not get an HTTPS certificate for %s within 90 seconds", host)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}

// agentSums are the SHA-256 checksums of the helper builds this control
// server hands out, by architecture.
func agentSums(dataDir string) map[string]string {
	out := map[string]string{}
	for _, arch := range []string{"amd64", "arm64"} {
		b, err := os.ReadFile(filepath.Join(dataDir, "downloads", "agent-linux-"+arch))
		if err != nil {
			continue
		}
		h := sha256.Sum256(b)
		out[arch] = hex.EncodeToString(h[:])
	}
	return out
}

// ownSecrets are the secrets the control server is started with that its
// log could quote (#880, #1259): its database password and master key. The
// ones it keeps in its database are added when the log is read.
func ownSecrets(cfg config.Config) []string {
	var out []string
	if u, err := url.Parse(cfg.DatabaseURL); err == nil && u.User != nil {
		if p, ok := u.User.Password(); ok && p != "" {
			out = append(out, p)
		}
	}
	// The master key itself (#1259); the dashboard masks its hex too.
	if key, err := os.ReadFile(filepath.Join(cfg.DataDir, "master.key")); err == nil && len(key) > 0 {
		out = append(out, string(key))
	}
	return out
}

// mailStoppedCheck warns, in the deploy dialog and the deploy log, when a
// part with the workspace's mail switched on would get none of what its last
// deploy filled, naming the variable of its own that blocks it (#1286
// review). It never stops the deploy.
func mailStoppedCheck(ctx context.Context, q db.Querier, p deploys.Plan) []deploys.Problem {
	stop, err := notify.MailWarning(variables.ForDeploy(ctx, p.Reads), q, p.Service, p.Resolved)
	if err != nil || stop == nil {
		return nil
	}
	return []deploys.Problem{{What: stop.What(p.Service.Name), Matters: "Mail it sends through those settings stops working.", ToDo: stop.Todo() + ".", Warning: true}}
}

// The alerts engine hears moves that wait for an owner (#546).
var _ backups.MoveNotifier = (*alerts.Backups)(nil)
