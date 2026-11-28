//go:build linux

// The modification time of a stat result, for a Files listing (issue #815).
package files

import (
	"time"

	"golang.org/x/sys/unix"
)

// timeOf is a file's last change, from its stat.
func timeOf(st unix.Stat_t) time.Time { return time.Unix(st.Mtim.Sec, st.Mtim.Nsec) }
