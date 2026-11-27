//go:build !unix

package agent

import "errors"

// diskFree cannot be read where there is no statfs, so a restore to a
// second is not built there.
func diskFree(string) (uint64, uint64, error) {
	return 0, 0, errors.New("the disk's free space cannot be read here")
}

// diskFull is not measured where there is no statfs; the guard then acts
// on the spool's size alone.
func diskFull(string) (float64, error) {
	return 0, errors.New("the disk's free space cannot be read here")
}
