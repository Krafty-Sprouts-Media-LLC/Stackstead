// Moving a PostgreSQL database to a new major version (Phase 9 database
// tools, task 11, design 5.5): a helper job that streams a dump of one
// running database container into another, on the new version, in one
// transaction. The brain stops the apps first and checks both after.
package proto

// JobDBMove dumps the database From and restores it into Into.
const JobDBMove JobKind = "dbMove"

// DBMoveJob is a JobDBMove's work. Both are databases on this server, with
// the same owner user and database name.
type DBMoveJob struct {
	From DBRef `json:"from"`
	Into DBRef `json:"into"`
	// RoomOnly only checks there is room for the move (the database's size
	// plus 20%), before anything stops; Into is not needed.
	RoomOnly bool `json:"roomOnly,omitempty"`
	// Volume is a MariaDB database's move to a newer line (#96, decision
	// 0020 section 5, as the owner decided on 2026-12-07): its data volume,
	// with the database stopped, is copied file for file into a new
	// volume, which the new line upgrades on its first start. The old
	// volume is only read. With RoomOnly, only the room for the copy is
	// checked, and the database may run.
	Volume *DBVolumeCopy `json:"volume,omitempty"`
	// CleanStop stops a MariaDB database with a full shutdown
	// (innodb_fast_shutdown 0) and keeps it held stopped, before its files
	// are copied for a line move; Release lets it run again on the move's
	// undo (#1510 item 4).
	CleanStop bool `json:"cleanStop,omitempty"`
	Release   bool `json:"release,omitempty"`
}

// DBVolumeCopy is a copy of a database's data volume, both named as on the
// server. Image is the one the data runs on, which does the copy.
type DBVolumeCopy struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Image string `json:"image"`
}
