// Command brain is the Stackstead control server: it serves the dashboard, the API
// and the helper port, and runs scheduled jobs.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/auth"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/control"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/update"
)

// Version is the build version, set at link time with -ldflags "-X main.Version=...".
var Version = "dev"

const usage = `usage: brain <command>

commands:
  serve       run the control server (settings come from STACKSTEAD_* variables)
  migrate     bring the database up to date, then exit
  setup-link  print the one-time link to create the first account
  restore-platform --kit FILE [--at TIME]
              rebuild a new control server from Stackstead's own backup
  rehearse version|start --kit FILE [--at TIME] [--report FILE]
              rehearse that rebuild on a spare machine, changing nothing outside it
  reset-two-step EMAIL
              turn two-step sign-in off for an account whose phone is lost, when no
              instance admin can do it in the dashboard; it is written in Activity
  update-apply carry out a requested update (run as root by systemd)
  version     print the version
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run dispatches a subcommand and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		_, _ = fmt.Fprint(stderr, usage)
		return 2
	}
	switch args[0] {
	case "version":
		_, _ = fmt.Fprintln(stdout, Version)
		return 0
	case "update-apply":
		// Run by stackstead-update.service as root when an update is requested.
		r := update.Apply(context.Background(), update.ApplyOptions{DownloadsDir: update.DefaultDir, RequestDir: update.DefaultRequestDir,
			RootDir: update.DefaultRootDir, ResultPath: update.DefaultResultPath, Keys: update.TrustedKeys})
		if r.Outcome != "" {
			_, _ = fmt.Fprintf(stdout, "Update to %s: %s\n%s\n", r.Version, r.Outcome, r.Output)
		}
		return 0
	case "serve", "migrate", "setup-link", "restore-platform", "rehearse", "reset-two-step":
		cfg, err := config.Load()
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		switch args[0] {
		case "migrate":
			err = migrate(ctx, cfg)
			if err == nil {
				_, _ = fmt.Fprintln(stdout, "The database is up to date.")
			}
		case "restore-platform":
			err = restorePlatform(ctx, cfg, args[1:], stdout)
		case "rehearse":
			err = rehearse(ctx, cfg, args[1:], stdout, liveRehearseDeps(cfg))
		case "reset-two-step":
			err = resetTwoStep(ctx, cfg, args[1:], stdout)
		case "setup-link":
			var link string
			if link, err = setupLink(ctx, cfg); err == nil {
				_, _ = fmt.Fprintln(stdout, link)
			}
		default:
			// The control server's own log is kept beside its data, so
			// instance admins can read it in the dashboard (#880).
			logkeep.RemoveShared(filepath.Join(cfg.DataDir, "own-log"), filepath.Join(cfg.DataDir, "shared-own-log-removed")) // left by 1.6.1's first builds (#1259), once
			own := logkeep.NewOwn(filepath.Join(cfg.DataDir, "own-log"), logkeep.ControlServer)
			go own.Run(ctx)
			logger := log.New(io.MultiWriter(own, stderr), "", log.LstdFlags) // own first: it never fails
			logger.Printf("Stackstead control server %s starting", Version)
			err = serve(ctx, cfg, serveOptions{Logf: logger.Printf, OwnLog: own})
			// Why it stopped is kept too, written before the program ends.
			if err != nil {
				_, _ = own.Write([]byte(err.Error() + "\n"))
			}
			_ = own.Store.Flush()
		}
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		return 0
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

func migrate(ctx context.Context, cfg config.Config) error {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("could not connect to the database: %w", err)
	}
	defer pool.Close()
	return db.Migrate(ctx, pool)
}

// setupLink returns the first-time setup link without creating anything: the
// installer runs it as root, after the service (its own user) made the token.
func setupLink(ctx context.Context, cfg config.Config) (string, error) {
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return "", fmt.Errorf("could not connect to the database: %w", err)
	}
	defer pool.Close()
	address, err := control.Load(ctx, pool, cfg.PublicURL)
	if err != nil {
		return "", err
	}
	setup := auth.NewSetup(pool, tenancy.NewStore(pool), cfg.DataDir, cfg.PublicURL, func(string, ...any) {})
	setup.UseAddress(address.PublicURL)
	link, needed, err := setup.Pending(ctx)
	switch {
	case err != nil:
		return "", err
	case !needed:
		return "First-time setup is already done. Sign in at " + address.PublicURL(), nil
	case link == "":
		return "", errors.New("the control server has not made its setup link yet. It does when it starts: run systemctl start stackstead-brain, then try again")
	}
	return link, nil
}
