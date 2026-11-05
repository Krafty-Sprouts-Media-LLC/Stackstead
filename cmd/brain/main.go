// Command brain is the Stackstead control server: it serves the dashboard, the API
// and the helper port, and runs scheduled jobs.
package main

import (
	"context"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"syscall"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// Version is the build version, set at link time with -ldflags "-X main.Version=...".
var Version = "dev"

const usage = `usage: brain <command>

commands:
  serve     run the control server (settings come from STACKSTEAD_* variables)
  migrate   bring the database up to date, then exit
  version   print the version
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
	case "serve", "migrate":
		cfg, err := config.Load()
		if err != nil {
			_, _ = fmt.Fprintln(stderr, err)
			return 1
		}
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if args[0] == "migrate" {
			err = migrate(ctx, cfg)
			if err == nil {
				_, _ = fmt.Fprintln(stdout, "The database is up to date.")
			}
		} else {
			logger := log.New(stderr, "", log.LstdFlags)
			logger.Printf("Stackstead control server %s starting", Version)
			err = serve(ctx, cfg, serveOptions{Logf: logger.Printf})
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
