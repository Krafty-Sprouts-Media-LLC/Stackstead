package sftpd

import (
	"bytes"
	"io/fs"
	"os"
	"path/filepath"
	"sync/atomic"
	"syscall"
	"testing"
)

// stubDisk makes freeSpace read a base less what the files in dir take on
// disk (their blocks), so a file made long and empty costs nothing until
// it is filled, as on a real disk. room sets the base so that n bytes more
// than keepFree are free now.
func stubDisk(t *testing.T, dir string) (room func(n int64)) {
	t.Helper()
	used := func() int64 {
		var n int64
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			if info, err := d.Info(); err == nil {
				if st, ok := info.Sys().(*syscall.Stat_t); ok {
					n += int64(st.Blocks) * 512
				}
			}
			return nil
		})
		return n
	}
	var base atomic.Int64
	old := freeSpace
	freeSpace = func(*os.File) (int64, error) { return base.Load() - used(), nil }
	t.Cleanup(func() { freeSpace = old })
	return func(n int64) { base.Store(keepFree + n + used()) }
}

// A file made long and empty first, by setstat or by a write far past its
// end, is still checked as it is filled; and two files written at once are
// each checked against what the other took (owner's round 2 of #1474).
func TestSFTP_FillingAFileMadeLongFirstIsChecked(t *testing.T) {
	r := serve(t, nil)
	room := stubDisk(t, r.dir)
	c, _ := r.client(t)
	room(20000)

	// setstat to a larger size is checked as if it were written.
	if err := os.WriteFile(filepath.Join(r.dir, "long.bin"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Truncate("/long.bin", 1<<20); err == nil {
		t.Fatal("a file was made 1 MiB long with 20,000 bytes of room")
	}
	if st, _ := os.Stat(filepath.Join(r.dir, "long.bin")); st.Size() != 0 {
		t.Fatalf("the refused setstat changed the size to %d", st.Size())
	}

	// A far write, then the gap below it filled: each fill is checked.
	f, err := c.OpenFile("/far.bin", os.O_WRONLY|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("z"), 1<<20); err != nil {
		t.Fatalf("one byte far out: %v", err)
	}
	room(12000) // room for one 8000-byte fill, not two
	chunk := bytes.Repeat([]byte("x"), 8000)
	if _, err := f.WriteAt(chunk, 0); err != nil {
		t.Fatalf("the first fill, with room: %v", err)
	}
	if _, err := f.WriteAt(chunk, 8000); err == nil {
		t.Fatal("filling the gap past the margin was taken")
	}
	_ = f.Close()
	_ = c.Remove("/far.bin")

	// Two handles at once: the second's writes count against the first's.
	room(20000) // room for two 8000-byte writes, not three
	a, err := c.OpenFile("/a.bin", os.O_WRONLY|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.OpenFile("/b.bin", os.O_WRONLY|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(chunk); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write(chunk); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(chunk); err == nil {
		t.Fatal("two handles together passed the margin")
	}
	_ = a.Close()
	_ = b.Close()
}
