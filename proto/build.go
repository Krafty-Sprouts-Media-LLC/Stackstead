// Phase 3 messages: image builds. What builds on a server may use travels in
// the desired state, and the build cache is cleared through a job.
package proto

import "time"

// BuildLimits is what image builds on one server may use: CPUs, memory shared
// by the builds running at once, the disk the build cache may fill, and how
// many builds run at once. Every limit is a ceiling, not a reservation.
type BuildLimits struct {
	CPU         float64 `json:"cpu"`
	MemoryBytes int64   `json:"memoryBytes"`
	CacheBytes  int64   `json:"cacheBytes"`
	Slots       int     `json:"slots"`
}

// JobClearCache empties a server's build cache. The helper waits for running
// builds to finish first, and removes no image.
const JobClearCache JobKind = "clearCache"

// JobProxyRestart restarts the server's web proxy (stackstead-proxy) and
// loads its routes again (issue 455): the button for a proxy that does not
// answer visitors.
const JobProxyRestart JobKind = "proxyRestart"

// BuilderState is what Docker knows about a server's builder container. It
// never travels: like ContainerState, it is how the helper's Docker driver
// answers the helper.
type BuilderState struct {
	Exists      bool
	Running     bool
	Spec        string // the label that says which limits it was made with
	OutOfMemory bool   // Docker killed a process in it for memory since it started
}

// JobBuild builds one image from one commit on the server's builder. The
// job carries a BuildJob.
const JobBuild JobKind = "build"

// JobCancel stops the job Target if it is still running on the helper (a
// build of a deploy that was cancelled or replaced).
const JobCancel JobKind = "cancel"

// JobSnapshot dumps the PostgreSQL database Service before a release step
// (Job.Snapshot says for which deployment); JobRestore puts it back as a
// snapshot was (Job.Restore). The helper runs both in the database's own
// container.
const (
	JobSnapshot JobKind = "snapshot"
	JobRestore  JobKind = "restore"
)

// SnapshotJob is one snapshot to take.
type SnapshotJob struct {
	DeploymentID string `json:"deploymentId"`
	Commit       string `json:"commit,omitempty"`
	Keep         int    `json:"keep"`               // snapshots kept per database, 3
	MaxBytes     int64  `json:"maxBytes"`           // a database over this is not dumped
	Database     *DBRef `json:"database,omitempty"` // its user and database name
}

// RestoreJob is one snapshot to restore. Apps are the services linked to
// the database: stopped while it restores, then started again.
type RestoreJob struct {
	Path     string           `json:"path"`
	SHA256   string           `json:"sha256"`
	Apps     []DesiredService `json:"apps,omitempty"`
	Database *DBRef           `json:"database,omitempty"` // its user and database name
}

// Snapshot is a snapshot a helper took.
type Snapshot struct {
	Path      string    `json:"path"`
	Size      int64     `json:"size"`
	SHA256    string    `json:"sha256"`
	PGVersion string    `json:"pgVersion"`
	TakenAt   time.Time `json:"takenAt"`
	Removed   []string  `json:"removed,omitempty"` // older snapshots let go
}

// RegistryPush is where a build is pushed after it is built (an optional
// registry): the image name, and the login, which goes with the push only
// and is never written to the server's disk.
type RegistryPush struct {
	Image string       `json:"image"`
	Auth  RegistryAuth `json:"auth"`
}

// JobImageExport sends the image Copy.Digest to another server through
// the control server, as a zstd-compressed docker save archive on Stream,
// without the layers whose chain IDs are in Copy.Have. JobImageImport
// takes it on the other server, checks it is Copy.Digest, loads it and
// tags it Copy.Tag.
const (
	JobImageExport JobKind = "imageExport"
	JobImageImport JobKind = "imageImport"
)

// ImageCopy is one image going from one server to another.
type ImageCopy struct {
	Digest string   `json:"digest"`
	Tag    string   `json:"tag,omitempty"`
	Have   []string `json:"have,omitempty"`
	// Window turns on flow control for the copy (#1110): the sending helper
	// keeps to this many bytes the receiving helper has not acknowledged,
	// and the receiving helper queues what arrives without waiting. Set only
	// when both helpers take windowed streams (HelperCaps.InWindow).
	Window int `json:"window,omitempty"`
}

// CopyStreamBase is the first stream id of image copies; ids below it are
// database tunnels.
const CopyStreamBase uint32 = 1 << 31

// JobImage asks whether the image Service.Image is on the server and, when
// it is, answers with its ID in JobResult.Digest. A retry asks it before
// using an image built for an earlier attempt.
const JobImage JobKind = "image"

// TypeJobLog carries lines a running job wrote (helper -> brain), so a
// build's output shows while it runs.
const TypeJobLog = "jobLog"

// BuildJob is one image to build. The helper clones Commit of RepoURL with
// Token, which goes in a request header and nowhere else: not in the
// clone address, a log line, an error or anything left on disk. Secrets
// reach the build as BuildKit secret mounts (RUN --mount=type=secret,id=NAME),
// never as build arguments, so they stay out of the image.
type BuildJob struct {
	RepoURL string `json:"repoUrl"`
	Commit  string `json:"commit"`
	Token   string `json:"token,omitempty"`
	// Builder is how the image is built: "" or "dockerfile" with the
	// Dockerfile, "railpack" without one.
	Builder    string            `json:"builder,omitempty"`
	Dockerfile string            `json:"dockerfile"`       // relative to the repository's root
	Target     string            `json:"target,omitempty"` // the Dockerfile stage to build; "" builds the last
	Context    string            `json:"context"`          // the build folder, relative to the root
	Tag        string            `json:"tag"`
	Args       map[string]string `json:"args,omitempty"`
	Secrets    map[string]string `json:"secrets,omitempty"`
	Platform   string            `json:"platform,omitempty"`
	StepKey    string            `json:"stepKey"` // the pipeline step its lines belong to
	// Push, when set, sends the image to a registry once it is built.
	Push *RegistryPush `json:"push,omitempty"`
	// Preview builds a pull request's preview (#1306): only in the
	// server's preview builder, closed off like a preview, never in the
	// app builder. NoCache (an outside pull request's) reads no build
	// cache and leaves none behind.
	Preview bool `json:"preview,omitempty"`
	NoCache bool `json:"noCache,omitempty"`
}

// JobLog is output a running job wrote since its last JobLog. Started is set
// once, when the job stops waiting (for a build slot) and starts running.
type JobLog struct {
	JobID   string    `json:"jobId"`
	StepKey string    `json:"stepKey"`
	Started bool      `json:"started,omitempty"`
	Lines   []string  `json:"lines,omitempty"`
	At      time.Time `json:"at"`
}
