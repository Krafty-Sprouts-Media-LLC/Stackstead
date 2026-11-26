// Phase 9 messages: terminals. A terminal is a stream on the helper's
// existing connection, built like a database tunnel: the control server opens
// it, bytes travel both ways as binary frames tagged with the stream id, and
// either side closes it. Nothing opens on the server. The helper also tells
// the control server when the terminal stops echoing (a password prompt, so
// those keys are never recorded) and, in bash, each command about to run.
package proto

// Terminal message types.
const (
	TypeTermOpen    = "termOpen"    // brain -> helper: start a terminal on a stream
	TypeTermResize  = "termResize"  // brain -> helper: the terminal's new size
	TypeTermClose   = "termClose"   // either side: the terminal ended
	TypeTermEcho    = "termEcho"    // helper -> brain: the terminal's echo turned on or off
	TypeTermCommand = "termCommand" // helper -> brain: the command bash is about to run
)

// TermStreamBase is the first stream id of terminals. Database tunnels use
// ids below it and image copies ids from CopyStreamBase up, so one binary
// frame always names one kind of stream.
const TermStreamBase uint32 = 1 << 30

// Terminal kinds.
const (
	TermPart   = "part"   // inside a running copy of an app's part
	TermServer = "server" // on the server itself, as the stackstead user
)

// Terminal clients: what runs inside a part.
const (
	TermShell = "shell"     // bash when the image has it, else sh
	TermPsql  = "psql"      // PostgreSQL's client, as the app's database user
	TermRedis = "redis-cli" // Redis's client, with the password from its config file
)

// Reasons a helper ends a terminal, in TermClose.Reason. The control server
// turns them into words for the person.
const (
	TermEndExited     = "exited"      // the shell or client exited (exit, Ctrl+D)
	TermEndNoShell    = "no-shell"    // the image has no shell
	TermEndNotRunning = "not-running" // no running copy to open it in
	TermEndFailed     = "failed"      // it could not start; Detail says why
	TermEndClosed     = "closed"      // the control server asked
)

// TermOpen asks the helper to start a terminal. Brain -> helper.
type TermOpen struct {
	StreamID uint32 `json:"streamId"`
	Kind     string `json:"kind"` // TermPart or TermServer
	// ServiceID and Copy pick the part's copy: Copy counts running copies
	// from 1, in name order; 0 means the first. Unused for a server.
	ServiceID string `json:"serviceId,omitempty"`
	Copy      int    `json:"copy,omitempty"`
	Client    string `json:"client,omitempty"` // TermShell (default), TermPsql or TermRedis
	// Database names the user and database psql connects as.
	Database *DBRef `json:"database,omitempty"`
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
}

// TermResize sets a terminal's size. Brain -> helper.
type TermResize struct {
	StreamID uint32 `json:"streamId"`
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
}

// TermClose ends a terminal. Either side; the helper sends it once the
// shell has ended, so the control server can say how.
type TermClose struct {
	StreamID uint32 `json:"streamId"`
	Reason   string `json:"reason,omitempty"` // TermEnd...
	Detail   string `json:"detail,omitempty"` // words, for TermEndFailed
}

// TermOpened tells the control server the terminal started, and where.
// Helper -> brain.
type TermOpened struct {
	StreamID uint32 `json:"streamId"`
	Copy     int    `json:"copy,omitempty"` // which running copy, from 1
	Of       int    `json:"of,omitempty"`   // how many copies were running
	As       string `json:"as"`             // the user it runs as
	Bash     bool   `json:"bash,omitempty"` // bash with the command hook
}

// TypeTermOpened is the helper's answer to TermOpen once the terminal runs.
const TypeTermOpened = "termOpened"

// TermEcho reports that the terminal's echo turned on or off. Helper ->
// brain, before the output that follows the change, so keys typed at a
// password prompt are never recorded.
type TermEcho struct {
	StreamID uint32 `json:"streamId"`
	On       bool   `json:"on"`
}

// TermCommand is the command bash is about to run, from the hook the helper
// installs. Helper -> brain.
type TermCommand struct {
	StreamID uint32 `json:"streamId"`
	Line     string `json:"line"`
}

// HelperCaps lists what a helper can do beyond its protocol level. Older
// helpers send none.
type HelperCaps struct {
	Terminals bool `json:"terminals,omitempty"`
}

// SupportsTerminals reports whether the helper can run terminals. A helper
// older than Phase 9 sends no caps, and the control server says "Update this
// server's helper to use terminals" instead of waiting for it.
func (h Hello) SupportsTerminals() bool { return h.Caps != nil && h.Caps.Terminals }
