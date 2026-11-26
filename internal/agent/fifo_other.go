//go:build !linux

// Off Linux there is no hook pipe: the control server holds dangerous lines
// itself. Helpers run on Linux.
package agent

import "errors"

func makeFifo(string, string) (string, error) { return "", errors.New("needs Linux") }

func giveFifo(string, int) error { return errors.New("needs Linux") }

func answerFifo(string, bool) error { return errors.New("needs Linux") }
