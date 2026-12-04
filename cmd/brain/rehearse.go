package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/backups"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/bucketrules"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/config"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/control"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/rehearsal"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// rehearseDeps is what a rehearsal reaches outside this machine: restic
// (always run with --no-lock) and the bucket list. Tests stand in for both.
type rehearseDeps struct {
	Restic   func(ctx context.Context, repo proto.Repo, password []byte, args []string, stdin io.Reader, stdout io.Writer) (string, error)
	LoadDump func(ctx context.Context, dump io.Reader) error
	List     func(ctx context.Context, repo proto.Repo) ([]string, error)
}

func liveRehearseDeps(cfg config.Config) rehearseDeps {
	return rehearseDeps{
		Restic:   (&backups.LocalRestic{Dir: filepath.Join(cfg.DataDir, "tools"), TempDir: cfg.DataDir}).Run,
		LoadDump: backups.PgRestore(cfg.DatabaseURL),
		List:     bucketrules.SnapshotIDs,
	}
}

// controlUnit is the control server's service, which the installer makes
// only on a real control server; tests point it elsewhere.
var controlUnit = "/etc/systemd/system/stackstead-brain.service"

// errRehearsalFailed ends a rehearsal whose report has a failed check: the
// installer exits with an error, so an unattended rehearsal is noticed.
var errRehearsalFailed = errors.New("the rehearsal found a problem: see the report above")

// rehearse rehearses a rebuild of the control server on a spare machine
// (#1307, docs/decisions/0014-rehearse-a-rebuild.md):
//
//	rehearse version --kit FILE [--at TIME]   the version that made the backup
//	rehearse start --kit FILE [--at TIME] [--report FILE]
//
// start restores Stackstead's own backup into this machine's empty database
// and data folder, brings the database up to date, checks the copy and
// writes the report. It never starts serve, so no dashboard, helper port,
// scheduler or loop runs, and nothing outside this machine changes: restic
// reads without a lock and the buckets are only listed. The storage's access
// keys come as for restore-platform.
func rehearse(ctx context.Context, cfg config.Config, args []string, stdout io.Writer, d rehearseDeps) error {
	if len(args) == 0 || (args[0] != "version" && args[0] != "start") {
		return errors.New("say what to do: rehearse version --kit FILE, or rehearse start --kit FILE")
	}
	fs := flag.NewFlagSet("rehearse "+args[0], flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	kitPath := fs.String("kit", "", "the recovery kit file")
	atText := fs.String("at", "", "rehearse the backup at or before this time (2006-01-02 15:04, UTC)")
	reportPath := fs.String("report", filepath.Join(cfg.DataDir, "rehearsal-report.txt"), "where the report is kept")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}
	kit, repo, at, err := restoreInput(*kitPath, *atText, "rehearse "+args[0])
	if err != nil {
		return err
	}
	p := backups.PlatformRestore{Restic: d.Restic, LoadDump: d.LoadDump, DataDir: cfg.DataDir, NoLock: true,
		Logf: func(format string, args ...any) { _, _ = fmt.Fprintf(stdout, format+"\n", args...) }}
	if args[0] == "version" {
		b, err := p.Newest(ctx, kit, repo, at)
		if err != nil {
			return err
		}
		_, _ = fmt.Fprintln(stdout, b.Version)
		return nil
	}

	started := time.Now()
	pool, err := db.Open(ctx, cfg.DatabaseURL)
	if err != nil {
		return fmt.Errorf("could not connect to the database: %w", err)
	}
	defer pool.Close()
	p.DatabaseEmpty = func(ctx context.Context) (bool, error) {
		var n int
		err := pool.QueryRow(ctx, `select count(*) from pg_tables where schemaname = 'public'`).Scan(&n)
		return n == 0, err
	}
	// Never on a control server (#1316): the marker would stop it at its next
	// start. Everything that says so is checked before the marker is written.
	if err := notAControlServer(ctx, cfg, p.DatabaseEmpty); err != nil {
		return err
	}
	// The marker next: from here on, serve refuses to start on this machine.
	if err := rehearsal.Mark(cfg.DataDir, started); err != nil {
		return fmt.Errorf("could not mark this machine as a rehearsal: %w", err)
	}
	host, _ := os.Hostname()
	report := rehearsal.Report{Made: started, Host: host, Version: Version}

	_, _ = fmt.Fprintln(stdout, "Reading the backups, without a lock: nothing is written to the bucket...")
	got, err := p.Run(ctx, kit, repo, at)
	if err != nil {
		// pg_restore's and the bucket's words can quote a row: never said in full (#1316).
		return fmt.Errorf("%s. Remove what was restored with: install-control.sh --remove-rehearsal", rehearsal.Quiet(err))
	}
	report.Timed("restore", time.Since(started))
	made := "a version from before backups were tagged"
	if got.Version != "" {
		made = got.Version
	}
	backupLine := rehearsal.Line{Name: "The backup", OK: true,
		Text: fmt.Sprintf("made %s by %s; rehearsed with %s", got.At.UTC().Format("2006-01-02 15:04 UTC"), made, Version)}
	if got.Version == "" {
		backupLine.Notes = append(backupLine.Notes, "the backup does not say which version made it, so it was rehearsed with the latest")
	}
	report.Add(backupLine)
	// An update the live server was asked for is dropped.
	for _, f := range []string{"update-requests", "updates"} {
		_ = os.RemoveAll(filepath.Join(cfg.DataDir, f))
	}

	t := time.Now()
	restored := rehearsal.Line{Name: "Restored", OK: true,
		Text: "the database loaded, this version brought it up to date, and the restored master key is the kit's"}
	if err := db.Migrate(ctx, pool); err != nil {
		restored = rehearsal.Line{Name: "Restored", Text: "the database loaded, but this version could not bring it up to date: " + rehearsal.Quiet(err)}
	}
	report.Timed("database changes", time.Since(t))
	// The copy's own backup goes off, as after a rebuild: it could never
	// write to the live bucket here (serve never starts), and stays off if
	// this machine is later made a control server by hand.
	if _, err := control.AfterRebuild(ctx, pool, cfg.PublicURL); err != nil && restored.OK {
		restored = rehearsal.Line{Name: "Restored", Text: "the database loaded and was brought up to date, but the copy's own backup could not be turned off: " + rehearsal.Quiet(err)}
	}
	report.Add(restored)

	t = time.Now()
	box, err := secrets.LoadOrCreateKey(filepath.Join(cfg.DataDir, "master.key"))
	if err != nil {
		report.Add(rehearsal.Line{Name: "The recovery key opens the secrets", Text: "the restored master key could not be read: " + rehearsal.Quiet(err)})
	} else {
		report.Add(rehearsal.Counts(ctx, pool), rehearsal.Secrets(ctx, pool, box))
		report.Add(rehearsal.Storages(ctx, pool, box, d.List)...)
	}
	report.Timed("checks", time.Since(t))

	text := report.Text()
	_, _ = fmt.Fprint(stdout, "\n"+text)
	if err := os.WriteFile(*reportPath, []byte(text), 0o600); err != nil {
		return fmt.Errorf("could not keep the report in %s: %w", *reportPath, err)
	}
	_, _ = fmt.Fprintf(stdout, "\nThe report is kept in %s.\n", *reportPath)
	if report.Failed() > 0 {
		return errRehearsalFailed
	}
	return nil
}

// rehearsalURL is the address the installer gives a rehearsal's settings;
// no control server has it.
const rehearsalURL = "https://rehearsal.invalid"

// notAControlServer refuses a machine that is, or may be, a control server:
// one with the control server's service, another address than a
// rehearsal's, a master key, or a database with tables.
func notAControlServer(ctx context.Context, cfg config.Config, empty func(context.Context) (bool, error)) error {
	const run = "Rehearse on a spare machine with install-control.sh --rehearse-from, never on a control server. Nothing was changed."
	if _, err := os.Lstat(controlUnit); err == nil {
		return fmt.Errorf("this machine runs a control server (%s exists). %s", controlUnit, run)
	}
	if cfg.PublicURL != rehearsalURL {
		return fmt.Errorf("this machine's settings are a control server's (its address is %s, not %s). %s", cfg.PublicURL, rehearsalURL, run)
	}
	if _, err := os.Lstat(filepath.Join(cfg.DataDir, "master.key")); err == nil {
		return fmt.Errorf("%s already holds a master key. %s", cfg.DataDir, run)
	}
	ok, err := empty(ctx)
	if err != nil {
		return fmt.Errorf("could not check the database: %w", err)
	}
	if !ok {
		return fmt.Errorf("the database already has tables. %s", run)
	}
	return nil
}

// restoreInput reads what a rebuild or a rehearsal needs: the kit, the time
// to restore (zero for the newest) and the storage's access keys, which come
// in STACKSTEAD_RESTORE_ACCESS_KEY_ID and STACKSTEAD_RESTORE_SECRET_KEY (and
// STACKSTEAD_RESTORE_REGION), never on the command line.
func restoreInput(kitPath, atText, command string) (backups.Kit, proto.Repo, time.Time, error) {
	if kitPath == "" {
		return backups.Kit{}, proto.Repo{}, time.Time{}, fmt.Errorf("say which recovery kit: %s --kit FILE", command)
	}
	raw, err := os.ReadFile(kitPath)
	if err != nil {
		return backups.Kit{}, proto.Repo{}, time.Time{}, fmt.Errorf("could not read the recovery kit: %w", err)
	}
	kit, err := backups.ParseKit(string(raw))
	if err != nil {
		return backups.Kit{}, proto.Repo{}, time.Time{}, err
	}
	var at time.Time
	if atText != "" {
		if at, err = time.Parse("2006-01-02 15:04", atText); err != nil {
			return backups.Kit{}, proto.Repo{}, time.Time{}, fmt.Errorf("--at: write the time as 2026-11-29 14:00 (UTC): %w", err)
		}
	}
	repo := proto.Repo{AccessKeyID: os.Getenv("STACKSTEAD_RESTORE_ACCESS_KEY_ID"), SecretKey: os.Getenv("STACKSTEAD_RESTORE_SECRET_KEY"),
		Region: os.Getenv("STACKSTEAD_RESTORE_REGION")}
	if repo.AccessKeyID == "" || repo.SecretKey == "" {
		return backups.Kit{}, proto.Repo{}, time.Time{}, errors.New("give the storage's access key ID and secret key in STACKSTEAD_RESTORE_ACCESS_KEY_ID and STACKSTEAD_RESTORE_SECRET_KEY")
	}
	return kit, repo, at, nil
}
