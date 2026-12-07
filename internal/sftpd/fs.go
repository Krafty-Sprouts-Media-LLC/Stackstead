package sftpd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// errReadOnly refuses every change to a read-only volume.
var errReadOnly = errors.New("this volume is read-only, so nothing can be changed in it")

// errNoLinks refuses making links: a link could point anywhere, and the
// volume's files are the only thing this server shows (decision 0021).
var errNoLinks = errors.New("links cannot be made over SFTP here")

// keepFree is what a write must leave free on the volume's disk, as the
// Files tab's uploads do: SFTP never fills the disk the server's apps and
// databases write to.
var keepFree = proto.FilesUploadMargin

// freeSpace reads the free space of the disk an open file is on.
var freeSpace = diskFree

// errNoRoom refuses a write that would leave the disk with less than
// keepFree.
var errNoRoom = fmt.Errorf("not written: the server's disk would have less than %d GiB free", keepFree>>30)

// roomFor refuses when writing grow more bytes to f would leave less than
// keepFree free, or when the free space cannot be read.
func roomFor(f *os.File, grow int64) error {
	free, err := freeSpace(f)
	if err != nil {
		return fmt.Errorf("not written: the free space on the server's disk could not be read (%v)", err)
	}
	if free-grow < keepFree {
		return errNoRoom
	}
	return nil
}

// errNoAppend refuses opening a file to append (owner's decision, #1474).
var errNoAppend = errors.New("resuming an upload is not supported here: upload the whole file again")

// MaxPath is the longest path taken, in bytes: longer ones are refused, so
// every change fits one Activity line (os.Root itself has no such limit).
const MaxPath = 4096

var errLongPath = errors.New("this path is too long")

// tooLong refuses a request whose path or target is over MaxPath.
func tooLong(r *sftp.Request) error {
	if len(r.Filepath) > MaxPath || len(r.Target) > MaxPath {
		return errLongPath
	}
	return nil
}

// volumeFS answers SFTP requests on one folder, opened as an os.Root:
// every path is resolved inside it, so neither ".." nor a symlink (one the
// app made, too) leads out of it.
type volumeFS struct {
	root     *os.Root
	readOnly bool
	// changed is told each change, with the path and, for a rename, where
	// it went (an Activity entry; never the contents).
	changed func(op, path, to string)
}

// rel is an SFTP path (absolute and cleaned by the SFTP library) as a
// path inside the root.
func rel(p string) string {
	p = strings.TrimLeft(p, "/")
	if p == "" {
		return "."
	}
	return p
}

// shown is a path as Activity says it: from the volume's top, with "/".
func shown(p string) string {
	return "/" + strings.TrimLeft(p, "/")
}

func (v *volumeFS) Fileread(r *sftp.Request) (io.ReaderAt, error) {
	if err := tooLong(r); err != nil {
		return nil, err
	}
	f, err := v.root.Open(rel(r.Filepath))
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, err
	}
	if !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.New("only files can be read")
	}
	return f, nil
}

func (v *volumeFS) Filewrite(r *sftp.Request) (io.WriterAt, error) {
	return v.openWrite(r)
}

// OpenFile is a handle opened for reading and writing at once.
func (v *volumeFS) OpenFile(r *sftp.Request) (sftp.WriterAtReaderAt, error) {
	return v.openWrite(r)
}

func (v *volumeFS) openWrite(r *sftp.Request) (*written, error) {
	if v.readOnly {
		return nil, errReadOnly
	}
	if err := tooLong(r); err != nil {
		return nil, err
	}
	fl := r.Pflags()
	// Appending is refused: the SFTP server runs a handle's writes several
	// at once, so appends that each write at the file's end would overwrite
	// one another. A resumed upload (reput, put -a) is refused openly rather
	// than damaged silently.
	if fl.Append {
		return nil, errNoAppend
	}
	mode := 0
	switch {
	case fl.Read && (fl.Write || fl.Append):
		mode = os.O_RDWR
	default:
		mode = os.O_WRONLY
	}
	if fl.Creat {
		mode |= os.O_CREATE
	}
	if fl.Trunc {
		mode |= os.O_TRUNC
	}
	if fl.Excl {
		mode |= os.O_EXCL
	}
	perm := os.FileMode(0o644)
	if r.AttrFlags().Permissions {
		perm = os.FileMode(r.Attributes().Mode) & 0o777
	}
	// Already too full: refused before anything is made or emptied.
	top, err := v.root.Open(".")
	if err != nil {
		return nil, err
	}
	err = roomFor(top, 0)
	_ = top.Close()
	if err != nil {
		return nil, err
	}
	f, err := v.root.OpenFile(rel(r.Filepath), mode, perm)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.New("only files can be written")
	}
	w := &written{File: f, path: shown(r.Filepath), changed: v.changed}
	if fl.Creat || fl.Trunc {
		w.tell() // made or emptied: told now, before any byte
	}
	return w, nil
}

// written is a file open for writing: it tells changed once, as soon as it
// is made or emptied or its first byte is written, so a change is told even
// when the session is cut before the file is closed.
type written struct {
	*os.File
	path    string
	changed func(op, path, to string)
	once    sync.Once
}

func (w *written) tell() {
	w.once.Do(func() {
		if w.changed != nil {
			w.changed("write", w.path, "")
		}
	})
}

// WriteAt writes, unless it would leave the disk with less than keepFree.
// Every write is checked against what it writes, not only what it adds to
// the file's length: a file made long and empty (a far write, or setstat
// to a larger size) takes disk only as it is filled. One open file can be
// written for many gigabytes, so each write is checked.
func (w *written) WriteAt(b []byte, off int64) (int, error) {
	if err := roomFor(w.File, int64(len(b))); err != nil {
		return 0, err
	}
	w.tell()
	return w.File.WriteAt(b, off)
}

func (v *volumeFS) Filecmd(r *sftp.Request) error {
	p := rel(r.Filepath)
	switch r.Method {
	case "Symlink", "Link":
		return errNoLinks
	}
	if v.readOnly {
		return errReadOnly
	}
	if err := tooLong(r); err != nil {
		return err
	}
	var op, to string
	switch r.Method {
	case "Setstat":
		if err := v.setstat(p, r); err != nil {
			return err
		}
		op = "setstat"
	case "Rename", "PosixRename":
		// Rename never replaces in plain SFTP; PosixRename may.
		t := rel(r.Target)
		if r.Method == "Rename" {
			if _, err := v.root.Lstat(t); err == nil {
				return fs.ErrExist
			}
		}
		if err := v.root.Rename(p, t); err != nil {
			return err
		}
		op, to = "rename", shown(r.Target)
	case "Rmdir":
		st, err := v.root.Lstat(p)
		if err != nil {
			return err
		}
		if !st.IsDir() {
			return errors.New("not a folder")
		}
		if err := v.root.Remove(p); err != nil {
			return err
		}
		op = "rmdir"
	case "Remove":
		st, err := v.root.Lstat(p)
		if err != nil {
			return err
		}
		if st.IsDir() {
			return errors.New("a folder is removed with rmdir")
		}
		if err := v.root.Remove(p); err != nil {
			return err
		}
		op = "delete"
	case "Mkdir":
		if err := v.root.Mkdir(p, 0o755); err != nil {
			return err
		}
		op = "mkdir"
	default:
		return sftp.ErrSSHFxOpUnsupported
	}
	if v.changed != nil {
		v.changed(op, shown(r.Filepath), to)
	}
	return nil
}

// PosixRename replaces the target, as posix-rename@openssh.com asks.
func (v *volumeFS) PosixRename(r *sftp.Request) error { return v.Filecmd(r) }

// setstat changes a file's size, rights or times. Owners are never changed.
func (v *volumeFS) setstat(p string, r *sftp.Request) error {
	fl, a := r.AttrFlags(), r.Attributes()
	if fl.UidGid {
		return errors.New("owners cannot be changed over SFTP")
	}
	if fl.Size {
		if a.Size > math.MaxInt64 {
			return errors.New("that size is too large")
		}
		f, err := v.root.OpenFile(p, os.O_WRONLY, 0)
		if err != nil {
			return err
		}
		// Made longer: checked as if the new length were written, so a
		// file cannot be made long first and filled after.
		if st, serr := f.Stat(); serr != nil {
			err = serr
		} else if grow := int64(a.Size) - st.Size(); grow > 0 {
			err = roomFor(f, grow)
		}
		if err != nil {
			_ = f.Close()
			return err
		}
		err = f.Truncate(int64(a.Size))
		if cerr := f.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return err
		}
	}
	if fl.Permissions {
		if err := v.root.Chmod(p, os.FileMode(a.Mode)&0o777); err != nil {
			return err
		}
	}
	if fl.Acmodtime {
		if err := v.root.Chtimes(p, time.Unix(int64(a.Atime), 0), time.Unix(int64(a.Mtime), 0)); err != nil {
			return err
		}
	}
	return nil
}

func (v *volumeFS) Filelist(r *sftp.Request) (sftp.ListerAt, error) {
	if err := tooLong(r); err != nil {
		return nil, err
	}
	p := rel(r.Filepath)
	switch r.Method {
	case "List":
		d, err := v.root.Open(p)
		if err != nil {
			return nil, err
		}
		defer func() { _ = d.Close() }()
		list, err := d.Readdir(-1)
		if err != nil {
			return nil, err
		}
		return listerAt(list), nil
	case "Stat":
		st, err := v.root.Stat(p)
		if err != nil {
			return nil, err
		}
		return listerAt{st}, nil
	case "Lstat":
		st, err := v.root.Lstat(p)
		if err != nil {
			return nil, err
		}
		return listerAt{st}, nil
	case "Readlink":
		// A link's target is not shown: it could name a place outside.
		return nil, errNoLinks
	}
	return nil, sftp.ErrSSHFxOpUnsupported
}

// Lstat answers lstat without following a final link.
func (v *volumeFS) Lstat(r *sftp.Request) (sftp.ListerAt, error) {
	if err := tooLong(r); err != nil {
		return nil, err
	}
	st, err := v.root.Lstat(rel(r.Filepath))
	if err != nil {
		return nil, err
	}
	return listerAt{st}, nil
}

// Readlink is refused (Filelist's Readlink).
func (v *volumeFS) Readlink(string) (string, error) { return "", errNoLinks }

type listerAt []os.FileInfo

func (l listerAt) ListAt(out []os.FileInfo, off int64) (int, error) {
	if off >= int64(len(l)) {
		return 0, io.EOF
	}
	n := copy(out, l[off:])
	if n < len(out) {
		return n, io.EOF
	}
	return n, nil
}
