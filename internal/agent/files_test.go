// Tests for the helper's Files job and the program inside its container, on a
// temporary folder (issue #815).
package agent

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/files"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// answer runs the in-volume program on dir and reads its one JSON answer.
func answer(t *testing.T, dir string, stdin io.Reader, args ...string) proto.FilesResult {
	t.Helper()
	var out, errb bytes.Buffer
	if code := runFilesIn(dir, args, stdin, &out, &errb); code != 0 {
		t.Fatalf("%v: exit %d: %s", args, code, errb.String())
	}
	var r proto.FilesResult
	if err := json.Unmarshal(out.Bytes(), &r); err != nil {
		t.Fatalf("answer is not JSON: %v: %s", err, out.String())
	}
	return r
}

func TestFilesCommandRoundTrip(t *testing.T) {
	dir := t.TempDir()
	answer(t, dir, nil, "mkdir", "site")
	answer(t, dir, strings.NewReader("<h1>hi</h1>"), "write", "site/index.html")
	if got := answer(t, dir, nil, "read", "site/index.html"); string(got.Content) != "<h1>hi</h1>" {
		t.Errorf("read = %q", got.Content)
	}
	answer(t, dir, nil, "rename", "site/index.html", "site/home.html")
	ls := answer(t, dir, nil, "list", "site")
	if len(ls.Entries) != 1 || ls.Entries[0].Name != "home.html" {
		t.Errorf("list = %+v", ls.Entries)
	}
	answer(t, dir, nil, "delete", "site")
	if _, err := os.Stat(filepath.Join(dir, "site")); !os.IsNotExist(err) {
		t.Errorf("folder still there: %v", err)
	}
}

func TestFilesCommandRefusesEscape(t *testing.T) {
	dir := t.TempDir()
	got := answer(t, dir, nil, "read", "../etc/passwd")
	if got.Error == "" || len(got.Content) != 0 {
		t.Errorf("escape answer = %+v, want an error and no content", got)
	}
}

func TestFilesCommandBadUsage(t *testing.T) {
	var out, errb bytes.Buffer
	if code := runFilesIn(t.TempDir(), []string{"launch", "x"}, nil, &out, &errb); code != 2 {
		t.Errorf("unknown op exit = %d, want 2", code)
	}
}

// filesFake is a Driver that only has what a Files job needs, and records
// that it was called.
type filesFake struct {
	Driver
	ran bool
}

func (f *filesFake) HasImage(context.Context, string) bool { return true }
func (f *filesFake) Pull(context.Context, string, *proto.RegistryAuth) error {
	return nil
}
func (f *filesFake) RunOnce(context.Context, docker.OneShot, io.Reader, io.Writer) (string, error) {
	f.ran = true
	return "", errors.New("should not run")
}

func TestFilesJobRefusesChangeOnReadOnlyVolume(t *testing.T) {
	d := &filesFake{}
	r := &Reconciler{Driver: d}
	res := r.files(context.Background(), proto.Job{ID: "1", Kind: proto.JobFiles,
		Files: &proto.FilesJob{Volume: "v", ReadOnly: true, Op: proto.FilesDelete, Path: "a.txt"}})
	if res.OK || !strings.Contains(res.Message, "read-only") {
		t.Errorf("result = %+v, want a read-only refusal", res)
	}
	if d.ran {
		t.Error("a change on a read-only volume reached Docker")
	}
}

func TestFilesJobRefusesEscapingPath(t *testing.T) {
	d := &filesFake{}
	r := &Reconciler{Driver: d}
	res := r.files(context.Background(), proto.Job{ID: "1", Kind: proto.JobFiles,
		Files: &proto.FilesJob{Volume: "v", Op: proto.FilesRead, Path: "../../etc/shadow"}})
	if res.OK || d.ran {
		t.Errorf("escaping read: result = %+v, ran = %v", res, d.ran)
	}
}

func TestFilesJobRefusesUnknownOp(t *testing.T) {
	d := &filesFake{}
	r := &Reconciler{Driver: d}
	res := r.files(context.Background(), proto.Job{ID: "1", Kind: proto.JobFiles,
		Files: &proto.FilesJob{Volume: "v", Op: "shell"}})
	if res.OK || d.ran {
		t.Errorf("unknown op: result = %+v, ran = %v", res, d.ran)
	}
}

// volumeRunner is a Driver whose one-off containers run the real in-volume
// program on dir, so the streamed operations are tested end to end.
type volumeRunner struct {
	Driver
	dir string
}

func (v *volumeRunner) HasImage(context.Context, string) bool { return true }
func (v *volumeRunner) Pull(context.Context, string, *proto.RegistryAuth) error {
	return nil
}
func (v *volumeRunner) RunOnce(_ context.Context, o docker.OneShot, stdin io.Reader, stdout io.Writer) (string, error) {
	var errb bytes.Buffer
	if code := runFilesIn(v.dir, o.Cmd[1:], stdin, stdout, &errb); code != 0 {
		return errb.String(), &docker.ExitError{Code: code, Stderr: errb.String()}
	}
	return "", nil
}

// streamRig is a Reconciler whose frames are collected in out, per stream.
type streamRig struct {
	r    *Reconciler
	out  map[uint32]*bytes.Buffer
	ends map[uint32]bool
}

func newStreamRig(t *testing.T, dir string) *streamRig {
	t.Helper()
	g := &streamRig{out: map[uint32]*bytes.Buffer{}, ends: map[uint32]bool{}}
	g.r = &Reconciler{Driver: &volumeRunner{dir: dir}, Streams: NewStreams()}
	g.r.SendFrame = func(id uint32, p []byte) error {
		if len(p) == 0 {
			g.ends[id] = true
			return nil
		}
		if g.out[id] == nil {
			g.out[id] = &bytes.Buffer{}
		}
		g.out[id].Write(p)
		return nil
	}
	return g
}

func fileJob(stream uint32, op, path string) proto.Job {
	return proto.Job{ID: "j", Kind: proto.JobFiles, Stream: stream,
		Files: &proto.FilesJob{Volume: "v", Op: op, Path: path}}
}

func TestGetStreamsTheFile(t *testing.T) {
	dir := t.TempDir()
	body := bytes.Repeat([]byte("0123456789"), 20000) // 200 KB: several frames
	_ = os.WriteFile(filepath.Join(dir, "big.bin"), body, 0o644)
	g := newStreamRig(t, dir)
	const id = proto.FilesStreamBase + 7
	res := g.r.files(context.Background(), fileJob(id, proto.FilesGet, "big.bin"))
	if !res.OK {
		t.Fatalf("get failed: %s", res.Message)
	}
	if !g.ends[id] {
		t.Error("the download was not ended by an empty frame")
	}
	if got := g.out[id].Bytes(); !bytes.Equal(got, body) {
		t.Errorf("streamed %d bytes, want %d equal ones", len(got), len(body))
	}
}

func TestGetOfAFolderEndsTheStreamWithAnError(t *testing.T) {
	dir := t.TempDir()
	_ = os.Mkdir(filepath.Join(dir, "d"), 0o755)
	g := newStreamRig(t, dir)
	const id = proto.FilesStreamBase + 8
	res := g.r.files(context.Background(), fileJob(id, proto.FilesGet, "d"))
	if res.OK {
		t.Error("downloading a folder as a file succeeded")
	}
	if !g.ends[id] {
		t.Error("a failed download did not end its stream")
	}
}

func TestTarStreamsAFolderWithoutSecrets(t *testing.T) {
	dir := t.TempDir()
	_ = os.Mkdir(filepath.Join(dir, "site"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "site", "a.html"), []byte("<p>a</p>"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "site", ".env"), []byte("K=1"), 0o600)
	g := newStreamRig(t, dir)
	const id = proto.FilesStreamBase + 9
	if res := g.r.files(context.Background(), fileJob(id, proto.FilesTar, "site")); !res.OK {
		t.Fatalf("tar failed: %s", res.Message)
	}
	got := readTarBytes(t, g.out[id].Bytes())
	if got["site/a.html"] != "<p>a</p>" {
		t.Errorf("archive = %v", got)
	}
	if _, ok := got["site/.env"]; ok {
		t.Error("a secret name went into a non-admin archive")
	}
}

func TestPutWritesTheStreamedBytes(t *testing.T) {
	dir := t.TempDir()
	g := newStreamRig(t, dir)
	const id = proto.FilesStreamBase + 10
	j := fileJob(id, proto.FilesPut, "uploads/data.txt")
	j.Files.Size = 18 // "chunk-" three times
	_ = os.Mkdir(filepath.Join(dir, "uploads"), 0o755)
	// The helper prepares the stream when the job arrives (run.go); the test
	// does the same, then sends the bytes as the control server would.
	g.r.Streams.Prepare(id, j.Files.Window)
	done := make(chan proto.JobResult, 1)
	go func() { done <- g.r.files(context.Background(), j) }()
	for i := 0; i < 3; i++ {
		g.r.Streams.Frame(id, []byte("chunk-"))
	}
	g.r.Streams.Frame(id, nil) // the empty frame ends the upload
	res := <-done
	if !res.OK {
		t.Fatalf("put failed: %s", res.Message)
	}
	got, _ := os.ReadFile(filepath.Join(dir, "uploads", "data.txt"))
	if string(got) != "chunk-chunk-chunk-" {
		t.Errorf("written = %q", got)
	}
}

func TestPutOnReadOnlyVolumeIsRefused(t *testing.T) {
	dir := t.TempDir()
	g := newStreamRig(t, dir)
	j := fileJob(proto.FilesStreamBase+11, proto.FilesPut, "x.txt")
	j.Files.Size = 1
	j.Files.ReadOnly = true
	if res := g.r.files(context.Background(), j); res.OK {
		t.Error("an upload to a read-only volume was accepted")
	}
}

// readTarBytes reads a tar.gz into name -> contents.
func readTarBytes(t *testing.T, b []byte) map[string]string {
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
		if h.Typeflag == tar.TypeReg {
			body, _ := io.ReadAll(tr)
			out[h.Name] = string(body)
		}
	}
}

// putJob runs an upload of body to path through the helper, as the control
// server sends it, and gives the helper's answer.
func putJob(t *testing.T, g *streamRig, id uint32, path, body string, replace bool) proto.JobResult {
	t.Helper()
	j := fileJob(id, proto.FilesPut, path)
	j.Files.Size = int64(len(body))
	j.Files.Replace = replace
	g.r.Streams.Prepare(id, j.Files.Window)
	done := make(chan proto.JobResult, 1)
	go func() { done <- g.r.files(context.Background(), j) }()
	g.r.Streams.Frame(id, []byte(body))
	g.r.Streams.Frame(id, nil)
	return <-done
}

func codeOf(res proto.JobResult) string {
	if res.Files == nil {
		return ""
	}
	return res.Files.Code
}

// An upload never replaces a file unless the person chose Replace (#1234),
// and the refusal carries its code so the tab can ask.
func TestPutWithoutReplaceKeepsTheFileAndSaysSo(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("old"), 0o644)
	g := newStreamRig(t, dir)
	res := putJob(t, g, proto.FilesStreamBase+20, "a.txt", "new", false)
	if res.OK || codeOf(res) != proto.FilesExists {
		t.Fatalf("put without Replace = %+v, want a refusal %q", res, proto.FilesExists)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "old" {
		t.Errorf("content = %q, want the old file", got)
	}
	if res := putJob(t, g, proto.FilesStreamBase+21, "a.txt", "new", true); !res.OK {
		t.Fatalf("put with Replace: %s", res.Message)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "new" {
		t.Errorf("content = %q, want the new file", got)
	}
}

// A save names the version it opened; the helper refuses one the app changed since.
func TestWriteOfAChangedFileIsRefused(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two"), 0o644)
	r := &Reconciler{Driver: &volumeRunner{dir: dir}}
	job := func(base string) proto.JobResult {
		return r.files(context.Background(), proto.Job{ID: "w", Kind: proto.JobFiles,
			Files: &proto.FilesJob{Volume: "v", Op: proto.FilesWrite, Path: "a.txt", Content: []byte("mine"), Base: base}})
	}
	if res := job(files.Version([]byte("one"))); res.OK || codeOf(res) != proto.FilesChanged {
		t.Fatalf("save of an old version = %+v, want a refusal %q", res, proto.FilesChanged)
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "two" {
		t.Errorf("content = %q, want the app's version", got)
	}
	if res := job(files.Version([]byte("two"))); !res.OK {
		t.Fatalf("save of the current version: %s", res.Message)
	}
}

// NoSecret keeps a folder that holds a secret-looking file.
func TestDeleteWithNoSecretKeepsAFolderHoldingASecret(t *testing.T) {
	dir := t.TempDir()
	_ = os.MkdirAll(filepath.Join(dir, "site"), 0o755)
	_ = os.WriteFile(filepath.Join(dir, "site", "tls.pem"), []byte("k"), 0o600)
	r := &Reconciler{Driver: &volumeRunner{dir: dir}}
	for _, op := range []string{proto.FilesDelete, proto.FilesRename} {
		res := r.files(context.Background(), proto.Job{ID: "d", Kind: proto.JobFiles,
			Files: &proto.FilesJob{Volume: "v", Op: op, Path: "site", To: "web", NoSecret: true}})
		if res.OK || codeOf(res) != proto.FilesSecret {
			t.Errorf("%s with NoSecret = %+v, want a refusal %q", op, res, proto.FilesSecret)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "site", "tls.pem")); err != nil {
		t.Errorf("the folder changed: %v", err)
	}
}

// stat answers one name and the free space, so an upload can be refused first.
func TestStatAnswersTheNameAndTheFreeSpace(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("abc"), 0o644)
	got := answer(t, dir, nil, "stat", "a.txt")
	if len(got.Entries) != 1 || got.Entries[0].Name != "a.txt" || got.Entries[0].Size != 3 || got.Free <= 0 {
		t.Errorf("stat a.txt = %+v", got)
	}
	if got := answer(t, dir, nil, "stat", "none.txt"); len(got.Entries) != 0 || got.Error != "" || got.Free <= 0 {
		t.Errorf("stat none.txt = %+v", got)
	}
}

// The helper takes only a version as Base, so nothing rides in with it.
func TestWriteWithABadBaseIsRefused(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "a.txt"), []byte("two"), 0o644)
	r := &Reconciler{Driver: &volumeRunner{dir: dir}}
	res := r.files(context.Background(), proto.Job{ID: "w", Kind: proto.JobFiles,
		Files: &proto.FilesJob{Volume: "v", Op: proto.FilesWrite, Path: "a.txt", Content: []byte("mine"), Base: "x,replace"}})
	if res.OK {
		t.Fatal("a write with a bad base ran")
	}
	if got, _ := os.ReadFile(filepath.Join(dir, "a.txt")); string(got) != "two" {
		t.Errorf("content = %q", got)
	}
}
