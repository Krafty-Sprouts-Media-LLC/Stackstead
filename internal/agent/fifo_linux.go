// Handing the hold pipe of a bash terminal (Phase 9, design 5.5) to the
// shell's user. Linux only, where helpers run.
package agent

import (
	"errors"
	"os"
	"strconv"
	"syscall"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/holdpipe"
)

// givePipe hands the pipe to the user the shell pid runs as, so only that
// user (and root) can open it. It fails if the pipe was replaced.
func givePipe(p *holdpipe.Pipe, pid int) error {
	if pid <= 0 {
		return errors.New("the shell has no process id")
	}
	fi, err := os.Stat("/proc/" + strconv.Itoa(pid))
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("no owner for the shell's process")
	}
	return p.Give(int(st.Uid), int(st.Gid))
}
