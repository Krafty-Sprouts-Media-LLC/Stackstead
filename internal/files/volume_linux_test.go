//go:build linux

// Tests for the Files volume operations on a real folder, including the
// symlink cases the rules depend on (issue #815).
package files

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// newVolume makes a temp volume root and opens it.
func newVolume(t *testing.T) (string, *Volume) {
	t.Helper()
	dir := t.TempDir()
	v, err := OpenVolume(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = v.Close() })
	return dir, v
}

func TestWriteReadRoundTrip(t *testing.T) {
	dir, v := newVolume(t)
	if err := os.MkdirAll(filepath.Join(dir, "site"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := v.Write("site/index.html", []byte("<h1>hi</h1>")); err != nil {
		t.Fatal(err)
	}
	got, err := v.Read("site/index.html")
	if err != nil || string(got) != "<h1>hi</h1>" {
		t.Fatalf("Read = %q, %v", got, err)
	}
	// Writing again replaces, not appends.
	if err := v.Write("site/index.html", []byte("x")); err != nil {
		t.Fatal(err)
	}
	if got, _ := v.Read("site/index.html"); string(got) != "x" {
		t.Errorf("after rewrite = %q", got)
	}
}

func TestWriteRefusesTooBig(t *testing.T) {
	_, v := newVolume(t)
	big := make([]byte, proto.FilesMaxText+1)
	if err := v.Write("a.txt", big); !errors.Is(err, ErrTooBig) {
		t.Errorf("err = %v, want ErrTooBig", err)
	}
}

func TestListKindsAndTruncation(t *testing.T) {
	dir, v := newVolume(t)
	_ = os.Mkdir(filepath.Join(dir, "sub"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("abc"), 0o644)
	entries, trunc, err := v.List("")
	if err != nil || trunc {
		t.Fatalf("List = %v, %v", trunc, err)
	}
	kinds := map[string]string{}
	sizes := map[string]int64{}
	for _, e := range entries {
		kinds[e.Name] = e.Kind
		sizes[e.Name] = e.Size
	}
	if kinds["sub"] != "dir" || kinds["a.txt"] != "file" || sizes["a.txt"] != 3 {
		t.Errorf("entries = %+v", entries)
	}
}

func TestMkdirRenameDelete(t *testing.T) {
	dir, v := newVolume(t)
	if err := v.Mkdir("new"); err != nil {
		t.Fatal(err)
	}
	if err := v.Mkdir("new"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("second Mkdir err = %v", err)
	}
	_ = os.WriteFile(filepath.Join(dir, "new", "f.txt"), []byte("1"), 0o644)
	if err := v.Rename("new/f.txt", "new/g.txt"); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(dir, "taken"), []byte("2"), 0o644)
	if err := v.Rename("new/g.txt", "taken"); err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Errorf("rename over a file err = %v, want already exists", err)
	}
	if err := v.Delete("new"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "new")); !os.IsNotExist(err) {
		t.Errorf("folder still there: %v", err)
	}
}

// A symlink inside the volume pointing out of it must never be followed:
// listed as a link, refused for read, write, and as a path component.
func TestSymlinkOutsideIsNotFollowed(t *testing.T) {
	dir, v := newVolume(t)
	outside := t.TempDir()
	secret := filepath.Join(outside, "secret.txt")
	_ = os.WriteFile(secret, []byte("nope"), 0o644)
	if err := os.Symlink(outside, filepath.Join(dir, "escape")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(dir, "file-link")); err != nil {
		t.Fatal(err)
	}

	entries, _, err := v.List("")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if (e.Name == "escape" || e.Name == "file-link") && e.Kind != "link" {
			t.Errorf("%s listed as %s, want link", e.Name, e.Kind)
		}
	}
	if _, err := v.Read("file-link"); err == nil {
		t.Error("Read followed a file link")
	}
	if err := v.Write("file-link", []byte("pwned")); err == nil {
		t.Error("Write followed a file link")
	}
	if got, _ := os.ReadFile(secret); string(got) != "nope" {
		t.Errorf("secret changed to %q", got)
	}
	if _, _, err := v.List("escape"); err == nil {
		t.Error("List walked through a folder link")
	}
	if err := v.Write("escape/new.txt", []byte("x")); err == nil {
		t.Error("Write walked through a folder link")
	}
	if _, err := os.Stat(filepath.Join(outside, "new.txt")); !os.IsNotExist(err) {
		t.Error("a file was created outside the volume")
	}
}

func TestDeleteLinkRemovesLinkOnly(t *testing.T) {
	dir, v := newVolume(t)
	outside := t.TempDir()
	keep := filepath.Join(outside, "keep.txt")
	_ = os.WriteFile(keep, []byte("keep"), 0o644)
	_ = os.Symlink(outside, filepath.Join(dir, "lnk"))
	if err := v.Delete("lnk"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("file outside was removed through a link: %v", err)
	}
}

func TestDeleteFolderWithLinkInside(t *testing.T) {
	dir, v := newVolume(t)
	outside := t.TempDir()
	keep := filepath.Join(outside, "keep.txt")
	_ = os.WriteFile(keep, []byte("keep"), 0o644)
	_ = os.Mkdir(filepath.Join(dir, "d"), 0o755)
	_ = os.Symlink(outside, filepath.Join(dir, "d", "lnk"))
	if err := v.Delete("d"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(keep); err != nil {
		t.Errorf("file outside was removed by a folder delete: %v", err)
	}
}

func TestRootCannotBeChanged(t *testing.T) {
	_, v := newVolume(t)
	if err := v.Delete(""); err == nil {
		t.Error("Delete of the root succeeded")
	}
	if err := v.Write("", []byte("x")); err == nil {
		t.Error("Write to the root succeeded")
	}
}
