// Look inside a database (Phase 9 database tools): a helper job that lists
// a PostgreSQL database's tables or runs one question in SQL as Stackstead's
// read-only user, and later (owners) tries or runs a change. Brain -> helper
// as a Job; the answer comes back on the JobResult. Results only travel to
// the person who asked; they are never stored.
package proto

import (
	"regexp"
	"strings"
	"time"
)

// JobDBQuery looks inside a database.
const JobDBQuery JobKind = "dbQuery"

// What a JobDBQuery does.
const (
	DBQueryTables = "tables" // the tables, largest first
	DBQueryRead   = "read"   // one question, as the read-only user
	DBQueryTry    = "try"    // one change, as the changer, rolled back: how many rows
	DBQueryRun    = "run"    // one change, as the changer, for real
	DBQueryStop   = "stop"   // end every change still running in the database
	DBQueryCheck  = "check"  // what a major version upgrade compares (DBCheck)
	// DBQueryMoment names this moment (Phase 9 point-in-time, design 5.4):
	// a restore point called Point, then the WAL file it is in is switched,
	// so it can be sent at once. As the owner.
	DBQueryMoment = "moment"
	// DBQueryAbout reads the server's own version() (#1453): what turning
	// pgvector on reads the Debian release under the database from. As the
	// owner; nothing is changed.
	DBQueryAbout = "about"
)

// momentPoint is a restore point's name: Stackstead's own, never a name a
// person typed, so nothing a person wrote reaches the database.
var momentPoint = regexp.MustCompile(`^stackstead-[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

// ValidMomentPoint reports whether p names a restore point Stackstead made.
func ValidMomentPoint(p string) bool { return momentPoint.MatchString(p) }

// DBMoment is a named moment as the database made it: the restore point's
// position, the WAL file it is in, and the database's own time.
type DBMoment struct {
	LSN     string    `json:"lsn"`
	WALFile string    `json:"walFile"`
	At      time.Time `json:"at"`
}

// PGVectorImage reports whether image is pgvector's (pgvector/pgvector,
// with or without a registry or tag), whose databases get its extension.
func PGVectorImage(image string) bool {
	image, _, _ = strings.Cut(image, "@")
	if i := strings.LastIndex(image, ":"); i > strings.LastIndex(image, "/") {
		image = image[:i]
	}
	return image == "pgvector/pgvector" || strings.HasSuffix(image, "/pgvector/pgvector")
}

// DBQueryJob is a JobDBQuery's question.
type DBQueryJob struct {
	Database DBRef  `json:"database"`
	Mode     string `json:"mode"`
	SQL      string `json:"sql,omitempty"`
	// MaxRows and MaxBytes cap the answer; it says Truncated when it went over.
	MaxRows  int `json:"maxRows,omitempty"`
	MaxBytes int `json:"maxBytes,omitempty"`
	// TimeoutMs bounds a change (try or run) below the helper's own limit:
	// the time left of the window that allows it.
	TimeoutMs int64 `json:"timeoutMs,omitempty"`
	// Point is a moment's restore point (DBQueryMoment).
	Point string `json:"point,omitempty"`
}

// DBQueryResult is a JobDBQuery's answer. Error is the database's own words
// when it refused or failed the question; the job itself still succeeded.
type DBQueryResult struct {
	Columns   []string    `json:"columns,omitempty"`
	Rows      [][]*string `json:"rows,omitempty"` // nil is NULL
	RowCount  int         `json:"rowCount"`
	Truncated bool        `json:"truncated,omitempty"`
	Ms        int64       `json:"ms"`
	Error     string      `json:"error,omitempty"`
	Tables    []DBTable   `json:"tables,omitempty"`
	// Affected is how many rows a change (try or run) changed or would change.
	Affected int64 `json:"affected"`
	// Check is a check's answer.
	Check *DBCheck `json:"check,omitempty"`
	// Moment is a named moment's restore point.
	Moment *DBMoment `json:"moment,omitempty"`
	// Version is the server's version() (DBQueryAbout).
	Version string `json:"version,omitempty"`
}

// DBCheck is what a major version upgrade compares between the old database
// and the new one (design 5.5): every table's exact rows, its columns and
// indexes, and a fingerprint of its contents; every sequence's last value;
// how many views. Only counts and fingerprints, never a row.
type DBCheck struct {
	Tables    []DBCheckTable `json:"tables"`
	Sequences []DBCheckSeq   `json:"sequences"`
	Views     int64          `json:"views"`
}

// DBCheckTable is one table in a DBCheck. Hash is an MD5 over every row's
// text, in a fixed order; it is empty when the table is over a million rows
// or has floating-point columns, whose text can differ between versions.
type DBCheckTable struct {
	Name    string `json:"name"`
	Columns string `json:"columns"`
	Indexes int64  `json:"indexes"`
	Rows    int64  `json:"rows"`
	Hash    string `json:"hash,omitempty"`
}

// DBCheckSeq is one sequence's last value (nil: never used).
type DBCheckSeq struct {
	Name string `json:"name"`
	Last *int64 `json:"last"`
}

// DBTable is one table: its size with indexes and rows (Estimated over a
// million, from PostgreSQL's statistics rather than a count).
type DBTable struct {
	Name      string `json:"name"`
	SizeBytes int64  `json:"sizeBytes"`
	Rows      int64  `json:"rows"`
	Estimated bool   `json:"estimated"`
	// From is the table as SQL names it, quoted, and Columns are its columns
	// in order (#2467). Helpers before 3.3.0 send neither.
	From    string     `json:"from,omitempty"`
	Columns []DBColumn `json:"columns,omitempty"`
}

// DBColumn is one column of a table: its type as the database writes it, and
// whether it is part of the primary key.
type DBColumn struct {
	Name string `json:"name"`
	Type string `json:"type"`
	Key  bool   `json:"key,omitempty"`
}
