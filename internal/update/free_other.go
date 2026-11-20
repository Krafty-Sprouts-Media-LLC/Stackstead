//go:build !unix

package update

import "errors"

// FreeBytes is not measured on this system (control servers run Linux); an
// error makes Start skip the room check.
func FreeBytes(string) (int64, error) {
	return 0, errors.New("free disk space is not measured on this system")
}
