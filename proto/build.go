// Phase 3 messages: image builds. What builds on a server may use travels in
// the desired state, and the build cache is cleared through a job.
package proto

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
