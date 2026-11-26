//go:build !linux

// The server terminal runs only on Linux, where helpers run.
package agent

import (
	"context"
	"errors"
)

// HostShell is not available off Linux.
func HostShell(context.Context, TermSpec) (TermProc, error) {
	return nil, errors.New("a server terminal needs Linux")
}
