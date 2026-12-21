// Phase 9 messages: terminals. A terminal is a stream on the helper's
// existing connection, built like a database tunnel: the control server opens
// it, bytes travel both ways as binary frames tagged with the stream id, and
// either side closes it. Nothing opens on the server. The helper also tells
// the control server when the terminal stops echoing (a password prompt, so
// those keys are never recorded) and, in bash, each command about to run.
package proto

import (
	"strconv"
	"strings"
)

// Terminal message types.
const (
	TypeTermOpen    = "termOpen"    // brain -> helper: start a terminal on a stream
	TypeTermResize  = "termResize"  // brain -> helper: the terminal's new size
	TypeTermClose   = "termClose"   // either side: the terminal ended
	TypeTermEcho    = "termEcho"    // helper -> brain: the terminal's echo turned on or off
	TypeTermCommand = "termCommand" // helper -> brain: the command bash is about to run
	TypeTermAsk     = "termAsk"     // helper -> brain: bash holds a dangerous command; run it?
	TypeTermAnswer  = "termAnswer"  // brain -> helper: the person's answer to a TermAsk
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
	TermMySQL = "mysql"     // MariaDB's or MySQL's client, as root from its client file (#96)
	// TermClickHouse is ClickHouse's client, as Stackstead's owner from its
	// client file (#715).
	TermClickHouse = "clickhouse-client"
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
	Client    string `json:"client,omitempty"` // TermShell (default), TermPsql, TermRedis or TermMySQL
	// Database names the user and database psql connects as.
	Database *DBRef `json:"database,omitempty"`
	Cols     int    `json:"cols"`
	Rows     int    `json:"rows"`
	// Hold asks the bash hook to hold a dangerous command until the person
	// answers (TermAsk). Protect lists the folders that must not be deleted
	// whole (the part's volumes; on a server, Docker's and Stackstead's
	// data); the helper adds the image's working folder.
	Hold    bool       `json:"hold,omitempty"`
	Protect []TermPath `json:"protect,omitempty"`
}

// TermPath is a folder the danger check protects.
type TermPath struct {
	Name string `json:"name"`
	Path string `json:"path"`
	Size int64  `json:"size,omitempty"` // bytes, when known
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
	// Hold says the hook holds dangerous commands and asks (TermAsk); when
	// false the control server holds the Enter of a dangerous line itself.
	Hold bool `json:"hold,omitempty"`
	// Dir is the copy's working folder (the image's WORKDIR), for the check.
	Dir string `json:"dir,omitempty"`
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

// TermAsk says bash holds a command the danger list stops, until the
// person answers. Helper -> brain. Words is the helper's own reading.
type TermAsk struct {
	StreamID uint32 `json:"streamId"`
	Line     string `json:"line"`
	Words    string `json:"words,omitempty"`
}

// TermAnswer runs the held command once (Run) or drops it. Brain -> helper.
type TermAnswer struct {
	StreamID uint32 `json:"streamId"`
	Run      bool   `json:"run"`
}

// HelperCaps lists what a helper can do beyond its protocol level. Older
// helpers send none.
type HelperCaps struct {
	Terminals bool `json:"terminals,omitempty"`
	// InWindow: bytes the control server sends this helper on a stream (an
	// upload, an image copy) are queued without holding up the connection
	// and acknowledged as they are used, when the job asks for a window
	// (#1110). An image copy's sender keeps to one too.
	InWindow bool `json:"inWindow,omitempty"`
	// FilesGuard: the helper keeps a Files job's guards (#1234): an upload
	// without Replace, a save of an older version and a folder holding a
	// secret are refused, and it answers stat. The control server sends no
	// Files change to a helper without it.
	FilesGuard bool `json:"filesGuard,omitempty"`
	// MoveCheck: the helper answers JobMoveCheck and DBUserGive (#546). A
	// move needs it on both servers.
	MoveCheck bool `json:"moveCheck,omitempty"`
	// MoveLease: the helper holds a move's quiet time as a lease
	// (JobMoveQuiet, #546). A move needs it on the server it leaves.
	MoveLease bool `json:"moveLease,omitempty"`
	// MoveRestore: the helper restores files over a copy's volumes,
	// removing what the point lacks (RestoreTarget.Over), and proves a part
	// user on a copy (DBUserProveCopy) (#546). A move needs it on the
	// server it moves to.
	MoveRestore bool `json:"moveRestore,omitempty"`
	// MoveForward: the helper's proxy forwards a route to another server
	// (Route.Forward), as the server an app moved from does (#546).
	MoveForward bool `json:"moveForward,omitempty"`
	// PreviewWalls: the helper closes a pull request's preview off from
	// the server (#1306, decision 0019 "Previews can't reach the server"):
	// an IPv4-only network with firewall rules, pinned resolvers and a
	// process limit. The control server runs no preview on a helper
	// without it.
	PreviewWalls bool `json:"previewWalls,omitempty"`
	// PreviewBuilder: the helper builds a job marked BuildJob.Preview only
	// in its walled preview builder (#1306, owner's review of #1403, 1).
	// A helper without it ignores the mark and would build in the app
	// builder, with production's cache: the control server builds no
	// preview there.
	PreviewBuilder bool `json:"previewBuilder,omitempty"`
	// SFTP: the helper runs SFTP for one volume when the desired state
	// lists it (Desired.SFTP, #815, decision 0021).
	SFTP bool `json:"sftp,omitempty"`
	// MySQLParts: the helper does a MariaDB or MySQL part's jobs (#96):
	// its apps' users, its backups and restores, its terminal. An older
	// helper would run the part and refuse them, so the app would deploy
	// with a user that is never made (#1463 item 5): the control server
	// makes no such part, and deploys none or its apps, there.
	MySQLParts bool `json:"mysqlParts,omitempty"`
	// ClickHouseParts: the helper does a ClickHouse part's jobs (#715):
	// its users, backups and restores. Helpers from 2.4.0 say it.
	ClickHouseParts bool `json:"clickHouseParts,omitempty"`
	// PGVector: the helper makes pgvector's extension in a database on
	// pgvector's image and reads a database's version() (DBQueryAbout)
	// (#1453). Turning pgvector on needs it.
	PGVector bool `json:"pgVector,omitempty"`
}

// MakesPGVector reports whether the helper makes pgvector's extension
// (HelperCaps.PGVector).
func (h Hello) MakesPGVector() bool { return h.Caps != nil && h.Caps.PGVector }

// RunsMySQLParts reports whether the helper does MariaDB and MySQL parts'
// jobs (HelperCaps.MySQLParts).
// Helpers 1.9.0 to 1.9.x ran a MariaDB or MySQL part's jobs before the
// capability was said (#1463 item 34): they count as able too, so a part
// made on 1.9 keeps deploying until 1.10 reaches its server.
func (h Hello) RunsMySQLParts() bool {
	return h.Caps != nil && h.Caps.MySQLParts || versionAtLeast(h.AgentVersion, 1, 9)
}

// RunsClickHouseParts reports whether the helper does ClickHouse parts' jobs
// (HelperCaps.ClickHouseParts).
func (h Hello) RunsClickHouseParts() bool { return h.Caps != nil && h.Caps.ClickHouseParts }

// versionAtLeast reports whether v ("1.9.1", "v1.10.0", "1.9.0-rc.1") is at
// least major.minor. A version that is not one ("dev", "") is not.
func versionAtLeast(v string, major, minor int) bool {
	v = strings.TrimPrefix(v, "v")
	parts := strings.SplitN(v, ".", 3)
	if len(parts) < 2 {
		return false
	}
	ma, err1 := strconv.Atoi(parts[0])
	mi, err2 := strconv.Atoi(strings.SplitN(parts[1], "-", 2)[0])
	if err1 != nil || err2 != nil {
		return false
	}
	return ma > major || ma == major && mi >= minor
}

// UpdateForMySQLWords say what to do on a server whose helper cannot.
const UpdateForMySQLWords = "Update this server's helper (Servers, then the server, then Update the helper), then try again."

// HasPreviewBuilder reports whether the helper builds previews only in its
// preview builder (HelperCaps.PreviewBuilder).
func (h Hello) HasPreviewBuilder() bool { return h.Caps != nil && h.Caps.PreviewBuilder }

// HasPreviewWalls reports whether the helper closes previews off
// (HelperCaps.PreviewWalls).
func (h Hello) HasPreviewWalls() bool { return h.Caps != nil && h.Caps.PreviewWalls }

// TakesWindowedStreams reports whether the helper queues and acknowledges
// the streams sent to it (HelperCaps.InWindow). For an older helper the
// control server sends as before, and that helper's connection waits while
// the stream's reader catches up.
func (h Hello) TakesWindowedStreams() bool { return h.Caps != nil && h.Caps.InWindow }

// GuardsFiles reports whether the helper keeps Files guards (HelperCaps.FilesGuard).
func (h Hello) GuardsFiles() bool { return h.Caps != nil && h.Caps.FilesGuard }

// SupportsTerminals reports whether the helper can run terminals. A helper
// older than Phase 9 sends no caps, and the control server says "Update this
// server's helper to use terminals" instead of waiting for it.
func (h Hello) SupportsTerminals() bool { return h.Caps != nil && h.Caps.Terminals }
