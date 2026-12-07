//go:build !linux

package sftpd

import (
	"math"
	"os"
)

// diskFree is not read off Linux, where the program never serves a volume.
func diskFree(*os.File) (int64, error) { return math.MaxInt64, nil }
