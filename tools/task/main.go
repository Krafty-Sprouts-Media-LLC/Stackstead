// Command task is the cross-platform task runner (works on Windows without make).
// Usage: go run ./tools/task <target>. The Makefile wraps it for Linux and CI.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
)

// step is one command, with extra environment variables.
type step struct {
	env  []string
	args []string
}

func cmd(args ...string) step { return step{args: args} }

// targets maps a task name to the steps it runs, in order.
var targets = map[string]func() []step{
	"test": func() []step { return []step{cmd("go", "test", "./...")} },
	"lint": func() []step { return []step{cmd("golangci-lint", "run", "./...")} },
	// build compiles the dashboard first: the brain binary embeds web/dist.
	"build": func() []step {
		return []step{
			cmd("npm", "--prefix", "web", "ci"),
			cmd("npm", "--prefix", "web", "run", "build"),
			cmd("go", "build", "-o", "bin/", "./cmd/brain", "./cmd/agent"),
		}
	},
	"web-check": func() []step {
		return []step{
			cmd("npm", "--prefix", "web", "run", "check"),
			cmd("npm", "--prefix", "web", "run", "typecheck"),
			cmd("npm", "--prefix", "web", "test"),
		}
	},
	"dev-db":         func() []step { return []step{cmd("docker", "compose", "-f", "deploy/dev/compose.yml", "up", "-d")} },
	"release-agents": releaseAgents,
	"release":        release,
}

// release builds what install-control.sh downloads, into dist/release: the
// control server (with the dashboard built in) and the helper, for linux/amd64
// and linux/arm64, named stackstead-{brain,agent}-linux-<arch>.
func release() []step {
	dir := filepath.Join("dist", "release")
	ldflags := "-s -w -X main.Version=" + envOr("STACKSTEAD_VERSION", "dev")
	steps := []step{cmd("npm", "--prefix", "web", "ci"), cmd("npm", "--prefix", "web", "run", "build")}
	for _, arch := range []string{"amd64", "arm64"} {
		for _, bin := range []string{"brain", "agent"} {
			steps = append(steps, step{
				env:  []string{"GOOS=linux", "GOARCH=" + arch, "CGO_ENABLED=0"},
				args: []string{"go", "build", "-trimpath", "-ldflags", ldflags, "-o", filepath.Join(dir, "stackstead-"+bin+"-linux-"+arch), "./cmd/" + bin},
			})
		}
	}
	return steps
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

func main() {
	if len(os.Args) != 2 || targets[os.Args[1]] == nil {
		names := make([]string, 0, len(targets))
		for k := range targets {
			names = append(names, k)
		}
		sort.Strings(names)
		_, _ = fmt.Fprintf(os.Stderr, "usage: go run ./tools/task <target>\ntargets: %v\n", names)
		os.Exit(2)
	}
	for _, s := range targets[os.Args[1]]() {
		c := exec.Command(s.args[0], s.args[1:]...)
		c.Env = append(os.Environ(), s.env...)
		c.Stdout, c.Stderr, c.Stdin = os.Stdout, os.Stderr, os.Stdin
		if err := c.Run(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "task %s: %v\n", os.Args[1], err)
			os.Exit(1)
		}
	}
}
