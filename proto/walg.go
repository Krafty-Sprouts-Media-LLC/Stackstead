package proto

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Sending a PostgreSQL database's changes off the server as they happen
// (Phase 9 point-in-time, docs/superpowers/specs/2026-11-26-phase-9-point-in-time-design.md).
// No storage secret and no WAL-G key is ever inside a database's container
// (owner's decision, 2026-11-26): archive_command only copies each WAL file
// into the database's spool folder, and the helper, outside the container,
// sends it with WAL-G and removes it once the storage has it.
const (
	// WALSpoolDir is the database's spool folder inside its container. Each
	// timeline has a folder of its own there (WALSpoolPath).
	WALSpoolDir = "/var/lib/stackstead/walspool"
	// ArchiveOnFlag is the setting that turns archiving on; a copy gets
	// ArchiveOffFlag in its place.
	ArchiveOnFlag  = "archive_mode=on"
	ArchiveOffFlag = "archive_mode=off"
)

// WALSpoolPath is where archive_command puts one timeline's files. A
// timeline is the database's history since it was made, or since a restore,
// an Undo or a major version upgrade replaced its data: a copy that starts
// on replaced data spools into another folder, which the helper sends to
// another place, so it can never send into the place the data it replaced
// sent to.
func WALSpoolPath(timeline string) string { return WALSpoolDir + "/" + timeline }

// ValidTimeline reports whether t can name a timeline folder.
func ValidTimeline(t string) bool {
	if t == "" || len(t) > 64 {
		return false
	}
	for _, c := range t {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') && c != '-' {
			return false
		}
	}
	return true
}

// ArchiveFlags are the PostgreSQL settings that spool each change for one
// timeline. The copy keeps the WAL file's own time (cp -p), which is when
// its last change was written, so the window never claims a later second
// than was in it. The copy is made under a dot name, flushed to disk, renamed and
// the folder flushed, and only then does archive_command succeed, so
// PostgreSQL keeps a WAL file until the spooled copy is safe. A missing
// folder fails the copy, and PostgreSQL keeps the file and tries again.
// archive_timeout spools at least once a minute while there are writes.
func ArchiveFlags(timeline string) []string {
	d := WALSpoolPath(timeline)
	return []string{
		"-c", ArchiveOnFlag,
		"-c", "archive_command=cp -p %p " + d + "/.%f.part && sync " + d + "/.%f.part && mv -f " + d + "/.%f.part " + d + "/%f && sync " + d,
		"-c", "archive_timeout=60s",
	}
}

// ArchiveTimeline is the timeline whose spool folder cmd's archive_command
// copies into, or "" when cmd does not archive. The helper uses it to make
// that folder before a database's first start (#903): the mount holds only
// the database's own folder, never the timeline's inside it.
func ArchiveTimeline(cmd []string) string {
	if !Archives(cmd) {
		return ""
	}
	const mark = "archive_command=cp -p %p " + WALSpoolDir + "/"
	for _, a := range cmd {
		if rest, ok := strings.CutPrefix(a, mark); ok {
			if t, _, found := strings.Cut(rest, "/"); found && ValidTimeline(t) {
				return t
			}
		}
	}
	return ""
}

// Archives reports whether a container started with cmd sends its changes.
func Archives(cmd []string) bool { return slices.Contains(cmd, ArchiveOnFlag) }

// ArchiveOff is cmd with archiving off: what a test copy of a database runs,
// so it never writes into live's archive.
func ArchiveOff(cmd []string) []string {
	out := slices.Clone(cmd)
	for i, a := range out {
		if a == ArchiveOnFlag {
			out[i] = ArchiveOffFlag
		}
	}
	return out
}

// Archive is where the helper sends one database's spooled changes. It
// travels in Desired, beside the services and never inside one, so it is
// not part of a version's spec, never reaches the container and a test copy
// never gets it.
type Archive struct {
	ServiceID string `json:"serviceId"`
	// Timeline names the spool folder (WALSpoolPath).
	Timeline string `json:"timeline"`
	// Off means no backup policy covers the database: nothing is kept, and
	// the helper removes spooled files without sending them.
	Off bool `json:"off,omitempty"`
	// Keep means the control server could not say this time (a passing
	// error): the helper goes on as it was, and spooled files wait.
	Keep bool `json:"keep,omitempty"`
	// Repo is the storage of the database's generation (its policy's
	// first storage when the generation started); WAL-G writes under
	// Prefix in its bucket (WALPrefix).
	Repo   Repo   `json:"repo,omitzero"`
	Prefix string `json:"prefix,omitempty"`
	// Wrapped is the workspace backup key, wrapped to this helper. The
	// helper derives the database's WAL-G key from it in memory.
	Wrapped []byte `json:"wrapped,omitempty"`
}

// WALPrefix is where one generation of a database's changes goes, under its
// storage's own prefix: stackstead/wal/<database id>/<generation id>. A
// generation holds one timeline alone.
func WALPrefix(serviceID, generation string) string {
	return "stackstead/wal/" + serviceID + "/" + generation
}

// WALPrefixKey is WALPrefix written with generation keyGen of the
// workspace's backup key (#251): generation 1 is WALPrefix itself, so
// nothing written before key generations moves; a later one adds /g<n>.
// A WAL file is read with the key of the generation its prefix names.
func WALPrefixKey(serviceID, generation string, keyGen int) string {
	if keyGen <= 1 {
		return WALPrefix(serviceID, generation)
	}
	return WALPrefix(serviceID, generation) + "/g" + strconv.Itoa(keyGen)
}

// KeyGenOf is the backup key generation a WAL prefix was written with: 1
// for a prefix with no /g<n>.
func KeyGenOf(prefix string) int {
	i := strings.LastIndex(prefix, "/g")
	if i < 0 {
		return 1
	}
	n, err := strconv.Atoi(prefix[i+2:])
	if err != nil || n < 2 {
		return 1
	}
	return n
}

// ValidWALPrefix reports whether prefix is a generation's place for the
// database serviceID, with or without a key generation's /g<n>, so a
// helper never runs WAL-G on another place.
func ValidWALPrefix(prefix, serviceID string) bool {
	gen, ok := strings.CutPrefix(prefix, "stackstead/wal/"+serviceID+"/")
	if !ok || !ValidTimeline(serviceID) {
		return false
	}
	if tl, kg, has := strings.Cut(gen, "/g"); has {
		n, err := strconv.Atoi(kg)
		return err == nil && n >= 2 && strconv.Itoa(n) == kg && ValidTimeline(tl)
	}
	return ValidTimeline(gen)
}

// Base backups and removal of a generation (Phase 9 point-in-time, task 2).
// Both run in the helper's backup slot. The key travels wrapped, as for
// every backup job.
const (
	// JobPITRBase takes a base backup of a database that keeps every change,
	// with WAL-G in a one-off container beside the database (never in it),
	// then removes the base backups and changes no longer needed to go back
	// to KeepFrom.
	JobPITRBase JobKind = "pitrBase"
	// JobPITRDrop removes a whole generation from its storage.
	JobPITRDrop JobKind = "pitrDrop"
	// JobPITRRestore builds a test copy's PostgreSQL data from a base
	// backup and its changes up to a second or a named moment (task 5),
	// with WAL-G in a one-off container on the copy's new volumes, before
	// the copy starts. The live database is never touched.
	JobPITRRestore JobKind = "pitrRestore"
)

// PITRPart is one key generation's place in a restore (#251): its WAL-G
// prefix and the workspace key of that generation, wrapped to the helper.
// The helper derives the database's WAL-G key from it and fetches what
// that prefix holds with that key alone.
type PITRPart struct {
	Prefix  string `json:"prefix"`
	Wrapped []byte `json:"wrapped"`
}

// PITRJob is what a base backup or a removal needs, beside BackupJob's Repo,
// Wrapped and (for a base backup) Database.
type PITRJob struct {
	ServiceID string `json:"serviceId"`
	Prefix    string `json:"prefix"`
	// KeepFrom is the oldest second the window must still reach; base
	// backups older than the newest one at or before it are removed.
	KeepFrom time.Time `json:"keepFrom,omitzero"`
	// A restore (JobPITRRestore): the base backup to start from, where to
	// stop (a second, or a named moment's restore point), and the copy's new
	// volume for each of the live database's volumes.
	Base       string            `json:"base,omitempty"`
	TargetTime time.Time         `json:"targetTime,omitzero"`
	TargetName string            `json:"targetName,omitempty"`
	Into       map[string]string `json:"into,omitempty"`
	// LastFile is the last WAL file the restore replays, fixed when the
	// job starts: the generation's newest confirmed send (or an earlier
	// file that already reaches past the second), or the file a named
	// moment is in. Nothing after it is fetched, so a copy never holds a
	// change the window did not promise.
	LastFile string `json:"lastFile,omitempty"`
	// Parts is a restore's places, one for each backup key generation its
	// changes were written with, oldest first (#251). Each file is fetched
	// from the part that holds it, with that part's key. Prefix and
	// BackupJob.Wrapped are the first part, for a helper from before key
	// generations.
	Parts []PITRPart `json:"parts,omitempty"`
}

// walSegment is a WAL file's name: timeline, log and segment, in hex.
var walSegment = regexp.MustCompile(`^[0-9A-F]{24}$`)

// ValidWALSegment reports whether f names a WAL segment file.
func ValidWALSegment(f string) bool { return walSegment.MatchString(f) }

// WALSegmentOf is the segment a sent file belongs to: the file itself, or
// the segment a backup label file names ("…0002.00000028.backup"). A
// timeline's history file, or a partial segment, belongs to none: "".
func WALSegmentOf(f string) string {
	if len(f) < 24 || !walSegment.MatchString(f[:24]) {
		return ""
	}
	if len(f) == 24 || strings.HasSuffix(f, ".backup") {
		return f[:24]
	}
	return ""
}

// PITRRestored is how a JobPITRRestore ended. ReachedEnd: nothing changed
// between the last change sent and the second asked for, so the copy
// replayed to the end of what was sent; LastChange is the last change it
// replayed, when the database said.
type PITRRestored struct {
	ReachedEnd bool      `json:"reachedEnd,omitempty"`
	LastChange time.Time `json:"lastChange,omitzero"`
}

// PITRBase is the base backup a JobPITRBase took.
type PITRBase struct {
	Name       string    `json:"name"`
	Bytes      int64     `json:"bytes,omitempty"` // compressed, as stored
	FinishedAt time.Time `json:"finishedAt,omitzero"`
}

// WALState is how one timeline's spool of a database is doing, as the
// helper last saw it (Phase 9 point-in-time, task 3). It rides in Actual.
type WALState struct {
	ServiceID string `json:"serviceId"`
	Timeline  string `json:"timeline"`
	// Prefix is where it sends now: its generation's place.
	Prefix string `json:"prefix,omitempty"`
	// LastSentAt is when the newest file the storage confirmed was
	// finished: every second up to it can be gone back to. LastSentFile is
	// that file's name, and LastOKAt when that send succeeded.
	LastSentAt   time.Time `json:"lastSentAt,omitzero"`
	LastSentFile string    `json:"lastSentFile,omitempty"`
	LastOKAt     time.Time `json:"lastOkAt,omitzero"`
	// LastError is the last failed send, when none succeeded after it.
	LastError   string    `json:"lastError,omitempty"`
	LastErrorAt time.Time `json:"lastErrorAt,omitzero"`
	// Waiting is the spooled files not sent yet, their size, and how long
	// the oldest of them has waited, in seconds (an age, so the control
	// server never compares the helper's clock with its own).
	Waiting           int   `json:"waiting,omitempty"`
	WaitingBytes      int64 `json:"waitingBytes,omitempty"`
	OldestWaitingSecs int64 `json:"oldestWaitingSecs,omitempty"`
	// What PostgreSQL itself says about copying its changes into the
	// spool, when it could be read: the size of its pg_wal folder, how
	// many WAL files wait to be copied (.ready) and the oldest one's age in
	// seconds, and whether the last copy failed (pg_stat_archiver).
	PGWALBytes        int64 `json:"pgWalBytes,omitempty"`
	ArchiveReady      int   `json:"archiveReady,omitempty"`
	ArchiveOldestSecs int64 `json:"archiveOldestSecs,omitempty"`
	ArchiveFailing    bool  `json:"archiveFailing,omitempty"`
	// DroppedAt is when the disk guard last removed waiting changes
	// unsent, to keep the database up; Dropped is how many files.
	DroppedAt time.Time `json:"droppedAt,omitzero"`
	Dropped   int       `json:"dropped,omitempty"`
	// DroppedPrefix is the place the dropped changes were missing from.
	DroppedPrefix string `json:"droppedPrefix,omitempty"`
	// RestartedAt is when the helper last restarted the database so it
	// reaches its spool folder again (#1939). The control server records it
	// once in the app's activity. For a few minutes after it, the copy
	// trouble PostgreSQL still shows is not sent (the repair cleared it).
	RestartedAt time.Time `json:"restartedAt,omitzero"`
}
