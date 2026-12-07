//go:build !unix

// Who owns a file, on systems that do not say: the helper runs on Linux;
// this lets its tests run elsewhere.
package agent

import "os"

// ownedByHelper is true where the system keeps no owner the helper can read.
func ownedByHelper(os.FileInfo) bool { return true }

// folderOwner is root where the system keeps no owner.
func folderOwner(string) (uid, gid int, err error) { return 0, 0, nil }

// chownFile does nothing where the system keeps no owner.
func chownFile(string, int, int) error { return nil }
