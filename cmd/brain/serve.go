// brain serve: wires the stores, actions, API, install routes and the helper
// port together, runs the hourly metrics clean-up, and shuts down gracefully.
package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path/filepath"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/install"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/metrics"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/pki"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/servers"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/web"

	"github.com/jackc/pgx/v5/pgxpool"
)

// shutdownTimeout bounds how long open requests get to finish on shutdown.
const shutdownTimeout = 10 * time.Second

// pruneEvery is how often old metric samples are deleted.
const pruneEvery = time.Hour

type serveOptions struct {
	Logf func(string, ...any)
	// Ready, if set, is called with the bound dashboard and helper addresses.
	Ready func(httpAddr, helperAddr string)
}

// serve runs the control server until ctx ends.
func serve(ctx context.Context, cfg config.Config, o serveOptions) error {
	logf := o.Logf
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
	store := tenancy.NewStore(pool)
	setup := auth.NewSetup(pool, store, cfg.DataDir, cfg.PublicURL, logf)
	if _, _, err := setup.EnsureToken(ctx); err != nil {
		return fmt.Errorf("first-time setup: %w", err)
	}

	reg := actions.NewRegistry(pool)
	srvStore := servers.NewStore(pool)
	fd := fleet.Deps{Pool: pool, Servers: srvStore, CA: ca, HelperPublicURL: cfg.HelperPublicURL, Now: time.Now, Logf: logf}
	hub := fleet.NewHub(fd)
	servers.RegisterActions(reg, servers.ActionDeps{
		Store: srvStore, CA: ca, PublicURL: cfg.PublicURL, HelperPublicURL: cfg.HelperPublicURL, OnRemove: hub.Disconnect,
	})
	mux := api.NewRouter(api.Deps{
		Pool: pool, Store: store, Sessions: auth.NewSessions(pool), TOTP: auth.NewTOTP(box, pool),
		Limiter: auth.NewLimiter(5, 15*time.Minute, time.Now), Setup: setup, Actions: reg, Servers: srvStore,
		PublicURL: cfg.PublicURL, Secure: strings.HasPrefix(cfg.PublicURL, "https://"), Now: time.Now, Logf: logf,
	})
	inst := install.Handler(cfg.PublicURL, cfg.DataDir, ca)
	mux.Handle("GET /install.sh", inst)
	mux.Handle("GET /ca.pem", inst)
	mux.Handle("GET /downloads/", inst)
	// Everything else is the dashboard; its handler answers /api paths with a JSON 404.
	mux.Handle("/", web.Handler())

	helperTLS, err := ca.HelperPortTLS(helperHosts(cfg.HelperPublicURL))
	if err != nil {
		return fmt.Errorf("helper port certificate: %w", err)
	}
	helperMux := http.NewServeMux()
	helperMux.Handle("POST /join", fleet.JoinHandler(fd))
	helperMux.Handle("GET /connect", hub.ConnectHandler())

	httpLn, err := net.Listen("tcp", cfg.HTTPAddr)
	if err != nil {
		return fmt.Errorf("could not listen on %s for the dashboard: %w", cfg.HTTPAddr, err)
	}
	helperLn, err := net.Listen("tcp", cfg.HelperAddr)
	if err != nil {
		_ = httpLn.Close()
		return fmt.Errorf("could not listen on %s for helpers: %w", cfg.HelperAddr, err)
	}

	// Helper connections are long-lived websockets that Shutdown does not wait
	// for; deriving their context from runCtx ends them when serving stops.
	runCtx, stop := context.WithCancel(ctx)
	defer stop()
	base := func(net.Listener) context.Context { return runCtx }
	dashboard := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second, IdleTimeout: 2 * time.Minute, BaseContext: base}
	helper := &http.Server{Handler: helperMux, TLSConfig: helperTLS, ReadHeaderTimeout: 10 * time.Second, BaseContext: base}

	errc := make(chan error, 2)
	go func() { errc <- dashboard.Serve(httpLn) }()
	go func() { errc <- helper.ServeTLS(helperLn, "", "") }()
	go prune(runCtx, pool, logf)

	logf("Dashboard listening on %s (%s); helpers connect to %s (%s)", httpLn.Addr(), cfg.PublicURL, helperLn.Addr(), cfg.HelperPublicURL)
	if o.Ready != nil {
		o.Ready(httpLn.Addr().String(), helperLn.Addr().String())
	}

	var serveErr error
	select {
	case <-ctx.Done():
	case serveErr = <-errc:
	}
	stop()
	sctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	shutErr := errors.Join(dashboard.Shutdown(sctx), helper.Shutdown(sctx))
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return serveErr
	}
	return shutErr
}

// helperHosts is the host name or IP the helper-port certificate must cover.
func helperHosts(helperPublicURL string) []string {
	u, err := url.Parse(helperPublicURL)
	if err != nil || u.Hostname() == "" {
		return nil
	}
	return []string{u.Hostname()}
}

// prune deletes metric samples older than the retention period, at start and hourly.
func prune(ctx context.Context, pool *pgxpool.Pool, logf func(string, ...any)) {
	t := time.NewTicker(pruneEvery)
	defer t.Stop()
	for {
		if _, err := metrics.Prune(ctx, pool, time.Now().Add(-metrics.Retention)); err != nil && ctx.Err() == nil {
			logf("Could not delete old metric samples: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
