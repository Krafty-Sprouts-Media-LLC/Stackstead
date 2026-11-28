//go:build linux

// Tests for the Files volume operations on a real folder, including the
// symlink cases the rules depend on (issue #815).
package files

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"errors"
	"io"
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

// Tests for the streamed operations: download, upload and archive (issue #815).

func TestOpenFileStreamsRegularFilesOnly(t *testing.T) {
	dir, v := newVolume(t)
	_ = os.WriteFile(filepath.Join(dir, "a.bin"), []byte("abcdef"), 0o644)
	_ = os.Mkdir(filepath.Join(dir, "d"), 0o755)
	_ = os.Symlink(filepath.Join(dir, "a.bin"), filepath.Join(dir, "ln"))
	f, size, err := v.OpenFile("a.bin")
	if err != nil || size != 6 {
		t.Fatalf("OpenFile = %d, %v", size, err)
	}
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if string(b) != "abcdef" {
		t.Errorf("content = %q", b)
	}
	if _, _, err := v.OpenFile("d"); err == nil {
		t.Error("OpenFile of a folder succeeded")
	}
	if _, _, err := v.OpenFile("ln"); err == nil {
		t.Error("OpenFile followed a link")
	}
}

func TestWriteFromReplacesOnlyOnCleanEnd(t *testing.T) {
	dir, v := newVolume(t)
	_ = os.WriteFile(filepath.Join(dir, "x.txt"), []byte("old"), 0o644)
	if n, err := v.WriteFrom("x.txt", strings.NewReader("new content"), 11); err != nil || n != 11 {
		t.Fatalf("WriteFrom = %d, %v", n, err)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "x.txt")); string(got) != "new content" {
		t.Errorf("content = %q", got)
	}
	// A reader that fails midway keeps the old file and leaves no temp file.
	_, err := v.WriteFrom("x.txt", io.MultiReader(strings.NewReader("half"), &failReader{}), 100)
	if err == nil {
		t.Fatal("WriteFrom with a failing reader succeeded")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "x.txt")); string(got) != "new content" {
		t.Errorf("after a failed upload = %q, want the old content", got)
	}
	entries, _ := os.ReadDir(dir)
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".stackstead-upload-") {
			t.Errorf("temporary file left behind: %s", e.Name())
		}
	}
}

type failReader struct{}

func (failReader) Read([]byte) (int, error) { return 0, errors.New("the connection dropped") }

func TestWriteFromShortUploadKeepsOldFile(t *testing.T) {
	dir, v := newVolume(t)
	_ = os.WriteFile(filepath.Join(dir, "x.txt"), []byte("old"), 0o644)
	// Promised 10 bytes, sent 4 and a clean end: the old file must stay.
	if _, err := v.WriteFrom("x.txt", strings.NewReader("half"), 10); err == nil {
		t.Fatal("a short upload was accepted")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "x.txt")); string(got) != "old" {
		t.Errorf("after a short upload = %q, want the old content", got)
	}
}

func TestWriteFromRefusesAFolder(t *testing.T) {
	dir, v := newVolume(t)
	_ = os.Mkdir(filepath.Join(dir, "d"), 0o755)
	if _, err := v.WriteFrom("d", strings.NewReader("x"), 1); err == nil {
		t.Error("WriteFrom replaced a folder")
	}
}

func TestTarGzSkipsSecretsAndKeepsLinksAsLinks(t *testing.T) {
	dir, v := newVolume(t)
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "stolen.txt"), []byte("outside"), 0o644)
	_ = os.Mkdir(filepath.Join(dir, "site"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "site", "index.html"), []byte("<h1>hi</h1>"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "site", ".env"), []byte("SECRET=1"), 0o600)
	_ = os.Symlink(outside, filepath.Join(dir, "site", "out"))

	var buf bytes.Buffer
	if err := v.TarGz("site", &buf, false); err != nil {
		t.Fatal(err)
	}
	got := readTar(t, buf.Bytes())
	if got["site/index.html"] != "<h1>hi</h1>" {
		t.Errorf("index.html missing or wrong: %v", got)
	}
	if _, ok := got["site/.env"]; ok {
		t.Error("a secret file went into the archive")
	}
	if _, ok := got["site/out/stolen.txt"]; ok {
		t.Error("the archive followed a link out of the volume")
	}
	if got["site/out"] != "link:"+outside {
		t.Errorf("link entry = %q, want the link itself", got["site/out"])
	}

	buf.Reset()
	if err := v.TarGz("site", &buf, true); err != nil {
		t.Fatal(err)
	}
	if got := readTar(t, buf.Bytes()); got["site/.env"] != "SECRET=1" {
		t.Errorf("admins' archive lacks the secret file: %v", got)
	}
}

// readTar reads a .tar.gz into name -> contents ("link:<target>" for links).
func readTar(t *testing.T, b []byte) map[string]string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	out := map[string]string{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		switch h.Typeflag {
		case tar.TypeSymlink:
			out[h.Name] = "link:" + h.Linkname
		case tar.TypeReg:
			body, _ := io.ReadAll(tr)
			out[h.Name] = string(body)
		default:
			out[h.Name] = ""
		}
	}
}
