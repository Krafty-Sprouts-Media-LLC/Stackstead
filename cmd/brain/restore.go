package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/control"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// restorePlatform rebuilds this new control server from Stackstead's own
// backup (#782): restore-platform --kit FILE [--at TIME]. The storage's
// access keys come in STACKSTEAD_RESTORE_ACCESS_KEY_ID and
// STACKSTEAD_RESTORE_SECRET_KEY (and STACKSTEAD_RESTORE_REGION when the
// storage needs one), never on the command line. The installer runs it
// (install-control.sh --restore-from) before the control server first starts.
func restorePlatform(ctx context.Context, cfg config.Config, args []string, stdout io.Writer) error {
	fs := flag.NewFlagSet("restore-platform", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	kitPath := fs.String("kit", "", "the recovery kit file")
	atText := fs.String("at", "", "restore the backup at or before this time (2006-01-02 15:04, UTC)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if *kitPath == "" {
		return errors.New("say which recovery kit: restore-platform --kit FILE")
	}
	raw, err := os.ReadFile(*kitPath)
	if err != nil {
		return fmt.Errorf("could not read the recovery kit: %w", err)
	}
	kit, err := backups.ParseKit(string(raw))
	if err != nil {
		return err
	}
	var at time.Time
	if *atText != "" {
		if at, err = time.Parse("2006-01-02 15:04", *atText); err != nil {
			return fmt.Errorf("--at: write the time as 2026-11-29 14:00 (UTC): %w", err)
		}
	}
	repo := proto.Repo{AccessKeyID: os.Getenv("STACKSTEAD_RESTORE_ACCESS_KEY_ID"), SecretKey: os.Getenv("STACKSTEAD_RESTORE_SECRET_KEY"),
		Region: os.Getenv("STACKSTEAD_RESTORE_REGION")}
	if repo.AccessKeyID == "" || repo.SecretKey == "" {
		return errors.New("give the storage's access key ID and secret key in STACKSTEAD_RESTORE_ACCESS_KEY_ID and STACKSTEAD_RESTORE_SECRET_KEY")
	}
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("could not connect to the database: %w", err)
	}
	defer pool.Close()
	p := backups.PlatformRestore{
		Restic: (&backups.LocalRestic{Dir: filepath.Join(cfg.DataDir, "tools")}).Run,
		DatabaseEmpty: func(ctx context.Context) (bool, error) {
			var n int
			err := pool.QueryRow(ctx, `select count(*) from pg_tables where schemaname = 'public'`).Scan(&n)
			return n == 0, err
		},
		LoadDump: backups.PgRestore(cfg.DatabaseURL),
		DataDir:  cfg.DataDir,
		Logf:     func(format string, args ...any) { _, _ = fmt.Fprintf(stdout, format+"\n", args...) },
	}
	_, _ = fmt.Fprintln(stdout, "Reading the backups (this can wait while a lock the lost server left times out)...")
	got, err := p.Run(ctx, kit, repo, at)
	if err != nil {
		return err
	}
	// The lost server's address, never this one's, would send browsers and
	// helpers back to it; its own backup stays off until turned on here.
	old, err := control.AfterRebuild(ctx, pool, cfg.PublicURL)
	if err != nil {
		return fmt.Errorf("restored, but could not set this server's address: %w", err)
	}
	// An update the lost server was asked for must not start here by itself.
	for _, f := range []string{"update-requests", "updates"} {
		_ = os.RemoveAll(filepath.Join(cfg.DataDir, f))
	}
	_, _ = fmt.Fprintf(stdout, "Restored Stackstead as it was at %s.\n", got.At.UTC().Format("2006-01-02 15:04 UTC"))
	if now := strings.ToLower(hostOf(cfg.PublicURL)); old != "" && old != now {
		_, _ = fmt.Fprintf(stdout, "The lost control server was at %s; this one is at %s.\n", old, cfg.PublicURL)
		if ipBasedHost(old) {
			_, _ = fmt.Fprintln(stdout, "That address was made from the lost server's IP: servers joined through it must be joined again (Servers, Add a server).")
		} else {
			_, _ = fmt.Fprintf(stdout, "Your servers know %s: point its DNS record to this server, then add it in Settings, Control server\n", old)
			_, _ = fmt.Fprintf(stdout, "(or run the rebuild again with --domain %s). They reconnect by themselves once it points here.\n", old)
		}
	}
	_, _ = fmt.Fprintln(stdout, "Stackstead's own backup is off on this server until you turn it on (Settings, Stackstead's own backup, test the storage):")
	_, _ = fmt.Fprintln(stdout, "do that once you are sure this is now your control server, never on a rehearsal. Dashboard updates wait for it.")
	return nil
}

// hostOf is the host name in an address, or "".
func hostOf(address string) string {
	if u, err := url.Parse(address); err == nil {
		return u.Hostname()
	}
	return ""
}

// ipBasedHost reports whether host was made from an IP address (sslip.io,
// nip.io, or a bare IP): it points nowhere once that IP is gone.
func ipBasedHost(host string) bool {
	h := strings.ToLower(strings.Trim(host, "[]"))
	return net.ParseIP(h) != nil || strings.HasSuffix(h, ".sslip.io") || strings.HasSuffix(h, ".nip.io")
}
