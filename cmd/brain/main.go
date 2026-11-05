// Command brain is the Stackstead control server: it serves the dashboard, the API
// and the helper port, and runs scheduled jobs.
package main

import (
	"fmt"
	"io"
	"os"
)

// Version is the build version, set at link time with -ldflags "-X main.Version=...".
var Version = "dev"

const usage = `usage: brain <command>

commands:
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
	default:
		_, _ = fmt.Fprintf(stderr, "unknown command %q\n\n%s", args[0], usage)
		return 2
	}
}
