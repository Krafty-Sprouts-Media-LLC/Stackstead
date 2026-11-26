// The named pipe a bash terminal's hook reads its answer from, when it holds
// a dangerous command (Phase 9, design 5.5). Linux only, where helpers run.
package agent

import (
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"syscall"
)

// makeFifo makes the named pipe dir/name, mode 0600.
func makeFifo(dir, name string) (string, error) {
	p := filepath.Join(dir, name)
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// giveFifo hands the pipe to the user the shell pid runs as, so only that
// user (and root) can open it.
func giveFifo(path string, pid int) error {
	fi, err := os.Stat("/proc/" + strconv.Itoa(pid))
	if err != nil {
		return err
	}
	st, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return errors.New("no owner for the shell's process")
	}
	if int(st.Uid) == os.Geteuid() {
		return nil
	}
	return os.Chown(path, int(st.Uid), int(st.Gid))
}

// answerFifo writes the answer into the pipe without waiting: the hook
// opened it before asking, so a reader is there; if not, nothing waits.
func answerFifo(path string, run bool) error {
	f, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	a := "n\n"
	if run {
		a = "y\n"
	}
	_, err = f.WriteString(a)
	return err
}
