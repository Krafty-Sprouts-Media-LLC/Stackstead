//go:build unix

// Who owns a file, on systems that say.
package agent

import (
	"errors"
	"os"
	"syscall"
)

// ownedByHelper reports whether the helper's own user owns the file.
func ownedByHelper(st os.FileInfo) bool {
	sys, ok := st.Sys().(*syscall.Stat_t)
	return ok && int(sys.Uid) == os.Geteuid()
}

// folderOwner is who owns a folder.
func folderOwner(dir string) (uid, gid int, err error) {
	st, err := os.Stat(dir)
	if err != nil {
		return 0, 0, err
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, 0, errors.New("the system did not say who owns it")
	}
	return int(sys.Uid), int(sys.Gid), nil
}

// chownFile gives a file to uid:gid. The helper runs as root; in tests
// that run as its owner already it is a no-op.
func chownFile(path string, uid, gid int) error {
	if os.Geteuid() != 0 && uid == os.Geteuid() {
		return nil
	}
	return os.Chown(path, uid, gid)
}
