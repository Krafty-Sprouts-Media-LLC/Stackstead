//go:build unix

package agent

import "syscall"

// diskFree is the free bytes (for a user other than root) and the total
// bytes of the disk holding path.
func diskFree(path string) (uint64, uint64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, 0, err
	}
	return st.Bavail * uint64(st.Bsize), st.Blocks * uint64(st.Bsize), nil
}

// diskFull is how full the disk holding path is, 0 to 1.
func diskFull(path string) (float64, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return 0, err
	}
	total := float64(st.Blocks) * float64(st.Bsize)
	if total == 0 {
		return 0, nil
	}
	return 1 - float64(st.Bavail)*float64(st.Bsize)/total, nil
}
