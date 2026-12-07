package sftpd

import (
	"os"

	"golang.org/x/sys/unix"
)

// diskFree is what the file system holding f has free for an unprivileged
// writer, in bytes.
func diskFree(f *os.File) (int64, error) {
	var st unix.Statfs_t
	if err := unix.Fstatfs(int(f.Fd()), &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * st.Bsize, nil
}
