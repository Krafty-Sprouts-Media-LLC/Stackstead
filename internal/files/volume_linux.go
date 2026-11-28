//go:build linux

// Volume operations for the Files tab, run inside the short-lived helper
// container that mounts one volume (issue #815). Every step opens a name
// relative to the folder above it with O_NOFOLLOW, so a symlink is listed as
// a link and never followed, and nothing outside the volume can be reached.
package files

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"golang.org/x/sys/unix"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// ErrLink means a name on the way is a symlink, which Files never follows.
var ErrLink = errors.New("this is a link, and Files does not follow links")

// ErrTooBig means a text file is over 1 MiB.
var ErrTooBig = fmt.Errorf("this file is over 1 MiB, so it cannot be opened as text")

// Volume is an open volume root.
type Volume struct{ fd int }

// OpenVolume opens the volume's root folder, refusing a symlink at the root.
func OpenVolume(dir string) (*Volume, error) {
	fd, err := unix.Open(dir, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, fmt.Errorf("the volume could not be opened: %w", err)
	}
	return &Volume{fd: fd}, nil
}

// Close releases the root.
func (v *Volume) Close() error { return unix.Close(v.fd) }

// walkDir opens the folder rel (cleaned; "" is the root) and returns its fd.
// The caller closes it.
func (v *Volume) walkDir(rel string) (int, error) {
	cur := -1
	defer func() {
		if cur >= 0 {
			_ = unix.Close(cur)
		}
	}()
	fd := v.fd
	if rel == "" {
		return unix.Dup(fd)
	}
	for _, part := range strings.Split(rel, "/") {
		next, err := unix.Openat(fd, part, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
		if err != nil {
			return -1, openErr(err, part)
		}
		if cur >= 0 {
			_ = unix.Close(cur)
		}
		cur, fd = next, next
	}
	out := cur
	cur = -1
	return out, nil
}

// parentOf opens the folder holding rel and returns it with the last name.
func (v *Volume) parentOf(rel string) (int, string, error) {
	if rel == "" {
		return -1, "", errors.New("the volume root cannot be changed this way")
	}
	dir, name := "", rel
	if i := strings.LastIndex(rel, "/"); i >= 0 {
		dir, name = rel[:i], rel[i+1:]
	}
	fd, err := v.walkDir(dir)
	if err != nil {
		return -1, "", err
	}
	return fd, name, nil
}

func openErr(err error, name string) error {
	switch {
	case errors.Is(err, unix.ELOOP):
		return ErrLink
	case errors.Is(err, unix.ENOTDIR):
		return fmt.Errorf("%s is not a folder", name)
	case errors.Is(err, unix.ENOENT):
		return fmt.Errorf("%s was not found", name)
	}
	return err
}

// stat reads name in dirfd without following a link.
func stat(dirfd int, name string) (unix.Stat_t, error) {
	var st unix.Stat_t
	err := unix.Fstatat(dirfd, name, &st, unix.AT_SYMLINK_NOFOLLOW)
	return st, err
}

func kindOf(mode uint32) string {
	switch mode & unix.S_IFMT {
	case unix.S_IFDIR:
		return "dir"
	case unix.S_IFLNK:
		return "link"
	case unix.S_IFREG:
		return "file"
	}
	return "other"
}

// List returns the names in the folder rel, at most proto.FilesMaxEntries,
// and whether there were more.
func (v *Volume) List(rel string) ([]proto.FileEntry, bool, error) {
	fd, err := v.walkDir(rel)
	if err != nil {
		return nil, false, err
	}
	dir := os.NewFile(uintptr(fd), "dir") // owns fd from here
	defer dir.Close()
	names, err := dir.ReadDir(-1)
	if err != nil {
		return nil, false, err
	}
	truncated := false
	if len(names) > proto.FilesMaxEntries {
		names, truncated = names[:proto.FilesMaxEntries], true
	}
	out := make([]proto.FileEntry, 0, len(names))
	for _, de := range names {
		st, err := stat(fd, de.Name())
		if err != nil {
			continue // gone since the listing; skip it
		}
		out = append(out, proto.FileEntry{Name: de.Name(), Kind: kindOf(st.Mode), Size: st.Size,
			Changed: timeOf(st)})
	}
	return out, truncated, nil
}

// Read returns a text file's contents, up to 1 MiB.
func (v *Volume) Read(rel string) ([]byte, error) {
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return nil, err
	}
	defer unix.Close(dfd)
	st, err := stat(dfd, name)
	if err != nil {
		return nil, openErr(err, name)
	}
	if kindOf(st.Mode) != "file" {
		return nil, fmt.Errorf("%s is not a file", name)
	}
	if st.Size > proto.FilesMaxText {
		return nil, ErrTooBig
	}
	fd, err := unix.Openat(dfd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, openErr(err, name)
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, proto.FilesMaxText+1))
	if err != nil {
		return nil, err
	}
	if len(b) > proto.FilesMaxText {
		return nil, ErrTooBig
	}
	return b, nil
}

// Write replaces a text file's contents in place, creating it when missing.
func (v *Volume) Write(rel string, b []byte) error {
	if len(b) > proto.FilesMaxText {
		return ErrTooBig
	}
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return err
	}
	defer unix.Close(dfd)
	if st, err := stat(dfd, name); err == nil && kindOf(st.Mode) != "file" {
		return fmt.Errorf("%s is not a file, so it cannot be written as text", name)
	}
	fd, err := unix.Openat(dfd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_TRUNC|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
	if err != nil {
		return openErr(err, name)
	}
	f := os.NewFile(uintptr(fd), name)
	defer f.Close()
	_, err = f.Write(b)
	return err
}

// Mkdir makes the folder rel. It refuses a name already taken.
func (v *Volume) Mkdir(rel string) error {
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return err
	}
	defer unix.Close(dfd)
	if err := unix.Mkdirat(dfd, name, 0o755); err != nil {
		if errors.Is(err, unix.EEXIST) {
			return fmt.Errorf("%s already exists", name)
		}
		return err
	}
	return nil
}

// Rename moves from to to. It never replaces an existing name.
func (v *Volume) Rename(from, to string) error {
	fdFrom, nameFrom, err := v.parentOf(from)
	if err != nil {
		return err
	}
	defer unix.Close(fdFrom)
	fdTo, nameTo, err := v.parentOf(to)
	if err != nil {
		return err
	}
	defer unix.Close(fdTo)
	if _, err := stat(fdFrom, nameFrom); err != nil {
		return openErr(err, nameFrom)
	}
	if err := unix.Renameat2(fdFrom, nameFrom, fdTo, nameTo, unix.RENAME_NOREPLACE); err != nil {
		if errors.Is(err, unix.EEXIST) {
			return fmt.Errorf("%s already exists", nameTo)
		}
		return err
	}
	return nil
}

// Delete removes a file, or a folder with everything in it. A link is removed
// itself and never followed.
func (v *Volume) Delete(rel string) error {
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return err
	}
	defer unix.Close(dfd)
	st, err := stat(dfd, name)
	if err != nil {
		return openErr(err, name)
	}
	if kindOf(st.Mode) != "dir" {
		return unix.Unlinkat(dfd, name, 0)
	}
	return removeTree(dfd, name)
}

// removeTree deletes the folder name in dirfd and everything under it.
func removeTree(dirfd int, name string) error {
	fd, err := unix.Openat(dirfd, name, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return openErr(err, name)
	}
	d := os.NewFile(uintptr(fd), name)
	entries, err := d.ReadDir(-1)
	if err != nil {
		d.Close()
		return err
	}
	for _, e := range entries {
		st, err := stat(fd, e.Name())
		if err != nil {
			continue
		}
		if kindOf(st.Mode) == "dir" {
			err = removeTree(fd, e.Name())
		} else {
			err = unix.Unlinkat(fd, e.Name(), 0)
		}
		if err != nil {
			d.Close()
			return err
		}
	}
	d.Close()
	return unix.Unlinkat(dirfd, name, unix.AT_REMOVEDIR)
}
