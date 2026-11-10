//go:build !unix

// Who owns a file, on systems that do not say: the helper runs on Linux;
// this lets its tests run elsewhere.
package agent

import "os"

// ownedByHelper is true where the system keeps no owner the helper can read.
func ownedByHelper(os.FileInfo) bool { return true }
