//go:build unix

package agent

import (
	"context"
	"io/fs"
	"path/filepath"
	"syscall"
	"time"
)

// systemSize adds up what the files under root take on root's own disk,
// leaving out the folders in skip, which are counted elsewhere (Docker's,
// Stackstead's), and what other disks mounted there hold. A file with
// several names counts once, and one with holes as what it really takes. It
// rests between folders, so it never holds the disk from the apps. whole is
// false when ctx ended first.
func systemSize(ctx context.Context, root string, skip []string) (n int64, whole bool) {
	var top syscall.Stat_t
	if syscall.Lstat(root, &top) != nil {
		return 0, false
	}
	left := map[string]bool{}
	for _, s := range skip {
		left[filepath.Clean(s)] = true
	}
	seen := map[uint64]bool{}
	dirs := 0
	err := filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil //nolint:nilerr // an unreadable entry is left out of the count
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		fi, err := e.Info()
		if err != nil {
			return nil //nolint:nilerr // gone since it was listed
		}
		st, ok := fi.Sys().(*syscall.Stat_t)
		if !ok {
			return nil
		}
		if e.IsDir() {
			if left[path] || st.Dev != top.Dev {
				return filepath.SkipDir
			}
			if dirs++; dirs%200 == 0 {
				time.Sleep(2 * time.Millisecond)
			}
		}
		if ino, several := hardLink(fi); several && !e.IsDir() {
			if seen[ino] {
				return nil
			}
			seen[ino] = true
		}
		n += st.Blocks * 512
		return nil
	})
	return n, err == nil
}
