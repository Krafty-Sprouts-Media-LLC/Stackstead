package proto

// The bucket's map (#1097): small text files Stackstead writes beside its
// backups so a person who opens the bucket by hand, on the day the control
// server is lost, can tell which folder holds which app and part, and can
// restore without Stackstead. Restic's and WAL-G's own folders keep their
// names: they are content hashes and can't be renamed. Nothing is ever
// moved, so existing buckets keep working.

import "strings"

// MapFileLimit is the largest map file a helper writes.
const MapFileLimit = 256 << 10

// BucketFile is one map file. Key is under the storage's own prefix, such as
// stackstead/README.txt or stackstead/<workspace>/README.txt.
type BucketFile struct {
	Key  string `json:"key"`
	Body []byte `json:"body"`
}

// ValidMapKey reports whether key may be written by a job for the
// repository whose last folder is tail (a workspace id, or "platform"). Only
// README.txt and contents.json files are allowed, so a map can never replace
// anything restic or WAL-G keeps; a workspace folder is only its own.
func ValidMapKey(key, tail string) bool {
	switch key {
	case "stackstead/README.txt", "stackstead/wal/README.txt":
		return true
	}
	rest, ok := strings.CutPrefix(key, "stackstead/")
	if !ok {
		return false
	}
	if db, ok := strings.CutPrefix(rest, "wal/"); ok {
		id, file, found := strings.Cut(db, "/")
		return found && file == "README.txt" && ValidTimeline(id) && tail != "platform"
	}
	folder, file, found := strings.Cut(rest, "/")
	if !found || folder != tail || tail == "" || tail == "wal" {
		return false
	}
	return file == "README.txt" || (file == "contents.json" && tail != "platform")
}
