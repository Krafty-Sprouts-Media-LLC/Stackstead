//go:build !unix

package agent

import "errors"

// diskFull is not measured where there is no statfs; the guard then acts
// on the spool's size alone.
func diskFull(string) (float64, error) {
	return 0, errors.New("the disk's free space cannot be read here")
}
