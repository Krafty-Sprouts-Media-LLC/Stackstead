//go:build !linux

// Off Linux there is no hold pipe: the control server holds dangerous lines
// itself. Helpers run on Linux.
package holdpipe

import "errors"

// Pipe is a hold pipe; off Linux there never is one.
type Pipe struct{}

var errLinux = errors.New("needs Linux")

// Make fails off Linux.
func Make(string, string, string) (*Pipe, error) { return nil, errLinux }

// Check fails off Linux.
func (*Pipe) Check() error { return errLinux }

// Give fails off Linux.
func (*Pipe) Give(int, int) error { return errLinux }

// Answer fails off Linux.
func (*Pipe) Answer(bool) error { return errLinux }

// Close does nothing off Linux.
func (*Pipe) Close() {}
