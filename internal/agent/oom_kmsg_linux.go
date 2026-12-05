//go:build linux

package agent

import (
	"bytes"
	"errors"
	"syscall"
)

// OpenKmsg opens the kernel log for the out-of-memory watch (#306) at its
// end, so old lines are not read again, without blocking: each call returns
// the lines written since the last. lost is set when the ring wrapped
// before they were read (EPIPE): those lines are gone, and reading goes on
// from the next. It returns nil when the kernel log cannot be opened.
func OpenKmsg(logf func(string, ...any)) func() ([]string, bool) {
	fd, err := syscall.Open("/dev/kmsg", syscall.O_RDONLY|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		if logf != nil {
			logf("Out-of-memory watch: could not read the kernel log (%v); kills are counted without their process names.", err)
		}
		return nil
	}
	if _, err := syscall.Seek(fd, 0, 2); err != nil { // SEEK_END
		_ = syscall.Close(fd)
		if logf != nil {
			logf("Out-of-memory watch: could not read the kernel log (%v); kills are counted without their process names.", err)
		}
		return nil
	}
	buf := make([]byte, 8192) // one record at most
	return func() ([]string, bool) {
		var out []string
		lost := false
		for range 10000 { // a bound, so a log written faster than read still returns
			n, err := syscall.Read(fd, buf)
			switch {
			case errors.Is(err, syscall.EPIPE):
				lost = true
				continue
			case errors.Is(err, syscall.EINTR):
				continue
			case err != nil || n <= 0:
				return out, lost
			}
			if bytes.Contains(buf[:n], []byte("oom-kill:")) {
				out = append(out, string(buf[:n]))
			}
		}
		return out, lost
	}
}
