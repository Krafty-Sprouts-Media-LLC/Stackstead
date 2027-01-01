// Command agent is the Stackstead helper that runs on every server and connects out
// to the control server. The install script runs "join" once, then a systemd
// service runs "run" for good.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/sftpd"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Version is the build version, set at link time with -ldflags "-X main.Version=...".
var Version = "dev"

const usage = `usage: agent <command> [flags]

commands:
  join      register this server: --control URL --join CODE --ca-sha256 FP --ca-file PATH [--state DIR]
  run       stay connected to the control server [--state DIR]
  names     answer app names for the web proxy (the stackstead-names service) [--table PATH]
  files     file operation inside a volume (run by the helper's Files container only)
  sftp      SFTP for one volume (run by the helper's SFTP container only)
  move end  end a move's quiet time on this server, when Stackstead cannot (as root) [--state DIR]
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
	agent.Version = Version
	switch args[0] {
	case "version":
		_, _ = fmt.Fprintln(stdout, Version)
		return 0
	case "join":
		return join(args[1:], stdout, stderr)
	case "run":
		return runLoop(args[1:], stderr)
	case "names":
		return serveNames(args[1:], stderr)
	case "move":
		return moveCmd(args[1:], os.Stdin, stdout, stderr)
	case "files":
		// Runs inside the helper's short-lived Files container, not on the host.
		return agent.RunFilesCommand(args[1:], os.Stdin, stdout, stderr)
	case "sftp":
		// Runs inside the helper's SFTP container for one volume (#815).
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		return sftpd.Main(ctx, args[1:], stdout, stderr)
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}

// moveCmd runs "move end": the way out of a move's quiet time on this
// server while Stackstead cannot be reached (#546).
func moveCmd(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "end" {
		_, _ = fmt.Fprint(stderr, "usage: agent move end [--state DIR]\n")
		return 2
	}
	fs := flag.NewFlagSet("move end", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", agent.DefaultStateDir, "where the helper keeps its identity")
	if err := fs.Parse(args[1:]); err != nil {
		return 2
	}
	if runtime.GOOS != "windows" && os.Geteuid() != 0 {
		_, _ = fmt.Fprintln(stderr, "Run this as root.")
		return 1
	}
	return agent.MoveEnd(context.Background(), *state, stdin, stdout, time.Now())
}

func join(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("join", flag.ContinueOnError)
	fs.SetOutput(stderr)
	control := fs.String("control", "", "control server helper address, for example https://control.example.com:7443")
	code := fs.String("join", "", "join code from Servers, Add server")
	fp := fs.String("ca-sha256", "", "fingerprint of the control server certificate")
	caFile := fs.String("ca-file", "", "the control server certificate downloaded by the install script")
	state := fs.String("state", agent.DefaultStateDir, "where the helper keeps its identity")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	var missing []string // fixed order, so the message is the same every time
	for _, f := range []struct{ name, v string }{{"--control", *control}, {"--join", *code}, {"--ca-sha256", *fp}, {"--ca-file", *caFile}} {
		if f.v == "" {
			missing = append(missing, f.name)
		}
	}
	if len(missing) > 0 {
		_, _ = fmt.Fprintf(stderr, "missing %s. Copy the full command from Servers, Add server.\n", strings.Join(missing, ", "))
		return 2
	}
	err := agent.Join(context.Background(), agent.JoinOptions{
		ControlURL: *control, Code: *code, CASHA256: *fp, CAFile: *caFile, StateDir: *state,
		Collector: agent.NewSystemCollector(""),
	})
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	_, _ = fmt.Fprintln(stdout, "Joined.")
	return 0
}

func runLoop(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	state := fs.String("state", agent.DefaultStateDir, "where the helper keeps its identity")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	if _, err := agent.LoadState(*state); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// The helper's own log is kept on the server too, so the dashboard can
	// show it on the server's Logs tab (#880).
	logkeep.RemoveShared(agent.SharedOwnLogDir, filepath.Join(*state, "shared-own-log-removed")) // left by 1.6.1's first builds (#1259), once
	own := logkeep.NewOwn(agent.OwnLogDir(*state), logkeep.Helper)
	go own.Run(ctx)
	logger := log.New(io.MultiWriter(own, stderr), "", log.LstdFlags) // own first: it never fails
	o := agent.RunOptions{StateDir: *state, Collector: agent.NewSystemCollector(""), Logf: logger.Printf, OwnLog: own}
	if exe, err := os.Executable(); err == nil {
		o.BinPath = exe
	}
	o.Firewall = firewall(ctx, *state, logger)
	hostUser(ctx, logger)
	overcommit(ctx, logger)
	o.Reconciler, o.DockerVersion = apps(ctx, *state, logger)
	err := agent.Run(ctx, o)
	// The last lines (an update's "restarting", or why it stopped) are kept
	// before the program ends.
	if err != nil && !errors.Is(err, agent.ErrRestart) {
		_, _ = own.Write([]byte(err.Error() + "\n"))
	}
	_ = own.Store.Flush()
	if errors.Is(err, agent.ErrRestart) {
		return agent.ExitRestart // systemd starts the helper again
	} else if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}

// firewall checks the server's own firewall once per start: after joining,
// and after each update, so servers that joined earlier get it too (issue
// 456). It opens only 80/tcp, 443/tcp and 443/udp, and only in ufw.
func firewall(ctx context.Context, state string, logger *log.Logger) *proto.Firewall {
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	fw := agent.CheckFirewall(cctx, agent.ExecCommand, time.Now(), filepath.Join(state, "ufw-web-rules"))
	if len(fw.Opened) > 0 {
		logger.Printf("Opened %s in ufw so visitors reach the web proxy.", strings.Join(fw.Opened, ", "))
	}
	if fw.Detail != "" {
		logger.Printf("Firewall: %s", fw.Detail)
	}
	return &fw
}

// hostUser makes the stackstead user a server terminal runs as, once, when
// the helper runs as root (as installed). It is in the docker group, with no
// password and no sudo.
func hostUser(ctx context.Context, logger *log.Logger) {
	if os.Geteuid() != 0 {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err := (agent.HostUser{}).UndoControlDocker(cctx); err != nil {
		logger.Printf("Could not take Docker back from the control server's account: %v", err)
	}
	if err := (agent.HostUser{}).Ensure(cctx); err != nil {
		logger.Printf("Could not make the %s user for the server's terminal: %v", agent.HostUserName, err)
	}
}

// overcommit brings servers joined before the installer set it up to date:
// Redis's background saves need vm.overcommit_memory = 1 (#930). It runs as
// root on Linux only, and does nothing when the setting is already saved.
func overcommit(ctx context.Context, logger *log.Logger) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		return
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	msg, err := agent.Overcommit{}.Ensure(cctx)
	if err != nil {
		logger.Printf("Could not set the memory setting Redis's saves need: %v", err)
	} else if msg != "" {
		logger.Print(msg)
	}
}

// apps sets up running apps when Docker answers. Without Docker the helper
// still reports metrics, and says once why it cannot run apps.
func apps(ctx context.Context, state string, logger *log.Logger) (*agent.Reconciler, string) {
	d, err := docker.New()
	if err == nil {
		err = d.Ping(ctx)
	}
	walg := &agent.WALG{Dir: filepath.Join(state, "walg")}
	var walls *agent.Walls
	if d != nil {
		d.WALSpoolRoot = agent.DefaultWALSpoolRoot
		// Previews' walls (#1306): iptables, as Docker writes its own.
		walls = &agent.Walls{Run: agent.ExecCommand, Restore: agent.IptablesRestore,
			IPv6: agent.HostHasIPv6, DisableIPv6: agent.DisableBridgeIPv6}
		d.Walls = walls
	}
	if err != nil {
		logger.Printf("Docker is not available (%v), so this server cannot run apps. Install it with the Add server command.", err)
		return nil, ""
	}
	version, _ := d.Version(ctx)
	d.NoPreviews = agent.NoPreviewsWhy(version) // Docker 26 or newer runs previews
	rec, err := agent.NewReconciler(d, state)
	if err == nil {
		rec.SystemRoot = "/"
		proxy := &agent.Proxy{Driver: d, Resolve: d.Resolve}
		proxy.Names = nameTable(ctx, logger)
		rec.Proxy = proxy
		// Builds wait for the control server's limits; until they arrive the
		// builder refuses, and it starts its container when they do.
		rec.Builder = &agent.Builder{Driver: d, Logf: logger.Printf, OldDocker: agent.OldDocker(version)}
		rec.PreviewBuilder = agent.NewPreviewBuilder(d, logger.Printf)
		rec.WallsLost = walls.Lost
		rec.Restic = &agent.Restic{Driver: d}
		rec.WALG, rec.WALSpoolRoot = walg, agent.DefaultWALSpoolRoot
		// Databases' spooled changes go to their storage from here, outside
		// their containers.
		go rec.RunSender(ctx, 10*time.Second)
		// Out-of-memory kills inside parts and across the server (#306): the
		// containers' cgroup counters, the kernel log and the server's count.
		oom := &agent.OOMWatch{Targets: d.Running, Kmsg: agent.OpenKmsg(logger.Printf), Capped: rec.PartCapped, Logf: logger.Printf}
		rec.OOM = oom
		go oom.RunPeaks(ctx) // each copy's highest memory between samples (#1795)
		// How each copy ended comes from Docker's own events (exit code and
		// the out-of-memory flag); restart counts are the fallback.
		go d.FollowExits(ctx, func(e docker.Exit) { rec.Exited(e); oom.Exited(e) }, oom.OnOOM, logger.Printf)
	}
	if err != nil {
		logger.Printf("Could not load what this server should run: %v", err)
		return nil, version
	}
	return rec, version
}

// nameTable chooses who answers app names for the web proxy, so deploys
// switch versions without reloading it (#125). On a server with systemd it
// is the stackstead-names service, which keeps answering while the helper
// restarts (#134). Otherwise the helper answers itself; failing that, every
// switch reloads the proxy.
func nameTable(ctx context.Context, logger *log.Logger) agent.NameTable {
	if runtime.GOOS == "linux" && os.Geteuid() == 0 {
		if _, err := os.Stat("/run/systemd/system"); err == nil {
			exe, err := os.Executable()
			if err == nil {
				err = agent.NamesUnit{Exec: exe}.Install(ctx)
			}
			if err == nil {
				return &agent.NamesFile{}
			}
			logger.Printf("Could not start the app names service (%v); the helper answers app names itself.", err)
		}
	}
	names := &agent.Names{}
	if err := names.Start(ctx); err != nil {
		logger.Printf("Could not answer app names on %s (%v); deploys will reload the web proxy.", agent.NamesAddr, err)
		return nil
	}
	return names
}

// serveNames runs the stackstead-names service: it answers app names from
// the table the helper writes, until it is stopped.
func serveNames(args []string, stderr io.Writer) int {
	fs := flag.NewFlagSet("names", flag.ContinueOnError)
	fs.SetOutput(stderr)
	table := fs.String("table", agent.NamesTable, "the names table the helper writes")
	if err := fs.Parse(args); err != nil {
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := (&agent.Names{}).Serve(ctx, *table, agent.NamesPoll); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	<-ctx.Done()
	return 0
}
