// Tests for the helper's Files job and the program inside its container, on a
// temporary folder (issue #815).
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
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
