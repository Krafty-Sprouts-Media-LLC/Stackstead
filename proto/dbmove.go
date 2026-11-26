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
}
