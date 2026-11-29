// The memory setting Redis needs (#930). Redis saves in the background by
// forking, which fails when memory is short unless vm.overcommit_memory is 1.
// New servers get it from the installer; this brings servers joined before
// that up to date. When the helper starts it writes
// /etc/sysctl.d/60-stackstead.conf if the file is missing and applies the
// setting. A server that already has the file is left alone, so a value the
// owner chose later is never overwritten, and running it again does nothing.
package agent

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
)

// OvercommitFile is the file the installer writes and this checks for.
const OvercommitFile = "/etc/sysctl.d/60-stackstead.conf"

// overcommitText is what the file holds, the same words the installer writes.
const overcommitText = "# Stackstead: Redis saves in the background (fork), which needs this.\nvm.overcommit_memory = 1\n"

// Overcommit sets vm.overcommit_memory = 1 once on a server that lacks it.
type Overcommit struct {
	// File defaults to OvercommitFile.
	File string
	// Run defaults to ExecCommand.
	Run RunCommand
}

// Ensure writes the file when it is missing and applies the setting now. It
// returns what it did in words for the log, or "" when there was nothing to
// do. A failure to apply right away is not an error: the file is saved and
// takes effect at the next restart of the server.
func (o Overcommit) Ensure(ctx context.Context) (string, error) {
	file, run := cmpOr(o.File, OvercommitFile), o.Run
	if run == nil {
		run = ExecCommand
	}
	if _, err := os.Stat(file); err == nil {
		return "", nil
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return "", fmt.Errorf("make the folder for %s: %w", file, err)
	}
	if err := os.WriteFile(file, []byte(overcommitText), 0o644); err != nil { //nolint:gosec // a sysctl.d file is world-readable by design
		return "", fmt.Errorf("write %s: %w", file, err)
	}
	if _, err := run(ctx, "sysctl", "-q", "-w", "vm.overcommit_memory=1"); err != nil {
		return "Set vm.overcommit_memory = 1 in " + file + " for Redis's background saves. It could not be applied now and starts at the next restart of the server.", nil
	}
	return "Set vm.overcommit_memory = 1 so Redis can save in the background.", nil
}
