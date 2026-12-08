// Bringing an existing MariaDB or MySQL's data into a managed part (#96,
// decision 0020 section 7): a Compose stack's data volume that already
// holds data, or a running MariaDB/MySQL app part ("Make it a managed
// database"). Either way the data comes over by a dump streamed into the
// new part, never by adopting the old files, and the old data is never
// written to.
package proto

import (
	"crypto/sha256"
	"encoding/hex"
)

// JobMySQLImport looks at, or moves, an existing MariaDB or MySQL's data.
const JobMySQLImport JobKind = "mysqlImport"

// MySQLImportJob is a JobMySQLImport's work. From is either Volume (with
// Image) or Part.
type MySQLImportJob struct {
	// Volume is a Compose stack's data volume on this server. Its data is
	// read from a throwaway copy, by a server of Image, the exact image ID
	// the data last ran on (found by Look); the volume is mounted read-only
	// for the copy and nothing else.
	Volume string `json:"volume,omitempty"`
	Image  string `json:"image,omitempty"`
	// Part is a running MariaDB/MySQL app part, with its root password
	// (sent like the other secrets of a job, written only into a file only
	// root reads inside the part, and removed after).
	Part         string `json:"part,omitempty"`
	RootPassword string `json:"rootPassword,omitempty"`
	// Look only looks: what is there, its version, its databases and their
	// sizes, and whether the server has room. Nothing is started, stopped
	// or written.
	Look bool `json:"look,omitempty"`
	// Writable only makes Part writable again: an undo after the control
	// server stopped mid-copy, when the helper could not (MySQL keeps
	// super_read_only until it is turned off; MariaDB's lock went with its
	// session).
	Writable bool `json:"writable,omitempty"`
	// ReleaseOnly, with Writable, only lets Part run again: its hold after a
	// copy ends, and nothing is read or set in MySQL (no root needed). An
	// owner said it is writable by hand (#1574). Sent with Writable so a
	// helper that does not know it still only releases, never copies.
	ReleaseOnly bool `json:"releaseOnly,omitempty"`
	// ReadOnly and SuperReadOnly are what Writable sets back on MySQL:
	// "0" or "1", as the look found them before the copy (empty: "0").
	ReadOnly      string `json:"readOnly,omitempty"`
	SuperReadOnly string `json:"superReadOnly,omitempty"`
	// Into is the new managed part, running, with no data yet. Users are
	// the apps' users to make in it, on the databases each is given (kept:
	// they come with the dump), and to sign in with and read every table.
	Into  DBRef       `json:"into"`
	Users []MySQLUser `json:"users,omitempty"`
}

// MySQLImportResult is what a JobMySQLImport found or did.
type MySQLImportResult struct {
	// Engine and Version are the source's ("mariadb", "11.4.5").
	Engine  string `json:"engine,omitempty"`
	Version string `json:"version,omitempty"`
	// Image is the image ID the volume's data last ran on (Look). Empty
	// when it is not known: the last container that held the volume is
	// gone, or its image is no longer on the server. ImageWords says why.
	Image      string `json:"image,omitempty"`
	ImageWords string `json:"imageWords,omitempty"`
	// ReadOnly and SuperReadOnly are a MySQL part's read_only and
	// super_read_only ("0" or "1"), read before anything changes, for an
	// undo to set back.
	ReadOnly      string `json:"readOnly,omitempty"`
	SuperReadOnly string `json:"superReadOnly,omitempty"`
	// Empty says the volume does not exist or holds no data: a new part
	// starts empty.
	Empty bool `json:"empty,omitempty"`
	// Databases are the source's databases but the server's own, with
	// their size on disk.
	Databases []MySQLFound `json:"databases,omitempty"`
	// Bytes is the data's size: the volume's, or the databases' sum.
	Bytes int64 `json:"bytes,omitempty"`
	// Room is why the server has no room for the work, or "".
	Room string `json:"room,omitempty"`
	// Saved and Tables are what the new part holds after the move, as a
	// restore checks it; they matched the source.
	Saved  *BackupSaved `json:"saved,omitempty"`
	Tables []Count      `json:"tables,omitempty"`
	// Owners are the locked users made to define each database's views,
	// routines, triggers and events.
	Owners []string `json:"owners,omitempty"`
}

// MySQLFound is one database found in a source.
type MySQLFound struct {
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
}

// MySQLOwner is the locked user that owns database's views, routines,
// triggers and events in a part an import made (decision 0020 section 7):
// <database>_owner, or, past MySQL's 32 characters, the database's start
// and a short hash of its whole name. It never signs in. App users never
// end in _owner, so the names never meet.
func MySQLOwner(database string) string {
	const suffix = "_owner"
	if len(database)+len(suffix) <= 32 {
		return database + suffix
	}
	sum := sha256.Sum256([]byte(database))
	return database[:32-len(suffix)-9] + "_" + hex.EncodeToString(sum[:])[:8] + suffix
}
