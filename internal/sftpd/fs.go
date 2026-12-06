package sftpd

import (
	"errors"
	"io"
	"io/fs"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
)

// errReadOnly refuses every change to a read-only volume.
var errReadOnly = errors.New("this volume is read-only, so nothing can be changed in it")

// errNoLinks refuses making links: a link could point anywhere, and the
// volume's files are the only thing this server shows (decision 0021).
var errNoLinks = errors.New("links cannot be made over SFTP here")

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
	fl := r.Pflags()
	mode := 0
	switch {
	case fl.Read && (fl.Write || fl.Append):
		mode = os.O_RDWR
	default:
		mode = os.O_WRONLY
	}
	if fl.Append {
		mode |= os.O_APPEND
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
	f, err := v.root.OpenFile(rel(r.Filepath), mode, perm)
	if err != nil {
		return nil, err
	}
	st, err := f.Stat()
	if err != nil || !st.Mode().IsRegular() {
		_ = f.Close()
		return nil, errors.New("only files can be written")
	}
	return &written{File: f, path: shown(r.Filepath), changed: v.changed, created: fl.Creat || fl.Trunc}, nil
}

// written is a file open for writing: it tells changed once, when it is
// closed, if anything was written (or it was made or emptied).
type written struct {
	*os.File
	path    string
	changed func(op, path, to string)
	created bool
	mu      sync.Mutex
	wrote   bool
}

func (w *written) WriteAt(b []byte, off int64) (int, error) {
	w.mu.Lock()
	w.wrote = true
	w.mu.Unlock()
	return w.File.WriteAt(b, off)
}

func (w *written) Close() error {
	err := w.File.Close()
	w.mu.Lock()
	tell := w.wrote || w.created
	w.mu.Unlock()
	if tell && w.changed != nil {
		w.changed("write", w.path, "")
	}
	return err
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
		f, err := v.root.OpenFile(p, os.O_WRONLY, 0)
		if err != nil {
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
