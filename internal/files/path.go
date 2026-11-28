// Package files holds the rules for the Files tab (issue #815): how a path
// inside a named volume is cleaned and refused, which names look secret, and
// who may do what. It has no I/O, so the helper and the control server share
// one definition of what is allowed.
package files

import (
	"errors"
	"path"
	"strings"
)

// ErrBadPath means a path leaves its volume, is absolute, or holds a NUL.
var ErrBadPath = errors.New("files: path is outside the volume")

// MaxPathLen bounds a path, so a request cannot make the helper walk an
// unbounded string. Linux allows 4096 bytes for a whole path.
const MaxPathLen = 4096

// Clean turns a path from a person or the API into the form the helper uses:
// relative to the volume root, slash-separated, no "." or empty parts. The
// empty string and "/" mean the volume root and come back as "".
//
// A path is refused (ErrBadPath) when it is absolute, holds a NUL byte, is
// too long, or, after cleaning, would still climb above the root with "..".
// Cleaning happens before the check, so "a/../b" is fine and "../b" is not.
func Clean(p string) (string, error) {
	if strings.ContainsRune(p, 0) || len(p) > MaxPathLen {
		return "", ErrBadPath
	}
	if strings.HasPrefix(p, "/") || strings.HasPrefix(p, "\\") {
		return "", ErrBadPath
	}
	c := path.Clean("/" + p)
	// path.Clean of "/"+p never yields "..", but a component that is ".."
	// before cleaning is one that tried to leave; refuse it explicitly.
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			// Allowed only if cleaning removed it again, as in "a/../b".
			if !withinAfterClean(p) {
				return "", ErrBadPath
			}
		}
	}
	if c == "/" {
		return "", nil
	}
	return strings.TrimPrefix(c, "/"), nil
}

// withinAfterClean reports whether every ".." in p is cancelled by an earlier
// name, so the path never goes above its start.
func withinAfterClean(p string) bool {
	depth := 0
	for _, part := range strings.Split(p, "/") {
		switch part {
		case "", ".":
		case "..":
			depth--
			if depth < 0 {
				return false
			}
		default:
			depth++
		}
	}
	return true
}
