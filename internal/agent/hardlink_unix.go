//go:build unix

// Hard links, on systems that say: a volume's size counts a file with
// several names once (#227).
package agent

import (
	"os"
	"syscall"
)

// hardLink is the file's inode when it has more than one name.
func hardLink(fi os.FileInfo) (uint64, bool) {
	if st, ok := fi.Sys().(*syscall.Stat_t); ok && st.Nlink > 1 {
		return uint64(st.Ino), true //nolint:unconvert // Ino is not uint64 on every unix
	}
	return 0, false
}
