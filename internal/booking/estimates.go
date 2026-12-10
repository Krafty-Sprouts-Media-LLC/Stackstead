// What a new part of a known kind books before it has a day of its own
// history: the heaviest figure measured for that kind (#1619). Only kinds
// with a measurement are here; any other books half its ceiling.
package booking

import "strings"

// byImage is keyed by the image's repository name: its last path element,
// without a tag or digest.
var byImage = map[string]int64{
	// StacksteadPress 1.1.2 (stacksteadpress commit 927b9f2, its CHANGELOG):
	// WordPress's web part used 110 to 180 MB under load, 200 posts.
	"wordpress": 180 << 20,
	// docs/measurements/2026-12-10-memory-teme-nextjs.md, TemeCMS's teme-db:
	// PostgreSQL 18 peaked at 170 MB (admin pages), default shared_buffers.
	"postgres": 170 << 20,
}

// byEngine is keyed by a Stackstead database's engine.
var byEngine = map[string]int64{
	// The same TemeCMS measurement as byImage's "postgres".
	"postgres": 170 << 20,
}

// Estimate is the measured figure for a part running image, or a database
// of engine; 0 when its kind was never measured.
func Estimate(image, engine string) int64 {
	if b, ok := byEngine[engine]; ok && engine != "" {
		return b
	}
	return byImage[Repository(image)]
}

// Repository is an image reference's repository name:
// "docker.io/library/wordpress:6@sha256:…" is "wordpress".
func Repository(image string) string {
	image, _, _ = strings.Cut(image, "@")
	if i := strings.LastIndex(image, "/"); i >= 0 {
		image = image[i+1:]
	}
	image, _, _ = strings.Cut(image, ":")
	return strings.ToLower(image)
}
