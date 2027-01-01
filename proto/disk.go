package proto

// What fills a server's disk, and clearing what nothing uses (#845).

import "time"

// JobDiskReport asks a helper what fills its server's disk. Older helpers
// answer that they do not know the step.
const JobDiskReport JobKind = "diskReport"

// JobDiskClear asks a helper to remove the images in Job.DiskClear, each
// only if it is still one nothing uses when the helper looks again. It never
// removes a volume.
const JobDiskClear JobKind = "diskClear"

// DiskJobTimeout is how long a helper may take to measure its disk or clear
// images: Docker sizes every volume, which can be slow.
const DiskJobTimeout = 5 * time.Minute

// DiskReport is what fills a server's disk, by group, in bytes. Helper -> brain.
type DiskReport struct {
	At time.Time `json:"at"`
	// AppsData is the volumes Stackstead made for parts: apps' and databases' data.
	AppsData int64 `json:"appsData"`
	// Kept is the images parts run, the copies kept for rolling back, and the
	// ones a stopped copy or the helper's own tools (backups, builds, the web
	// proxy) still use.
	Kept int64 `json:"kept"`
	// Logs is the output kept for search, the helper's own log, and Docker's
	// log files of every container.
	Logs int64 `json:"logs"`
	// Unused is the images nothing uses, which Clear removes: Unused is the
	// sum of Clearable.
	Unused int64 `json:"unused"`
	// Other is what other software left: images, volumes and containers that
	// are not Stackstead's. Stackstead never deletes them. OtherName names
	// the software when the helper recognises it ("Dokploy").
	Other     int64  `json:"other"`
	OtherName string `json:"otherName,omitempty"`
	// Nameless is the part of Other that is images with neither a name nor a
	// digest: nothing says whose they are, so Stackstead never removes them
	// (#845 review). Older helpers leave it out.
	Nameless int64 `json:"nameless,omitempty"`
	// BuildCache is what image builds keep to be faster next time.
	BuildCache int64 `json:"buildCache"`
	// Backups is database changes waiting to go to backup storage and the
	// database snapshots kept on the server.
	Backups int64 `json:"backups"`
	// System is the server's own files: everything on its disk that Docker and
	// Stackstead do not keep. 0 from a helper that does not measure it, or
	// while it could not be counted to its end: then what is not accounted for
	// holds it (#2524).
	System int64 `json:"system,omitempty"`
	// Clearable is every image Clear would remove now.
	Clearable []DiskItem `json:"clearable"`
	// Data is AppsData by volume and part, largest first. Older helpers leave
	// it out.
	Data []DiskData `json:"data,omitempty"`
	// Partial names what could not be measured, in a sentence; the groups
	// it would fill are left at what was measured.
	Partial string `json:"partial,omitempty"`
}

// DiskItem is one image Clear would remove: its id, what it was called and
// how much disk removing it gives back.
type DiskItem struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Bytes int64  `json:"bytes"`
	// Unsure marks an older image of a repository a part here runs that the
	// helper has no record of downloading (#2083): most likely left by a
	// deploy that failed before 2.20.1, but other software may have brought
	// it. It is not in Unused, and is cleared only when a person ticks it.
	Unsure bool `json:"unsure,omitempty"`
}

// DiskData is what one volume Stackstead made holds, or what one part's
// containers wrote beside their image (#2193). Exactly one of Volume and
// Service is set.
type DiskData struct {
	Volume      string `json:"volume,omitempty"`
	Service     string `json:"service,omitempty"`
	Environment string `json:"environment,omitempty"`
	// Restore is set on a volume of a restore's copy.
	Restore string `json:"restore,omitempty"`
	Bytes   int64  `json:"bytes"`
}

// DiskClear is the images a person agreed to remove (DiskItem.ID).
type DiskClear struct {
	Images []string `json:"images"`
}

// DiskCleared is what a clear did. Helper -> brain.
type DiskCleared struct {
	Removed []DiskItem `json:"removed"`
	// Kept is the images asked for that the helper kept, with why: a deploy
	// started using one since the list was made, say.
	Kept []DiskKept `json:"kept,omitempty"`
}

// DiskKept is an image a clear did not remove, and why.
type DiskKept struct {
	ID  string `json:"id"`
	Why string `json:"why"`
}
