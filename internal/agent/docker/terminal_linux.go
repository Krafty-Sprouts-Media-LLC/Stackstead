// The host side of an exec's terminal on Linux: its echo flag, read through
// /proc, and ending its session with signals.
package docker

import (
	"os"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// ttyEcho reads the echo flag of the terminal process pid reads from.
func ttyEcho(pid int) (bool, error) {
	f, err := os.Open("/proc/" + strconv.Itoa(pid) + "/fd/0")
	if err != nil {
		return true, err
	}
	defer func() { _ = f.Close() }()
	t, err := unix.IoctlGetTermios(int(f.Fd()), unix.TCGETS)
	if err != nil {
		return true, err
	}
	return echoing(t), nil
}

// makeFifo makes the named pipe dir/name, mode 0600.
func makeFifo(dir, name string) (string, error) {
	p := dir + "/" + name
	if err := syscall.Mkfifo(p, 0o600); err != nil {
		return "", err
	}
	return p, nil
}

// endSession hangs up the session pid leads, then kills it after 2 seconds
// if it is still there.
func endSession(pid int) {
	_ = syscall.Kill(-pid, syscall.SIGHUP)
	_ = syscall.Kill(pid, syscall.SIGHUP)
	go func() {
		time.Sleep(2 * time.Second)
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		_ = syscall.Kill(pid, syscall.SIGKILL)
	}()
}

// echoing reports whether typed keys are shown. A password prompt reads
// whole lines with echo off. A line editor (readline in bash, psql, busybox
// sh) also turns echo off, but reads key by key and shows them itself, so it
// counts as echoing; otherwise every shell prompt would look like a password.
func echoing(t *unix.Termios) bool {
	return t.Lflag&unix.ECHO != 0 || t.Lflag&unix.ICANON == 0
}
