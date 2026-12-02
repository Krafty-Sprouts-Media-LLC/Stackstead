//go:build !linux

// Off Linux the Files operations are not available: a stand-in with the same
// names, so the helper still builds for other systems (issue #815).
package files

import (
	"errors"
	"io"
	"os"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ErrLink and ErrTooBig match the Linux build, so callers compile everywhere.
var (
	ErrLink   = errors.New("this is a link, and Files does not follow links")
	ErrTooBig = errors.New("this file is over 1 MiB, so it cannot be opened as text")
)

var errOS = errors.New("Files runs only on Linux servers")

// Volume is a stand-in off Linux, where Files never runs.
type Volume struct{ NoSecret bool }

// OpenVolume fails off Linux.
func OpenVolume(string) (*Volume, error) { return nil, errOS }

// Close does nothing off Linux.
func (*Volume) Close() error { return nil }

// List fails off Linux.
func (*Volume) List(string) ([]proto.FileEntry, bool, error) { return nil, false, errOS }

// Read fails off Linux.
func (*Volume) Read(string) ([]byte, error) { return nil, errOS }

// Write fails off Linux.
func (*Volume) Write(string, []byte) error { return errOS }

// Mkdir fails off Linux.
func (*Volume) Mkdir(string) error { return errOS }

// Rename fails off Linux.
func (*Volume) Rename(string, string) error { return errOS }

// OpenFile fails off Linux.
func (*Volume) OpenFile(string) (*os.File, int64, error) { return nil, 0, errOS }

// WriteFrom fails off Linux.
func (*Volume) WriteFrom(string, io.Reader, int64, bool) (int64, error) { return 0, errOS }

// WriteIf fails off Linux.
func (*Volume) WriteIf(string, []byte, string) error { return errOS }

// Stat fails off Linux.
func (*Volume) Stat(string) (*proto.FileEntry, error) { return nil, errOS }

// Free fails off Linux.
func (*Volume) Free() (int64, error) { return 0, errOS }

// TarGz fails off Linux.
func (*Volume) TarGz(string, io.Writer, bool) error { return errOS }

// Delete fails off Linux.
func (*Volume) Delete(string) error { return errOS }
