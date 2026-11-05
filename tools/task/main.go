// Command task is the cross-platform task runner (works on Windows without make).
// Usage: go run ./tools/task <target>. The Makefile wraps it for Linux and CI.
package main

import (
	"fmt"
	"os"
	"os/exec"
	"sort"
)

// targets maps a task name to the commands it runs, in order.
var targets = map[string][][]string{
	"test":   {{"go", "test", "./..."}},
	"lint":   {{"golangci-lint", "run", "./..."}},
	"build":  {{"go", "build", "-o", "bin/", "./cmd/brain", "./cmd/agent"}},
	"dev-db": {{"docker", "compose", "-f", "deploy/dev/compose.yml", "up", "-d"}},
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
	for _, c := range targets[os.Args[1]] {
		cmd := exec.Command(c[0], c[1:]...)
		cmd.Stdout, cmd.Stderr, cmd.Stdin = os.Stdout, os.Stderr, os.Stdin
		if err := cmd.Run(); err != nil {
			_, _ = fmt.Fprintf(os.Stderr, "task %s: %v\n", os.Args[1], err)
			os.Exit(1)
		}
	}
}
