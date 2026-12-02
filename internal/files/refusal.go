// Refusals the Files tab answers in its own words (#1234): a name already
// there, a file changed since it was opened, a folder holding a secret, a disk
// without room. Each carries a code the control server and the tab act on.
package files

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Refusal is a Files step the helper would not take, with its reason.
type Refusal struct {
	Code    string // proto.FilesExists, FilesChanged, FilesSecret or FilesNoRoom
	Message string
}

func (r *Refusal) Error() string { return r.Message }

// Version names a file's contents as they were opened, so a save can say
// which version it changes. It is the SHA-256 of the bytes, in hex.
func Version(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// NoRoomWords says why an upload does not fit, in GB with one decimal.
func NoRoomWords(size, free int64) string {
	gb := func(n int64) string { return fmt.Sprintf("%.1f GB", float64(n)/1e9) }
	left := max(free-proto.FilesUploadMargin, 0)
	return fmt.Sprintf("This upload is %s and the volume's disk has %s free. Stackstead keeps %s free for the app, so at most %s can be uploaded now. Nothing was written.",
		gb(size), gb(free), gb(proto.FilesUploadMargin), gb(left))
}
