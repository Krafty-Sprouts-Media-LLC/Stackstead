// Package holdpipe is the named pipe a bash terminal's hook reads the answer
// to a held command from (Phase 9, design 5.5).
//
// The helper runs as root, and the pipe sits in a folder the shell's user
// can change: a copy's /tmp, or the server's /tmp. A path walked from the
// host through /proc/<pid>/root follows an absolute link against the host's
// own root, so a pipe swapped for a link would have the helper hand over or
// write to a host file (issue #539). So nothing here resolves the pipe by
// name after it is made: its folder is opened once without following any
// link, the pipe is made and opened from that handle without following a
// link, checked to be the pipe the helper made, and handed over and answered
// through the kept handle. If its name no longer leads to it, the pipe is
// answered "no" and the step fails: a held command never runs on a pipe
// that is not as expected.
package holdpipe

import "errors"

// ErrMoved means the pipe's name no longer leads to the pipe the helper
// made: something in the shell replaced it.
var ErrMoved = errors.New("the terminal's hold pipe was replaced")
