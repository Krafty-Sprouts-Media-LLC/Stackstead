package proto

import "slices"

// Sending a PostgreSQL database's changes off the server as they happen
// (Phase 9 point-in-time, docs/superpowers/specs/2026-11-26-phase-9-point-in-time-design.md).
// WAL-G runs inside the database's container from archive_command. Its key
// and storage settings are in a file the helper writes to a memory-only
// folder given to the container; they are never in a DesiredService, the
// container's environment or Docker's config.
const (
	// WALGEnvDir is the memory-only folder inside the database's container.
	// Each timeline of the database has its own walg.env in a folder of its
	// own there (WALGEnvFile).
	WALGEnvDir = "/run/stackstead"
	// WALGBinDir is where the pinned WAL-G binary is, read-only, inside the
	// database's container.
	WALGBinDir = "/opt/stackstead/walg"
	// ArchiveOnFlag is the setting that turns archiving on; a copy gets
	// ArchiveOffFlag in its place.
	ArchiveOnFlag  = "archive_mode=on"
	ArchiveOffFlag = "archive_mode=off"
)

// WALGEnvFile is the file archive_command reads each time, for one
// timeline. A timeline is the database's history since it was made, or
// since a restore, an Undo or a major version upgrade replaced its data: a
// copy that starts on replaced data reads another file, so it can never
// send into the place the data it replaced sent to.
func WALGEnvFile(timeline string) string { return WALGEnvDir + "/" + timeline + "/walg.env" }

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

// ArchiveFlags are the PostgreSQL settings that send each change with WAL-G
// for one timeline. archive_timeout sends at least once a minute while there
// are writes.
func ArchiveFlags(timeline string) []string {
	return []string{
		"-c", ArchiveOnFlag,
		"-c", "archive_command=. " + WALGEnvFile(timeline) + " && wal-g wal-push %p",
		"-c", "archive_timeout=60s",
	}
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

// Archive is where one database sends its changes, for the helper to write
// into the database's memory-only key file. It travels in Desired, beside
// the services and never inside one, so it is not part of a version's spec
// and a test copy never gets it.
type Archive struct {
	ServiceID string `json:"serviceId"`
	// Timeline names the key file's folder (WALGEnvFile).
	Timeline string `json:"timeline"`
	// Off means no backup policy covers the database: nothing is kept, and
	// archive_command reports each file done without sending it.
	Off bool `json:"off,omitempty"`
	// Keep means the control server could not say this time (a passing
	// error): the helper leaves the file it has as it is.
	Keep bool `json:"keep,omitempty"`
	// Repo is the policy's first storage; WAL-G writes under Prefix in its
	// bucket (stackstead/wal/<database id>/<generation>).
	Repo   Repo   `json:"repo,omitzero"`
	Prefix string `json:"prefix,omitempty"`
	// Wrapped is the workspace backup key, wrapped to this helper. The
	// helper derives the database's WAL-G key from it in memory.
	Wrapped []byte `json:"wrapped,omitempty"`
}
