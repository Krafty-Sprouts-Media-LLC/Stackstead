//go:build !linux

// Off Linux there is no hook pipe: the control server holds dangerous lines
// itself. Helpers run on Linux.
package agent

import (
	"errors"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/holdpipe"
)

func givePipe(*holdpipe.Pipe, int) error { return errors.New("needs Linux") }
