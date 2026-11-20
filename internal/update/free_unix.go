//go:build unix

package update

import "syscall"

// FreeBytes is the free disk space at path.
func FreeBytes(path string) (int64, error) {
	var s syscall.Statfs_t
	if err := syscall.Statfs(path, &s); err != nil {
		return 0, err
	}
	return int64(s.Bavail) * int64(s.Bsize), nil //nolint:unconvert // Bsize's type differs by system
}
