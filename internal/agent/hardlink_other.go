//go:build !unix

// Hard links, on systems that do not say: the helper runs on Linux; this
// lets it build and its tests run elsewhere.
package agent

import "os"

// hardLink is false where the system says nothing of a file's other names.
func hardLink(os.FileInfo) (uint64, bool) { return 0, false }
