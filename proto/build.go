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
	RepoURL    string            `json:"repoUrl"`
	Commit     string            `json:"commit"`
	Token      string            `json:"token,omitempty"`
	Dockerfile string            `json:"dockerfile"` // relative to the repository's root
	Context    string            `json:"context"`    // the build folder, relative to the root
	Tag        string            `json:"tag"`
	Args       map[string]string `json:"args,omitempty"`
	Secrets    map[string]string `json:"secrets,omitempty"`
	Platform   string            `json:"platform,omitempty"`
	StepKey    string            `json:"stepKey"` // the pipeline step its lines belong to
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
