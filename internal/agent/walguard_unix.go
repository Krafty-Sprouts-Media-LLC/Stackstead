//go:build unix

package agent

import "syscall"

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
