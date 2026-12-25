package proto

// Volumes left behind (#227, design 0018): the image's kept folders at a
// deploy, the volumes on a server and what uses them, and removing the ones
// a person chose.

import "time"

const (
	// JobImageFolders reads the folders an image keeps (its VOLUME lines)
	// and where a part's data for each already is. Job.Service names the
	// part and its image.
	JobImageFolders JobKind = "imageFolders"
	// JobVolumeList lists every volume on the server and what uses it.
	JobVolumeList JobKind = "volumeList"
	// JobVolumeRemoveUnused removes the volumes in Job.VolumeRemove, each
	// only if the helper still finds it unused right before.
	JobVolumeRemoveUnused JobKind = "volumeRemoveUnused"
)

// ImageFolders is what a JobImageFolders found. Helper -> brain.
type ImageFolders struct {
	// Folders are the image's VOLUME lines, sorted.
	Folders []string `json:"folders"`
	// Copies are the part's copies' anonymous volumes, running or stopped,
	// by folder: case 1 of the design.
	Copies []AnonMount `json:"copies,omitempty"`
	// Unmounted is every anonymous volume no container mounts, for case 3.
	Unmounted []VolumeInfo `json:"unmounted,omitempty"`
}

// VolumeInfo is one volume on a server.
type VolumeInfo struct {
	Name      string            `json:"name"`
	Labels    map[string]string `json:"labels,omitempty"`
	Size      int64             `json:"size"` // -1 when unknown
	CreatedAt time.Time         `json:"createdAt"`
	// MountedBy names the containers, running or stopped, that mount it.
	MountedBy []string `json:"mountedBy,omitempty"`
	// InService: a Swarm service's spec names it.
	InService bool `json:"inService,omitempty"`
	// Changed is when its folder last changed; zero when unreadable.
	Changed time.Time `json:"changed,omitempty"`
	// Guess is what it holds, from marker files: "PostgreSQL data", "MySQL
	// or MariaDB data", "Redis or Valkey data", "MongoDB data", "Empty",
	// "Files", or "Unknown" when its folder cannot be read.
	Guess string `json:"guess"`
}

// SwarmInactive is the Swarm state (Docker's Info.Swarm.LocalNodeState) of a
// server in no Swarm.
const SwarmInactive = "inactive"

// VolumeList is what a JobVolumeList found. Helper -> brain.
type VolumeList struct {
	At      time.Time    `json:"at"`
	Volumes []VolumeInfo `json:"volumes"`
	// Swarm is the node's LocalNodeState; Worker says it is not a manager.
	Swarm  string `json:"swarm"`
	Worker bool   `json:"worker,omitempty"`
	// ServicesUnread says why the Swarm services could not be read; while
	// it is set, or Swarm is anything but inactive and services were not
	// read, nothing may be offered.
	ServicesUnread string `json:"servicesUnread,omitempty"`
	ServicesRead   bool   `json:"servicesRead,omitempty"`
	// Leftovers says this helper can remove a volume of Stackstead's own that
	// a deleted or moved app left (VolumeSeen.Left); older ones refuse.
	Leftovers bool `json:"leftovers,omitempty"`
	// Projects are the Compose projects and Swarm stacks that some
	// container, running or stopped, or Swarm service still carries the
	// label of: an app of another tool not in it is stopped.
	Projects []string `json:"projects,omitempty"`
	// Images are the folders each image in Job.VolumeImages keeps; an image
	// the server does not have is listed with Unknown.
	Images []ImageKeeps `json:"images,omitempty"`
}

// ImageKeeps is the folders one image keeps.
type ImageKeeps struct {
	Image   string   `json:"image"`
	Folders []string `json:"folders,omitempty"`
	Unknown bool     `json:"unknown,omitempty"`
}

// VolumeSeen is a volume a person chose to remove, and the size they saw.
type VolumeSeen struct {
	Name string `json:"name"`
	Size int64  `json:"size"`
	// Left: the control server says it is a deleted or moved app's, so it may
	// go although it carries Stackstead's label.
	Left bool `json:"left,omitempty"`
}

// VolumeRemoved is one volume's result. Helper -> brain.
type VolumeRemoved struct {
	Name    string `json:"name"`
	Removed bool   `json:"removed"`
	Why     string `json:"why,omitempty"` // when not removed
}
