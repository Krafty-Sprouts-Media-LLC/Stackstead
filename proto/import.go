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
// (bind), or a Dokploy service by its appName.
type ImportItem struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // volume, bind, service
	Name string `json:"name"` // volume name, folder path, or appName
}

// ImportResult is what an import job reports.
type ImportResult struct {
	Fingerprint string       `json:"fingerprint,omitempty"`
	HasRsync    bool         `json:"hasRsync,omitempty"`
	Survey      []SurveyItem `json:"survey,omitempty"`
	Copied      []CopyStat   `json:"copied,omitempty"`
	Counts      []Count      `json:"counts,omitempty"`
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

// CopyStat is how much of one item a copy moved.
type CopyStat struct {
	ID    string `json:"id"`
	Bytes int64  `json:"bytes"`
}
