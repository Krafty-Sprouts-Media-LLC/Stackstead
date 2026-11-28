package proto

// Jobs of a move from Dokploy (Phase 6). The brain sends them to the
// helper of the Stackstead server the move targets; that helper logs in to
// the Dokploy server over SSH with the move's key, after checking the
// server's host key against the one the owner confirmed.

// The import job kinds.
const (
	JobImportHostKey JobKind = "importHostKey" // read the host key's fingerprint, without logging in
	JobImportSurvey  JobKind = "importSurvey"  // rsync there?, sizes, running containers
	JobImportCopy    JobKind = "importCopy"    // copy items' data across
	JobImportCheck   JobKind = "importCheck"   // compare what was copied
	JobImportForget  JobKind = "importForget"  // remove the move's line from authorized_keys
)

// ImportJob is what an import job needs. PrivateKey is the move's key; it
// travels only inside this job and is never written to disk or output.
type ImportJob struct {
	Address     string       `json:"address"` // host:port; port 22 when absent
	PrivateKey  []byte       `json:"privateKey,omitempty"`
	Fingerprint string       `json:"fingerprint,omitempty"` // pinned; empty only for importHostKey
	MoveID      string       `json:"moveId"`
	Items       []ImportItem `json:"items,omitempty"`
}

// ImportItem is one thing a job reads or copies: a Docker volume, a folder
// (bind), a Dokploy service by its appName, a database, or an image.
type ImportItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // volume, bind, service, postgres, redis, image
	// Name is the volume name, folder path, appName or image; for redis, the
	// Dokploy volume that holds its dump.rdb.
	Name string `json:"name"`
	// Project is the Compose project of a volume of a stack (compose-volume):
	// the stack's appName, which its volumes carry as a Docker label.
	Project string `json:"project,omitempty"`
	// Container is the running Dokploy container of a database.
	Container string `json:"container,omitempty"`
	// User and DBName are a Postgres database's user and main database.
	User   string `json:"user,omitempty"`
	DBName string `json:"dbName,omitempty"`
	// Password is a Redis password; it travels only inside the job.
	Password string `json:"password,omitempty"`
	// Into is where the copy goes on this server: a volume (files, redis)
	// or the database service's id (postgres).
	Into string `json:"into,omitempty"`
}

// ImportResult is what an import job reports.
type ImportResult struct {
	Fingerprint string        `json:"fingerprint,omitempty"`
	HasRsync    bool          `json:"hasRsync,omitempty"`
	Survey      []SurveyItem  `json:"survey,omitempty"`
	Copied      []CopyStat    `json:"copied,omitempty"`
	Counts      []ImportCount `json:"counts,omitempty"`
}

// SurveyItem is what the survey found for one item: its size, or for a
// service its running container ("" when none runs). Error says why an
// item could not be read.
type SurveyItem struct {
	ID        string `json:"id"`
	SizeBytes int64  `json:"sizeBytes,omitempty"`
	Container string `json:"container,omitempty"`
	Error     string `json:"error,omitempty"`
}

// ImportCount is one count taken on both sides of a copy: a table's rows
// ("<db>.<schema>.<table>", with its newest timestamp when it has one), or
// a folder's "files" and "bytes".
type ImportCount struct {
	Item        string `json:"item"`
	What        string `json:"what"`
	There       int64  `json:"there"`
	Here        int64  `json:"here"`
	NewestThere string `json:"newestThere,omitempty"`
	NewestHere  string `json:"newestHere,omitempty"`
}

// CopyStat is how much of one item a copy moved and how long it took,
// which feeds the estimate of a switch's last copy.
type CopyStat struct {
	ID      string  `json:"id"`
	Bytes   int64   `json:"bytes"`
	Files   int64   `json:"files,omitempty"`
	Seconds float64 `json:"seconds"`
}
