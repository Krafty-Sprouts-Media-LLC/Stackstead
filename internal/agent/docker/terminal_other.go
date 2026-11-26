//go:build !linux

// Off Linux the helper cannot read an exec's terminal or signal it; helpers
// run on Linux.
package docker

import "errors"

func ttyEcho(int) (bool, error) { return true, errors.New("needs Linux") }

func endSession(int) {}

func makeFifo(string, string) (string, error) { return "", errors.New("needs Linux") }
