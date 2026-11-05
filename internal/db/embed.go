// Helpers for the embedded migration files.
package db

import "io/fs"

// mustSub returns the subdirectory dir of fsys; the directory is embedded at
// build time, so failure is a programming error.
func mustSub(fsys fs.FS, dir string) fs.FS {
	sub, err := fs.Sub(fsys, dir)
	if err != nil {
		panic(err)
	}
	return sub
}
