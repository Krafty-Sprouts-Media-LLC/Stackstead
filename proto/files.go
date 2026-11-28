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
)

// FilesMaxText is the most a read or write carries (1 MiB), and the most a
// listing returns in one job before it says Truncated.
const (
	FilesMaxText    = 1 << 20
	FilesMaxEntries = 1000
)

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
}
