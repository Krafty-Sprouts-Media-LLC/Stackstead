//go:build linux

// Volume operations for the Files tab, run inside the short-lived helper
// container that mounts one volume (issue #815). Every step opens a name
// relative to the folder above it with O_NOFOLLOW, so a symlink is listed as
// a link and never followed, and nothing outside the volume can be reached.
package files

import (
	"archive/tar"
	"compress/gzip"
	"crypto/rand"
	"encoding/hex"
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
type Volume struct {
	fd int
	// NoSecret refuses to delete or rename a folder that holds a
	// secret-looking file anywhere under it: the person may not open that
	// file, so they may not remove or move it with its folder (#1234).
	NoSecret bool
}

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
		return notFound(name)
	}
	return err
}

// notFound says a name is not there, and still counts as ENOENT.
type notFound string

func (n notFound) Error() string        { return string(n) + " was not found" }
func (n notFound) Is(target error) bool { return target == unix.ENOENT }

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
	defer func() { _ = dir.Close() }()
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

// Stat gives the entry for rel without following a link, or nil when no
// such name (or folder on the way) is there.
func (v *Volume) Stat(rel string) (*proto.FileEntry, error) {
	dfd, name, err := v.parentOf(rel)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dfd) }()
	st, err := stat(dfd, name)
	if errors.Is(err, unix.ENOENT) {
		return nil, nil
	}
	if err != nil {
		return nil, openErr(err, name)
	}
	return &proto.FileEntry{Name: name, Kind: kindOf(st.Mode), Size: st.Size, Changed: timeOf(st)}, nil
}

// Read returns a text file's contents, up to 1 MiB.
func (v *Volume) Read(rel string) ([]byte, error) {
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return nil, err
	}
	defer func() { _ = unix.Close(dfd) }()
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
	defer func() { _ = f.Close() }()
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
func (v *Volume) Write(rel string, b []byte) error { return v.WriteIf(rel, b, "") }

// WriteIf is Write for a file opened at version base (see Version): when the
// file on disk is no longer that version, or is gone, nothing is written and
// the answer is a FilesChanged refusal (#1234). An empty base writes as Write.
func (v *Volume) WriteIf(rel string, b []byte, base string) error {
	if len(b) > proto.FilesMaxText {
		return ErrTooBig
	}
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }()
	st, err := stat(dfd, name)
	if err == nil && kindOf(st.Mode) != "file" {
		return fmt.Errorf("%s is not a file, so it cannot be written as text", name)
	}
	if base == "" {
		fd, err := unix.Openat(dfd, name, unix.O_WRONLY|unix.O_CREAT|unix.O_TRUNC|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
		if err != nil {
			return openErr(err, name)
		}
		f := os.NewFile(uintptr(fd), name)
		defer func() { _ = f.Close() }()
		_, err = f.Write(b)
		return err
	}
	// The file is opened once, without creating it: its version is read
	// through the same handle that is then cut and written, so nothing can
	// change it between the check and the write by another path.
	fd, err := unix.Openat(dfd, name, unix.O_RDWR|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if errors.Is(err, unix.ENOENT) {
		return &Refusal{Code: proto.FilesChanged, Message: name + " was deleted since you opened it."}
	}
	if err != nil {
		return openErr(err, name)
	}
	f := os.NewFile(uintptr(fd), name)
	defer func() { _ = f.Close() }()
	if fi, err := f.Stat(); err != nil || !fi.Mode().IsRegular() {
		return fmt.Errorf("%s is not a file, so it cannot be written as text", name)
	}
	now, err := io.ReadAll(io.LimitReader(f, proto.FilesMaxText+1))
	if err != nil {
		return err
	}
	if len(now) > proto.FilesMaxText || Version(now) != base {
		return &Refusal{Code: proto.FilesChanged, Message: name + " changed since you opened it."}
	}
	if err := f.Truncate(0); err != nil {
		return err
	}
	_, err = f.WriteAt(b, 0)
	return err
}

// Mkdir makes the folder rel. It refuses a name already taken.
func (v *Volume) Mkdir(rel string) error {
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }()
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
	if err := v.secretInside(from); err != nil {
		return err
	}
	fdFrom, nameFrom, err := v.parentOf(from)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fdFrom) }()
	fdTo, nameTo, err := v.parentOf(to)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(fdTo) }()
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
	if err := v.secretInside(rel); err != nil {
		return err
	}
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }()
	st, err := stat(dfd, name)
	if err != nil {
		return openErr(err, name)
	}
	if kindOf(st.Mode) != "dir" {
		return unix.Unlinkat(dfd, name, 0)
	}
	return removeTree(dfd, name)
}

// secretInside refuses, with NoSecret, when rel is a folder holding a
// secret-looking name anywhere under it. Links are not followed.
func (v *Volume) secretInside(rel string) error {
	if !v.NoSecret {
		return nil
	}
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }()
	st, err := stat(dfd, name)
	if err != nil || kindOf(st.Mode) != "dir" {
		return nil // the step itself says what is wrong
	}
	found, err := findSecret(dfd, name, rel)
	if err != nil {
		return err
	}
	if found != "" {
		return &Refusal{Code: proto.FilesSecret, Message: rel + " holds " + found +
			", which only an admin or owner can open, so only they can delete or move it."}
	}
	return nil
}

// findSecret returns the first secret-looking path under the folder name in
// dirfd (named p), or "".
func findSecret(dirfd int, name, p string) (string, error) {
	fd, err := unix.Openat(dirfd, name, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return "", openErr(err, name)
	}
	d := os.NewFile(uintptr(fd), name)
	defer func() { _ = d.Close() }()
	entries, err := d.ReadDir(-1)
	if err != nil {
		return "", err
	}
	for _, e := range entries {
		sub := p + "/" + e.Name()
		if IsSecret(e.Name()) {
			return sub, nil
		}
		st, err := stat(fd, e.Name())
		if err != nil || kindOf(st.Mode) != "dir" {
			continue
		}
		if found, err := findSecret(fd, e.Name(), sub); err != nil || found != "" {
			return found, err
		}
	}
	return "", nil
}

// Free is how many bytes the volume's file system has free for its user.
func (v *Volume) Free() (int64, error) {
	var st unix.Statfs_t
	if err := unix.Fstatfs(v.fd, &st); err != nil {
		return 0, err
	}
	return int64(st.Bavail) * int64(st.Bsize), nil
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
		_ = d.Close()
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
			_ = d.Close()
			return err
		}
	}
	_ = d.Close()
	return unix.Unlinkat(dirfd, name, unix.AT_REMOVEDIR)
}

// OpenFile opens the regular file rel for reading, with its size. It is
// streamed to a download, so nothing is held in memory.
func (v *Volume) OpenFile(rel string) (*os.File, int64, error) {
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = unix.Close(dfd) }()
	st, err := stat(dfd, name)
	if err != nil {
		return nil, 0, openErr(err, name)
	}
	if kindOf(st.Mode) != "file" {
		return nil, 0, fmt.Errorf("%s is not a file", name)
	}
	fd, err := unix.Openat(dfd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if err != nil {
		return nil, 0, openErr(err, name)
	}
	return os.NewFile(uintptr(fd), name), st.Size, nil
}

// WriteFrom writes the bytes r holds to the file rel, streamed, and they must
// be exactly size bytes. It writes a temporary file beside rel and renames it
// over rel only when the bytes are all there, so a failed or short upload
// leaves the old file, or none, never half a new one. Without replace it
// never takes a name that is there, even one made while the bytes travel
// (#1234). It refuses, before writing, what would leave the disk with less
// than proto.FilesUploadMargin free.
func (v *Volume) WriteFrom(rel string, r io.Reader, size int64, replace bool) (int64, error) {
	dfd, name, err := v.parentOf(rel)
	if err != nil {
		return 0, err
	}
	defer func() { _ = unix.Close(dfd) }()
	if st, err := stat(dfd, name); err == nil {
		if kindOf(st.Mode) != "file" {
			return 0, fmt.Errorf("%s is not a file, so it cannot be replaced", name)
		}
		if !replace {
			return 0, existsRefusal(name)
		}
	}
	free, err := v.Free()
	if err != nil {
		return 0, fmt.Errorf("the free space on the volume's disk could not be read (%v), so nothing was written", err)
	}
	if size > free-proto.FilesUploadMargin {
		return 0, &Refusal{Code: proto.FilesNoRoom, Message: NoRoomWords(size, free)}
	}
	var rnd [8]byte
	if _, err := rand.Read(rnd[:]); err != nil {
		return 0, err
	}
	tmp := ".stackstead-upload-" + hex.EncodeToString(rnd[:])
	fd, err := unix.Openat(dfd, tmp, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0o644)
	if err != nil {
		return 0, err
	}
	f := os.NewFile(uintptr(fd), tmp)
	n, err := io.Copy(f, r)
	if err == nil && n != size {
		err = fmt.Errorf("the upload stopped after %d of %d bytes", n, size)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		if replace {
			err = unix.Renameat(dfd, tmp, dfd, name)
		} else if err = unix.Renameat2(dfd, tmp, dfd, name, unix.RENAME_NOREPLACE); errors.Is(err, unix.EEXIST) {
			err = existsRefusal(name)
		}
	}
	if err != nil {
		_ = unix.Unlinkat(dfd, tmp, 0)
		return n, err
	}
	return n, nil
}

func existsRefusal(name string) error {
	return &Refusal{Code: proto.FilesExists, Message: name + " is already there, and an upload replaces it only when you choose Replace."}
}

// TarGz writes the folder rel, and everything in it, to w as a gzip'd tar,
// its names starting with rel. Links are stored as links and never followed.
// Secret-looking names are left out unless includeSecret. The folder is opened
// first, so a refusal writes nothing.
func (v *Volume) TarGz(rel string, w io.Writer, includeSecret bool) error {
	dfd, err := v.walkDir(rel)
	if err != nil {
		return err
	}
	defer func() { _ = unix.Close(dfd) }()
	gz := gzip.NewWriter(w)
	tw := tar.NewWriter(gz)
	if rel != "" {
		if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: rel + "/", Mode: 0o755}); err != nil {
			return err
		}
	}
	if err := tarDir(tw, dfd, rel, includeSecret); err != nil {
		return err
	}
	if err := tw.Close(); err != nil {
		return err
	}
	return gz.Close()
}

// tarDir writes the names in the folder dirfd (named prefix in the archive).
func tarDir(tw *tar.Writer, dirfd int, prefix string, includeSecret bool) error {
	dupfd, err := unix.Dup(dirfd)
	if err != nil {
		return err
	}
	d := os.NewFile(uintptr(dupfd), prefix)
	entries, err := d.ReadDir(-1)
	_ = d.Close()
	if err != nil {
		return err
	}
	for _, e := range entries {
		name := e.Name()
		p := name
		if prefix != "" {
			p = prefix + "/" + name
		}
		if !includeSecret && IsSecret(p) {
			continue
		}
		st, err := stat(dirfd, name)
		if err != nil {
			continue // gone since the listing
		}
		mt := timeOf(st)
		switch kindOf(st.Mode) {
		case "dir":
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: p + "/", Mode: 0o755, ModTime: mt}); err != nil {
				return err
			}
			fd, err := unix.Openat(dirfd, name, unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			if err != nil {
				return err
			}
			err = tarDir(tw, fd, p, includeSecret)
			_ = unix.Close(fd)
			if err != nil {
				return err
			}
		case "file":
			fd, err := unix.Openat(dirfd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
			if err != nil {
				return err
			}
			f := os.NewFile(uintptr(fd), name)
			err = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: p, Mode: int64(st.Mode & 0o777), Size: st.Size, ModTime: mt})
			if err == nil {
				_, err = io.CopyN(tw, f, st.Size)
			}
			_ = f.Close()
			if err != nil {
				return err
			}
		case "link":
			buf := make([]byte, unix.PathMax)
			n, err := unix.Readlinkat(dirfd, name, buf)
			if err != nil {
				return err
			}
			if err := tw.WriteHeader(&tar.Header{Typeflag: tar.TypeSymlink, Name: p, Linkname: string(buf[:n]), Mode: 0o777, ModTime: mt}); err != nil {
				return err
			}
		}
	}
	return nil
}
