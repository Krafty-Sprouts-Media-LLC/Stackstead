package proto

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// LimitWords says a time limit in words: "1 hour", "3 hours", "90 minutes".
func LimitWords(d time.Duration) string {
	m := int(d.Round(time.Minute) / time.Minute)
	switch {
	case m == 60:
		return "1 hour"
	case m > 60 && m%60 == 0:
		return fmt.Sprintf("%d hours", m/60)
	case m == 1:
		return "1 minute"
	case m > 1:
		return fmt.Sprintf("%d minutes", m)
	}
	return d.Round(time.Second).String()
}

// Backup jobs (Phase 4, docs/superpowers/specs/2026-11-17-phase-4-backups-design.md).
// The control server sends them; the helper runs restic in its pinned image.
// The backup key travels only wrapped to this helper's own key pair
// (internal/keywrap), never in plain form.
const (
	JobKeyMake       JobKind = "keyMake"       // make a workspace's backup key, wrapped to each of WrapTo
	JobKeyWrap       JobKind = "keyWrap"       // open this helper's wrap and wrap the key to each of WrapTo
	JobStorageCheck  JobKind = "storageCheck"  // open (or start) the repository and measure it
	JobBackup        JobKind = "backup"        // back up a service's parts
	JobBackupForget  JobKind = "backupForget"  // apply retention to tagged snapshots, pruning when asked
	JobBackupRestore JobKind = "backupRestore" // restore a snapshot into new volumes or a database copy
	JobVolumeRemove  JobKind = "volumeRemove"  // remove volumes no container uses
	JobBackupTag     JobKind = "backupTag"     // add or remove tags (keep) on a snapshot
	JobBackupList    JobKind = "backupList"    // list every snapshot in the repository (the reconcile, #1217)

	// Changing the backup key (#251, docs/superpowers/specs/2026-12-04-change-backup-key-design.md).
	// Both keys travel only wrapped to this helper.
	JobKeySame   JobKind = "keySame"   // say whether Candidate holds the same key as Wrapped
	JobKeyAdd    JobKind = "keyAdd"    // add NewWrapped's key to the repository, opened with Wrapped's
	JobKeyProve  JobKind = "keyProve"  // open the repository with Wrapped's key alone and read the newest point of each part
	JobKeyRemove JobKind = "keyRemove" // remove the key KeyID, opened with Wrapped's
)

// BackupJob is what a backup job needs. Fields a kind does not use are empty.
type BackupJob struct {
	Repo    Repo     `json:"repo"`
	Wrapped []byte   `json:"wrapped,omitempty"` // the workspace key, wrapped to this helper
	Parts   []string `json:"parts,omitempty"`
	Volumes []string `json:"volumes,omitempty"` // Docker volume names, for the volumes part
	// Database is the database a backup reads; for a restore, the live
	// database the copy is restored beside, which the helper reads the
	// roles of the dump from (#808), or nil.
	Database *DBRef     `json:"database,omitempty"`
	Settings []byte     `json:"settings,omitempty"` // the settings part, as JSON
	Tags     []string   `json:"tags,omitempty"`     // added to every snapshot (service:, run:)
	Keep     *Retention `json:"keep,omitempty"`     // retention after a backup, or for a forget
	Prune    bool       `json:"prune,omitempty"`
	// Verify, with Prune, then reads back one share of the stored data
	// ("3/52": the 3rd of 52 shares) to find damage restic would not see
	// otherwise, such as objects a bucket rule deleted (#601).
	Verify string `json:"verify,omitempty"`
	// SnapshotID is the snapshot a restore reads.
	SnapshotID string         `json:"snapshotId,omitempty"`
	Into       *RestoreTarget `json:"into,omitempty"`
	// WrapTo are raw P-256 public keys to wrap the key to (key jobs).
	WrapTo [][]byte `json:"wrapTo,omitempty"`
	// ForgetIDs are snapshots a forget removes by name (undo points past
	// their 7 days); with them, Keep and Tags are not used.
	ForgetIDs []string `json:"forgetIds,omitempty"`
	// All, with Tags and Keep, forgets every restore point carrying one of
	// the service: tags, kept for good and undo points included, by the
	// names restic lists now (a deleted app's removal, #1170). An older
	// helper ignores it and keeps those, which the control server then
	// forgets by name.
	All bool `json:"all,omitempty"`
	// TagAdd and TagRemove change SnapshotID's tags (JobBackupTag).
	TagAdd    []string `json:"tagAdd,omitempty"`
	TagRemove []string `json:"tagRemove,omitempty"`
	// PITR is a base backup or a generation's removal (proto/walg.go).
	PITR *PITRJob `json:"pitr,omitempty"`
	// Check are the restore points a JobBackupList looks for (#1217, #1223).
	// The helper answers only for these, so the answer stays small however
	// many points the repository holds.
	Check []PointCheck `json:"check,omitempty"`
	// Map is written beside the backups after a backup succeeds, so the
	// bucket says by itself what each folder holds (#1097, bucketmap.go).
	// An older helper ignores it.
	Map []BucketFile `json:"map,omitempty"`
	// Carry, on a restore into a PostgreSQL copy, names databases of the
	// part to copy from the live part (Database) into the copy, and nothing
	// else: just before Apply, those a restore point does not hold get
	// their newest live data (#733 review).
	Carry []string `json:"carry,omitempty"`
	// Freeze, with Carry, closes each live database first (no one can
	// connect) and leaves it closed, so a write after the last copy is
	// refused rather than lost; Apply's switch replaces it (#733 review).
	Freeze bool `json:"freeze,omitempty"`
	// Reopen names live databases of Database to let connections into
	// again, after a frozen Carry, when Apply failed or Undo ran.
	Reopen []string `json:"reopen,omitempty"`
	// NewWrapped is the key a JobKeyAdd adds, wrapped to this helper
	// (#251). The repository is opened with Wrapped's key.
	NewWrapped []byte `json:"newWrapped,omitempty"`
	// Candidate is a key a JobKeySame compares with Wrapped's: the one the
	// owner's browser read from the downloaded kit, wrapped to this helper.
	Candidate []byte `json:"candidate,omitempty"`
	// OpenOnly, on a storage check, opens the storage and never starts one: a
	// key given from the recovery kit is proved by opening the backups it
	// must open, so a wrong kit can never start a store of its own (#1629).
	OpenOnly bool `json:"openOnly,omitempty"`
	// KeyID is the restic key a JobKeyRemove removes. Without it, the job
	// removes the key NewWrapped's key opens, if any (a cancel, which may
	// not know the id when an add's answer was lost).
	KeyID string `json:"keyId,omitempty"`
	// Dump, with the volumes part of a MySQL, MariaDB (#1428) or
	// PostgreSQL (#1559) app part, has the
	// helper dump its databases into its data folder before the files are
	// copied (#1428): files copied while the server runs may not start
	// again, a dump always loads. An older helper ignores it, and its
	// result has no Dumped.
	Dump *VolumeDump `json:"dump,omitempty"`
}

// VolumeDump is the dump a volumes backup takes first. Path is where the
// part's data volume is mounted in its container; the dump is written
// there as DumpFile, so it travels and is restored with the volume.
type VolumeDump struct {
	Engine string `json:"engine"` // "mysql": MySQL or MariaDB; "postgres": PostgreSQL (#1559)
	Path   string `json:"path"`
}

// DumpFile is the dump's name in the data folder. The server ignores a
// plain file there.
const DumpFile = "stackstead-dump.sql"

// ClickHouseDumpFile is a ClickHouse app part's own backup (#2061), in the
// backups folder of its data folder; ClickHouseDumpPart is its name while it
// is written (it must end in .zip for ClickHouse to write one zip file).
const (
	ClickHouseDumpFile = "stackstead-dump.zip"
	ClickHouseDumpPart = "stackstead-dump.part.zip"
)

// What BackupResult.Dumped says of a volumes backup that was asked to dump.
const (
	DumpedDump    = "dump"    // dumped while it ran
	DumpedStopped = "stopped" // not running: its files are whole as they are
	// DumpedOne: dumped while it ran, but only its own database: the part's
	// user is no superuser and no admin password is set (a Bitnami image
	// with POSTGRESQL_USERNAME, #1561 item 3); any other database is in the
	// copied files only.
	DumpedOne = "one"
)

// SQLImage reports whether image is MySQL or MariaDB (the official images
// and those named like them: mariadb, mysql, bitnami/mariadb,
// mysql/mysql-server, percona), by its last path segment without tag.
func SQLImage(image string) bool {
	switch imageName(image) {
	case "mariadb", "mysql", "mysql-server", "percona", "percona-server":
		return true
	}
	return false
}

// ClickHouseImage reports whether image is ClickHouse's own server image
// (#2061): clickhouse/clickhouse-server and the older yandex/clickhouse-server,
// by its last path segment without tag. Other images named clickhouse (an
// exporter, a client) hold no data.
func ClickHouseImage(image string) bool {
	return imageName(image) == "clickhouse-server"
}

// PGImage reports whether image is PostgreSQL (#1559): the official image
// and those built on it and named for it (postgres, bitnami/postgresql,
// postgis/postgis, pgvector/pgvector, timescale/timescaledb), by its last
// path segment without tag. Exact names only: postgres-exporter or
// pgbouncer hold no database.
func PGImage(image string) bool {
	// Supabase's image is named postgres, but its postgres role is not a
	// superuser, so a dump of it may be refused (#1561 item 5): it is copied
	// as files, as before, with the copied-while-running note.
	if strings.Contains(strings.ToLower(image), "supabase/postgres") {
		return false
	}
	switch imageName(image) {
	case "postgres", "postgresql", "postgresql-repmgr", "postgis", "pgvector", "timescaledb", "timescaledb-ha":
		return true
	}
	return false
}

// imageName is an image's last path segment without its tag or digest,
// lowercased.
func imageName(image string) string {
	name := image
	if i := strings.LastIndex(name, "/"); i >= 0 {
		name = name[i+1:]
	}
	if i := strings.IndexAny(name, ":@"); i >= 0 {
		name = name[:i]
	}
	return strings.ToLower(name)
}

// Repo is a restic repository in an S3-compatible bucket. The secret key is
// written to a 0600 file for restic, never to its environment.
type Repo struct {
	URL         string `json:"url"` // s3:https://endpoint/bucket/prefix/stackstead/<workspace>
	Region      string `json:"region,omitempty"`
	AccessKeyID string `json:"accessKeyId"`
	SecretKey   string `json:"secretKey"`
}

// DBRef names a database service and its engine (postgres or redis), and
// for Postgres the user and database the helper's commands run as (empty
// means app, as Stackstead creates them; an imported database keeps its own).
type DBRef struct {
	ServiceID string `json:"serviceId"`
	Engine    string `json:"engine"`
	User      string `json:"user,omitempty"`
	Name      string `json:"name,omitempty"`
	// Also are a PostgreSQL part's other databases, beside Name (#733):
	// each is backed up, restored, moved and given its users with it. An
	// older helper ignores them.
	Also []string `json:"also,omitempty"`
}

// PGAll is every database of a PostgreSQL part: its main one, then Also.
func (d *DBRef) PGAll() []string {
	if d == nil {
		return []string{"app"}
	}
	return append([]string{d.PGName()}, d.Also...)
}

// PGUser is the Postgres user to run as.
func (d *DBRef) PGUser() string {
	if d == nil || d.User == "" {
		return "app"
	}
	return d.User
}

// PGName is the Postgres database to run in.
func (d *DBRef) PGName() string {
	if d == nil || d.Name == "" {
		return "app"
	}
	return d.Name
}

// Retention is restic's --keep-* counts.
type Retention struct {
	Hourly  int `json:"hourly,omitempty"`
	Daily   int `json:"daily,omitempty"`
	Weekly  int `json:"weekly,omitempty"`
	Monthly int `json:"monthly,omitempty"`
}

// RestoreTarget is where a restore writes: new volumes, by the stored
// volume's name, and a database copy.
type RestoreTarget struct {
	Volumes  map[string]string `json:"volumes,omitempty"`
	Database *DBRef            `json:"database,omitempty"`
	// Over restores files over volumes that already hold an earlier copy:
	// what changed is written and what the point lacks is removed (a
	// move's last copy, #546). Only a helper with HelperCaps.MoveRestore
	// does it.
	Over bool `json:"over,omitempty"`
	// Users are a MariaDB or MySQL part's apps' users, made again in the
	// copy once the dump is loaded; each signs in and reads its tables.
	Users []MySQLUser `json:"users,omitempty"`
}

// BackupResult is what a backup job reports.
type BackupResult struct {
	SnapshotIDs map[string]string `json:"snapshotIds,omitempty"` // by part
	// Databases are the PostgreSQL databases a database backup holds
	// (#733), or a MariaDB or MySQL one's (#96); empty from a helper older
	// than that.
	Databases []string `json:"databases,omitempty"`
	// Kept, on a PostgreSQL restore, are the databases of the part the
	// restore point does not hold: the copy got their live data, so a
	// restore keeps it (#733 review).
	Kept []string `json:"kept,omitempty"`
	// Stopped, on a failed PostgreSQL restore, are the databases whose live
	// data could not be kept because the live part is not running: start it
	// first (#733 review 4).
	Stopped []string `json:"stopped,omitempty"`
	Bytes   int64    `json:"bytes,omitempty"` // added to the repository
	// SourceBytes is the size of what the backup read (restic's
	// total_bytes_processed): the data's own size, for a move's disk check
	// (#1395 item 3). 0 from a helper before 1.11.2.
	SourceBytes int64    `json:"sourceBytes,omitempty"`
	RepoBytes   int64    `json:"repoBytes,omitempty"` // the repository's size
	Wraps       [][]byte `json:"wraps,omitempty"`     // in WrapTo's order
	Tables      []Count  `json:"tables,omitempty"`
	// Owners says how a PostgreSQL restore's tables came back (#1268):
	// OwnersKept, or OwnersNone (owned by the database's main user, as
	// before 1.6.1; OwnersWhy says why). "" from an older helper.
	Owners    string `json:"owners,omitempty"`
	OwnersWhy string `json:"ownersWhy,omitempty"`
	// NoLogin are the roles the restore made without a login: none was
	// found to copy with its password.
	NoLogin []string `json:"noLogin,omitempty"`
	SQLite  bool     `json:"sqlite,omitempty"` // a backed-up volume holds a live database's files (LiveDB says which)
	// LiveDB names the database engine whose files a backed-up volume holds
	// ("SQLite", "MySQL", "MongoDB", "PostgreSQL"), or "" (#599). Copied while
	// the app runs, such files may not start again.
	LiveDB string `json:"liveDb,omitempty"`
	// Dumped says how a volumes backup asked to Dump made the database
	// safe to restore: DumpedDump or DumpedStopped. "" when not asked, or
	// from an older helper (#1428).
	Dumped   string `json:"dumped,omitempty"`
	Settings []byte `json:"settings,omitempty"`
	// Damage is what a Verify found wrong with the repository, or "".
	Damage string `json:"damage,omitempty"`
	// Saved is what this backup counted (tables, keys or files). Nil when
	// the helper did not count (settings, or an older helper).
	Saved *BackupSaved `json:"saved,omitempty"`
	// Base is the base backup a JobPITRBase took.
	Base *PITRBase `json:"base,omitempty"`
	// Restored is how a JobPITRRestore ended.
	Restored *PITRRestored `json:"restored,omitempty"`
	// Expiry is what a storage test found when it read the bucket's
	// lifecycle rules (#777). Nil from an older helper.
	Expiry *ExpiryCheck `json:"expiry,omitempty"`
	// MapError is why the bucket's map could not be written, or "". The
	// backup itself is safe either way.
	MapError string `json:"mapError,omitempty"`
	// Forgotten are the restore points (full names) the retention forget
	// after a backup removed, so the control server stops offering them for
	// restore (#1169). Nil from an older helper.
	Forgotten []string `json:"forgotten,omitempty"`
	// Listed says a JobBackupList read the whole repository; Missing and
	// Renamed are then what it found for the job's Check (CheckPoints). A
	// listing restic warned about is never reported (#1217).
	Listed bool `json:"listed,omitempty"`
	// Checked says the helper answered for the job's Check; a helper too old
	// to (it lists without answering) leaves it false (#1232).
	Checked bool `json:"checked,omitempty"`
	// Total is how many restore points the listing held. A listing that held
	// none judges nothing (#1223).
	Total   int               `json:"total,omitempty"`
	Missing []string          `json:"missing,omitempty"`
	Renamed map[string]string `json:"renamed,omitempty"`
	// Key is what a key job found (#251).
	Key *KeyResult `json:"key,omitempty"`
}

// KeyResult is what a key job found (#251).
type KeyResult struct {
	// Same answers a JobKeySame.
	Same bool `json:"same,omitempty"`
	// NewID is the restic id of the key a JobKeyAdd added (or found added
	// already), and OldID the id of the key it opened with.
	NewID string `json:"newId,omitempty"`
	OldID string `json:"oldId,omitempty"`
	// Already says the new key was in the repository before this job, so
	// it was not added a second time.
	Already bool `json:"already,omitempty"`
	// Read are the restore points a JobKeyProve read back, one line each.
	Read []string `json:"read,omitempty"`
	// Gone says the key a JobKeyRemove names was not in the repository
	// (removed before, or never added).
	Gone bool `json:"gone,omitempty"`
	// Refused says a JobKeyProve failed on the key or the data, not on
	// reaching the storage: the change stops, where a storage that did not
	// answer is only tried again.
	Refused bool `json:"refused,omitempty"`
}

// ValidResticKeyID reports whether id can be a restic key's id: it reaches
// restic as an argument, so nothing else passes.
func ValidResticKeyID(id string) bool {
	if len(id) < 8 || len(id) > 64 {
		return false
	}
	for _, c := range id {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// How a PostgreSQL restore's tables came back (BackupResult.Owners).
const (
	OwnersKept = "kept"
	OwnersNone = "none"
)

// What a storage test found about the bucket's expiry rules.
const (
	ExpiryNone      = "none"      // no rule deletes anything under stackstead/
	ExpiryRules     = "rules"     // at least one rule would
	ExpiryUnchecked = "unchecked" // the provider could not say
)

// ExpiryCheck is the answer to "would the bucket delete what Stackstead
// keeps in it?".
type ExpiryCheck struct {
	State  string   `json:"state"`
	Rules  []string `json:"rules,omitempty"`  // names of the rules that would, for ExpiryRules
	Prefix string   `json:"prefix,omitempty"` // the folder Stackstead writes to, such as stackstead/
	Reason string   `json:"reason,omitempty"` // why the provider could not say, for ExpiryUnchecked
	Hint   string   `json:"hint,omitempty"`   // where to look by hand, when the provider is known
	Detail string   `json:"detail,omitempty"` // the provider's own error code and message, for the control server's log
}

// BackupSaved is how many PostgreSQL tables, Redis keys or volume files a
// backup put away. Zero is a real count; absence of Saved on the result
// means nothing was recorded.
type BackupSaved struct {
	Tables int64 `json:"tables,omitempty"`
	Keys   int64 `json:"keys,omitempty"`
	Files  int64 `json:"files,omitempty"`
	// Objects are a MariaDB or MySQL backup's counts per database, read
	// from the dump as it streamed (#96, decision 0020 section 2); Tables
	// is their tables added up.
	Objects []DBObjects `json:"objects,omitempty"`
	// Rows are a ClickHouse backup's tables and their rows, read from the
	// backup itself (#715, decision 0015 section 4); Tables is how many.
	Rows []TableRows `json:"rows,omitempty"`
}

// TableRows is one ClickHouse table and its rows. Counted is false for a
// table whose rows a backup cannot say (not a MergeTree table).
type TableRows struct {
	Database string `json:"database"`
	Table    string `json:"table"`
	Rows     int64  `json:"rows"`
	Counted  bool   `json:"counted"`
}

// DBObjects are what one MariaDB or MySQL database holds.
type DBObjects struct {
	Database   string `json:"database"`
	Tables     int64  `json:"tables"`
	Views      int64  `json:"views"`
	Procedures int64  `json:"procedures"`
	Functions  int64  `json:"functions"`
	Triggers   int64  `json:"triggers"`
	Events     int64  `json:"events"`
	// NotTransactional are its tables that are not InnoDB (MyISAM, Aria):
	// a dump reads them outside the moment the others are read at.
	NotTransactional []string `json:"notTransactional,omitempty"`
}

// MySQLUser is an app's MariaDB or MySQL user that a restore makes again in
// the copy, as a dump holds no users (#96, #1442.5): the app signs in as
// before once the copy takes the part's place.
type MySQLUser struct {
	Name      string   `json:"name"`
	Password  string   `json:"password"`
	Databases []string `json:"databases"`
}

// Count is a table's rows, or a Redis database's keys.
type Count struct {
	Name string `json:"name"`
	N    int64  `json:"n"`
}

// PointCheck is a restore point a listing looks for: its recorded name and
// the run whose run: tag it carries.
type PointCheck struct {
	Name string `json:"name"`
	Run  string `json:"run,omitempty"`
}

// ListedPoint is a restore point a listing found: its full name and the
// run of its run: tag, if any.
type ListedPoint struct {
	Name string
	Run  string
}

// CheckPoints is what a listing says about each point looked for. A point
// is there when a listed name is its name, or starts with it when it is
// shorter than restic's 64 (named by an older helper). One not there by
// name but whose run's tag one listed point carries is renamed to that
// point (a keep whose answer was lost); several such leave it as it is.
// Any other is missing.
func CheckPoints(listed []ListedPoint, check []PointCheck) (missing []string, renamed map[string]string) {
	names := make(map[string]bool, len(listed))
	byRun := map[string][]string{}
	for _, l := range listed {
		names[l.Name] = true
		if l.Run != "" {
			byRun[l.Run] = append(byRun[l.Run], l.Name)
		}
	}
	var sorted []string // for names shorter than restic's, by prefix
	shortHere := func(name string) bool {
		if len(name) >= 64 {
			return false
		}
		if sorted == nil {
			sorted = make([]string, 0, len(listed))
			for _, l := range listed {
				sorted = append(sorted, l.Name)
			}
			slices.Sort(sorted)
		}
		i, _ := slices.BinarySearch(sorted, name)
		return i < len(sorted) && strings.HasPrefix(sorted[i], name)
	}
	missing = []string{}
	renamed = map[string]string{}
	for _, c := range check {
		if c.Name == "" || names[c.Name] || shortHere(c.Name) {
			continue
		}
		switch by := byRun[c.Run]; {
		case c.Run != "" && len(by) == 1:
			renamed[c.Name] = by[0]
		case c.Run != "" && len(by) > 1:
			// There, under one of several names: left as it is.
		default:
			missing = append(missing, c.Name)
		}
	}
	return missing, renamed
}
