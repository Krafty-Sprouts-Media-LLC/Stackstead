//go:build unix

// Who owns a file, on systems that say.
package agent

import (
	"os"
	"syscall"
)

// ownedByHelper reports whether the helper's own user owns the file.
func ownedByHelper(st os.FileInfo) bool {
	sys, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(sys.Uid) == os.Geteuid()
}
