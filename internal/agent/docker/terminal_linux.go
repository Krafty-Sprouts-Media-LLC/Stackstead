// The host side of an exec's terminal on Linux: its echo flag, read through
// /proc, and ending its session with signals.
package docker

import (
	"errors"
	"os"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// ttyEcho reads the echo flag of the terminal process pid reads from. The
// shell in the container decides what its fd 0 is (#584): it is opened
// without waiting (a pipe would block forever) and without becoming our
// terminal, and read only when it is a pseudo terminal.
func ttyEcho(pid int) (bool, error) {
	fd, err := unix.Open("/proc/"+strconv.Itoa(pid)+"/fd/0", unix.O_RDONLY|unix.O_NONBLOCK|unix.O_NOCTTY|unix.O_CLOEXEC, 0)
	if err != nil {
		return true, err
	}
	f := os.NewFile(uintptr(fd), "tty")
	defer func() { _ = f.Close() }()
	var st unix.Stat_t
	if err := unix.Fstat(fd, &st); err != nil {
		return true, err
	}
	if !isPty(st) {
		return true, errNotPty
	}
	t, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return true, err
	}
	return echoing(t), nil
}

// errNotPty: the process reads from something other than a terminal.
var errNotPty = errors.New("not a terminal")

// isPty reports whether st is a pseudo terminal's side a shell reads from
// (/dev/pts/N: character devices with majors 136 to 143).
func isPty(st unix.Stat_t) bool {
	if st.Mode&unix.S_IFMT != unix.S_IFCHR {
		return false
	}
	major := unix.Major(uint64(st.Rdev)) //nolint:unconvert // Rdev's type differs by architecture
	return major >= 136 && major <= 143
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
