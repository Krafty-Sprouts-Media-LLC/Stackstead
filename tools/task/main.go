// Command task is the cross-platform task runner (works on Windows without make).
// Usage: go run ./tools/task <target>. The Makefile wraps it for Linux and CI.
package main

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
)

// step is one command, with extra environment variables.
type step struct {
	env  []string
	args []string
	// fn, when set, runs instead of a command (for work that must behave the
	// same on every platform, like clearing a folder).
	fn func() error
}

// runStep runs one step: its function, or its command.
func runStep(s step) error {
	if s.fn != nil {
		return s.fn()
	}
	return command(s).Run()
}

// cleanDashboard empties web/dist/assets and removes web/dist/index.html
// before a dashboard build. Vite does not empty web/dist itself (it must keep
// web/dist/.keep for the Go embed), so every build would otherwise add new
// hashed files beside the old ones and the control server would embed them
// all (#54).
func cleanDashboard() error {
	return cleanDist(filepath.Join("web", "dist"))
}

// cleanDist removes the built files of the dashboard from dist and keeps
// everything else, .keep included.
func cleanDist(dist string) error {
	if err := os.RemoveAll(filepath.Join(dist, "assets")); err != nil {
		return err
	}
	if err := os.Remove(filepath.Join(dist, "index.html")); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// buildDashboard is the dashboard build: a clean web/dist, then npm ci and
// the Vite build.
func buildDashboard() []step {
	return []step{
		{fn: cleanDashboard},
		cmd("npm", "--prefix", "web", "ci"),
		cmd("npm", "--prefix", "web", "run", "build"),
	}
}

func cmd(args ...string) step { return step{args: args} }

// targets maps a task name to the steps it runs, in order.
var targets = map[string]func() []step{
	"test": func() []step { return []step{cmd("go", "test", "./...")} },
	"lint": func() []step { return []step{cmd("golangci-lint", "run", "./...")} },
	// build compiles the dashboard first: the brain binary embeds web/dist.
	"build": func() []step {
		return append(buildDashboard(), cmd("go", "build", "-o", "bin/", "./cmd/brain", "./cmd/agent"))
	},
	"web-check": func() []step {
		return []step{
			cmd("npm", "--prefix", "web", "run", "check"),
			cmd("npm", "--prefix", "web", "run", "typecheck"),
			cmd("npm", "--prefix", "web", "test"),
		}
	},
	"dev-db": func() []step { return []step{cmd("docker", "compose", "-f", "deploy/dev/compose.yml", "up", "-d")} },
	"docs": func() []step {
		site := filepath.Join("docs", "site")
		return []step{cmd("npm", "--prefix", site, "ci"), cmd("npm", "--prefix", site, "run", "build")}
	},
	"release-agents": releaseAgents,
	"test-docker":    testDocker,
}

// testDocker runs the helper's Docker integration tests inside a Linux
// container on the host network, so they can reach containers at their
// addresses even on Docker Desktop. PKGS picks the packages (default: the
// helper's). The Go module and build caches and the fetched Railpack are kept in Docker volumes.
func testDocker() []step {
	wd, _ := os.Getwd()
	return []step{cmd("docker", "run", "--rm", "--network", "host",
		"--pid", "host", "-v", "/var/run/docker.sock:/var/run/docker.sock",
		"-v", wd+":/src", "-w", "/src",
		"-v", "stackstead-gomod:/go/pkg/mod", "-v", "stackstead-gocache:/root/.cache/go-build",
		// The Railpack archive is fetched from GitHub; keeping it here means a
		// slow GitHub does not fail the test (#187). The product still checks
		// its checksum every time.
		"-v", "stackstead-tools:/tools", "-e", "STACKSTEAD_TEST_TOOLS_DIR=/tools",
		"golang:1.27", "go", "test", "-p", "1", "-count=1", envOr("PKGS", "./internal/agent/..."))}
}

// releaseAgents cross-compiles the helper for every Linux architecture the
// control server offers, into <STACKSTEAD_DATA_DIR>/downloads (default .dev/data),
// where /downloads/agent/linux/{arch} serves them.
func releaseAgents() []step {
	dir := filepath.Join(envOr("STACKSTEAD_DATA_DIR", filepath.Join(".dev", "data")), "downloads")
	ldflags := "-s -w -X main.Version=" + envOr("STACKSTEAD_VERSION", "dev")
	var steps []step
	for _, arch := range []string{"amd64", "arm64"} { // keep in step with install.Arches
		steps = append(steps, step{
			env:  []string{"GOOS=linux", "GOARCH=" + arch, "CGO_ENABLED=0"},
			args: []string{"go", "build", "-trimpath", "-ldflags", ldflags, "-o", filepath.Join(dir, "agent-linux-"+arch), "./cmd/agent"},
		})
	}
	return steps
}

func envOr(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// custom targets do more than run steps in order.
var custom = map[string]func() error{
	"dev":         dev,
	"dev-agent":   devAgent,
	"release":     release,
	"deploy":      deploy,
	"publish":     publish,
	"prune":       pruneTask,
	"signing-key": signingKey,
}

func command(s step) *exec.Cmd {
	c := exec.Command(s.args[0], s.args[1:]...)
	c.Env = append(os.Environ(), s.env...)
	c.Stdout, c.Stderr, c.Stdin = os.Stdout, os.Stderr, os.Stdin
	return c
}

// devDatabaseURL is the dev database from `dev-db` (deploy/dev/compose.yml).
func devDatabaseURL() string {
	return "postgres://stackstead:stackstead@localhost:" + envOr("STACKSTEAD_DEV_PG_PORT", "5440") + "/stackstead?sslmode=disable"
}

// dev runs the control server on http://localhost:8080 (helper port 7443) and
// the dashboard's Vite dev server (with live reload, proxying /api) together.
// Stop both with Ctrl+C.
func dev() error {
	bin, err := buildDev("brain")
	if err != nil {
		return err
	}
	brain := command(step{
		env: []string{
			"STACKSTEAD_DATABASE_URL=" + devDatabaseURL(),
			"STACKSTEAD_PUBLIC_URL=http://localhost:8080",
			"STACKSTEAD_DATA_DIR=" + filepath.Join(".dev", "brain"),
			"STACKSTEAD_TLS=off",
			// Local development only: listen on this machine alone, and offer
			// "Sign in as <the first instance admin>" without a password. The
			// control server refuses this anywhere but plain HTTP on localhost.
			"STACKSTEAD_HTTP_ADDR=127.0.0.1:8080",
			"STACKSTEAD_DEV_SIGNIN=1",
			// Load the sample workspace (redesign/v6/data.js) into an empty
			// dev database. STACKSTEAD_DEV_SEED=0 in your shell keeps it empty.
			"STACKSTEAD_DEV_SEED=" + envOr("STACKSTEAD_DEV_SEED", "1"),
		},
		args: []string{bin, "serve"},
	})
	vite := command(cmd("npm", "--prefix", "web", "run", "dev"))
	prepare(brain)
	prepare(vite)
	if err := brain.Start(); err != nil {
		return err
	}
	if err := vite.Start(); err != nil {
		killTree(brain)
		return err
	}
	done := make(chan error, 2)
	go func() { done <- brain.Wait() }()
	go func() { done <- vite.Wait() }()
	err = <-done // when either stops, stop the other
	killTree(brain)
	killTree(vite)
	return err
}

// devAgent simulates one more server on this machine: N picks its own state
// folder (.dev/agent<N>). The first run joins with CODE and FP (the join code
// and --ca-sha256 from the dashboard's join command); later runs just run.
func devAgent() error {
	bin, err := buildDev("agent")
	if err != nil {
		return err
	}
	n := envOr("N", "1")
	state := filepath.Join(".dev", "agent"+n)
	if _, err := os.Stat(filepath.Join(state, "state.json")); err != nil {
		code, fp := os.Getenv("CODE"), os.Getenv("FP")
		if code == "" || fp == "" {
			return fmt.Errorf("helper %s has not joined yet: set CODE and FP from the join command, for example: make dev-agent N=%s CODE=K7QM-4WZP FP=<fingerprint>", n, n)
		}
		if err := os.MkdirAll(state, 0o700); err != nil {
			return err
		}
		caFile := filepath.Join(state, "ca-download.pem")
		if err := download("http://localhost:8080/ca.pem", caFile); err != nil {
			return fmt.Errorf("could not fetch the control server certificate (is make dev running?): %w", err)
		}
		join := command(cmd(bin, "join", "--control", "https://localhost:7443",
			"--join", code, "--ca-sha256", fp, "--ca-file", caFile, "--state", state))
		if err := join.Run(); err != nil {
			return err
		}
	}
	return command(cmd(bin, "run", "--state", state)).Run()
}

func download(url, path string) error {
	res, err := http.Get(url) //nolint:gosec,noctx // a fixed local address
	if err != nil {
		return err
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", url, res.Status)
	}
	b, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	return os.WriteFile(path, b, 0o600)
}

func main() {
	if len(os.Args) != 2 || (targets[os.Args[1]] == nil && custom[os.Args[1]] == nil) {
		names := make([]string, 0, len(targets)+len(custom))
		for k := range targets {
			names = append(names, k)
		}
		for k := range custom {
			names = append(names, k)
		}
		sort.Strings(names)
		_, _ = fmt.Fprintf(os.Stderr, "usage: go run ./tools/task <target>\ntargets: %v\n", names)
		os.Exit(2)
	}
	if fn := custom[os.Args[1]]; fn != nil {
		if err := fn(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "task %s: %v\n", os.Args[1], err)
			os.Exit(1)
		}
		return
	}
	for _, s := range targets[os.Args[1]]() {
		if err := runStep(s); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "task %s: %v\n", os.Args[1], err)
			os.Exit(1)
		}
	}
}

// buildDev compiles cmd/<name> into .dev/bin and returns its path. Running the
// binary itself (not `go run`) means stopping it really stops it: go run starts
// a separate child process that outlives a killed parent on Windows.
func buildDev(name string) (string, error) {
	out := filepath.Join(".dev", "bin", name)
	if runtime.GOOS == "windows" {
		out += ".exe"
	}
	if err := command(cmd("go", "build", "-o", out, "./cmd/"+name)).Run(); err != nil {
		return "", err
	}
	abs, err := filepath.Abs(out)
	return abs, err
}
