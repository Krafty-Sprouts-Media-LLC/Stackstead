// Files (issue #815): a part's named volume is read and changed through a
// short-lived helper container that mounts only that volume and runs as the
// part's user. The helper starts it from its own executable (the "files"
// command), so no other program is needed in the image. Brain -> helper as a
// Job; the answer comes back on the JobResult. Contents travel only to the
// person who asked and are never logged.
package proto

import "time"

// JobFiles runs one file operation inside a volume.
const JobFiles JobKind = "files"

// What a JobFiles does.
const (
	FilesList   = "list"
	FilesRead   = "read"
	FilesWrite  = "write"
	FilesMkdir  = "mkdir"
	FilesRename = "rename"
	FilesDelete = "delete"
	// FilesStat answers one name's entry (none when it is not there) and the
	// volume's free bytes, so an upload can be refused before it is sent.
	FilesStat = "stat"
	// Streamed operations: their bytes travel as binary frames on the job's
	// Stream (see FilesStreamBase), not in the JSON answer.
	FilesGet = "get" // a file's bytes out, to the person who downloads it
	FilesTar = "tar" // a folder as .tar.gz out; IncludeSecret keeps secret names in
	FilesPut = "put" // bytes in from the person who uploads, written as the file Path
)

// FilesStreamBase is the first stream id of Files transfers. Image copies use
// ids from CopyStreamBase up to here, so one binary frame always names one kind
// of stream.
const FilesStreamBase uint32 = 3 << 30

// Flow control for downloads (#1078), as for tunnels (#100): the control
// server asks for a window in FilesJob.Window; the helper says it keeps to it
// with an empty TunnelAck on the job's stream, then sends at most a window of
// bytes the control server has not acknowledged. Acknowledgements are
// TunnelAck messages on the stream's id, and a TunnelClose on it stops the
// download on the helper (the person stopped reading).
const (
	// FilesWindow is how many unacknowledged download bytes a helper may
	// have in flight: about 80 MB/s at 50 ms between the servers.
	FilesWindow = 4 << 20
	// FilesAckEvery is how many read bytes the control server gathers
	// before it acknowledges them.
	FilesAckEvery = FilesWindow / 4
	// FilesQueueMax bounds a download's queue on the control server: the
	// window plus a frame, with room to spare.
	FilesQueueMax = 2 * FilesWindow
)

// FilesMaxText is the most a read or write carries (1 MiB), and the most a
// listing returns in one job before it says Truncated.
const (
	FilesMaxText    = 1 << 20
	FilesMaxEntries = 1000
)

// Refusal codes in FilesResult.Code (#1234): the helper would not take the
// step, for a reason the tab answers in its own way.
const (
	FilesExists  = "exists"  // an upload without Replace found the name there
	FilesChanged = "changed" // a save found the file changed (or gone) since it was opened
	FilesSecret  = "secret"  // a folder holds a secret-looking file the person may not open
	FilesNoRoom  = "space"   // an upload would leave less than FilesUploadMargin free
)

// FilesUploadMargin is what an upload must leave free on the volume's disk, so
// an upload never fills the disk the app and its database write to.
const FilesUploadMargin int64 = 1 << 30

// FilesJob is one file operation. Paths are relative to the volume root and
// already cleaned by the control server; the helper cleans them again.
type FilesJob struct {
	Volume   string `json:"volume"`             // the Docker volume's name
	User     string `json:"user,omitempty"`     // the part's user; empty for the image's
	ReadOnly bool   `json:"readOnly,omitempty"` // a read-only volume: no change at all
	Op       string `json:"op"`
	Path     string `json:"path,omitempty"`
	To       string `json:"to,omitempty"`      // rename's new path
	Content  []byte `json:"content,omitempty"` // write's text
	// IncludeSecret keeps secret-looking names in a tar (admins and owners).
	IncludeSecret bool `json:"includeSecret,omitempty"`
	// Size is the exact number of bytes an upload (put) must bring. A stream
	// that ends sooner (the person's connection dropped) replaces nothing.
	Size int64 `json:"size,omitempty"`
	// Window turns on flow control (#1078, #1110). For a download (get,
	// tar) the helper sends at most this many unacknowledged bytes; for an
	// upload (put) the control server does, and the helper queues what
	// arrives and acknowledges it as the container reads. Zero (an older
	// control server, or an older helper for an upload) means none.
	Window int `json:"window,omitempty"`
	// Replace lets an upload (put) take a name that is there; without it the
	// helper refuses with FilesExists (#1234).
	Replace bool `json:"replace,omitempty"`
	// Base is the Version of the text a write was opened at; the helper
	// refuses with FilesChanged when the file is no longer that.
	Base string `json:"base,omitempty"`
	// NoSecret refuses to delete or rename a folder holding a secret-looking
	// file (a person below admin), with FilesSecret.
	NoSecret bool `json:"noSecret,omitempty"`
}

// FileEntry is one name in a folder.
type FileEntry struct {
	Name    string    `json:"name"`
	Kind    string    `json:"kind"` // "file", "dir", "link" or "other"
	Size    int64     `json:"size"`
	Changed time.Time `json:"changed"`
}

// FilesResult is what a JobFiles found or did. Error is the helper's words
// for a refusal; the job itself still ran.
type FilesResult struct {
	Entries   []FileEntry `json:"entries,omitempty"`
	Truncated bool        `json:"truncated,omitempty"`
	Content   []byte      `json:"content,omitempty"`
	Error     string      `json:"error,omitempty"`
	// Code names a refusal the tab answers in its own way (FilesExists ...).
	Code string `json:"code,omitempty"`
	// Free is the volume's free bytes (stat).
	Free int64 `json:"free,omitempty"`
}
