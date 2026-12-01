// Tests for the Files tab's HTTP API (issue #815): who may list, download,
// archive and upload, that secret-looking files stay with admins and owners,
// that a read-only volume takes no upload, and that an upload is recorded in
// Activity. The helper is a fake that keeps files in memory.
package api_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeFiles answers Files jobs as a helper does. A download sends the file's
// bytes on the job's stream; an upload's bytes arrive as frames and are kept
// only when their count matches the size the job promised.
type fakeFiles struct {
	streams *filesvc.Streams

	mu      sync.Mutex
	files   map[string][]byte // what a download finds, by path
	uploads map[string][]byte // what uploads wrote, by path
	jobs    []proto.Job       // every file job, in order
	ends    map[uint32]chan struct{}
	bufs    map[uint32][]byte
}

func newFakeFiles() *fakeFiles {
	return &fakeFiles{streams: filesvc.NewStreams(), files: map[string][]byte{},
		uploads: map[string][]byte{}, ends: map[uint32]chan struct{}{}, bufs: map[uint32][]byte{}}
}

// refusal is the helper's answer when it cannot do the job.
func refusal(j proto.Job, msg string) proto.JobResult {
	return proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: false, Message: msg}
}

func (f *fakeFiles) record(j proto.Job) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.jobs = append(f.jobs, j)
}

// RunJob serves downloads (a file, or a folder as a tar).
func (f *fakeFiles) RunJob(_ context.Context, server uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	f.record(j)
	fj := j.Files
	if fj == nil || (fj.Op != proto.FilesGet && fj.Op != proto.FilesTar) {
		return refusal(j, "unexpected job"), nil
	}
	f.mu.Lock()
	body, ok := f.files[fj.Path]
	f.mu.Unlock()
	if !ok {
		return refusal(j, fj.Path+" was not found"), nil
	}
	if len(body) > 0 {
		f.streams.Frame(server, j.Stream, body)
	}
	f.streams.Frame(server, j.Stream, nil)
	return proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}, nil
}

// StartJob takes an upload; the answer comes once the body has ended.
func (f *fakeFiles) StartJob(_ context.Context, _ uuid.UUID, j proto.Job) (func() (proto.JobResult, error), error) {
	f.record(j)
	fj := j.Files
	end := make(chan struct{})
	f.mu.Lock()
	f.ends[j.Stream] = end
	f.mu.Unlock()
	return func() (proto.JobResult, error) {
		<-end
		f.mu.Lock()
		defer f.mu.Unlock()
		got := f.bufs[j.Stream]
		if fj == nil || int64(len(got)) != fj.Size {
			return refusal(j, "the upload stopped early, so the file was not replaced"), nil
		}
		f.uploads[fj.Path] = got
		return proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}, nil
	}, nil
}

// Send takes messages to the helper (a download's acknowledgements); none matter here.
func (f *fakeFiles) Send(context.Context, uuid.UUID, string, any) error { return nil }

// SendFrame takes the upload's bytes from the control server; an empty frame ends them.
func (f *fakeFiles) SendFrame(_ context.Context, _ uuid.UUID, id uint32, p []byte) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(p) == 0 {
		if ch := f.ends[id]; ch != nil {
			close(ch)
			delete(f.ends, id)
		}
		return nil
	}
	f.bufs[id] = append(f.bufs[id], p...)
	return nil
}

// lastOp is the most recent file job's operation, or "" when none ran.
func (f *fakeFiles) lastOp() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.jobs) == 0 {
		return ""
	}
	if fj := f.jobs[len(f.jobs)-1].Files; fj != nil {
		return fj.Op
	}
	return ""
}

// newFilesEnv is a server whose helper is the fake, with an app that has a
// writable volume "data" and a read-only volume "ro".
func newFilesEnv(t *testing.T) (*env, *fakeFiles, *http.Client, string, string) {
	t.Helper()
	f := newFakeFiles()
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.LogJobs = f
		d.Files = &filesvc.Transport{Jobs: f, Starter: f, Hub: f, Streams: f.streams}
	})
	owner, ws := e.admin()
	_, _, svc, _ := e.project(t, owner, ws)
	base := "/api/v1/workspaces/" + ws + "/services/" + svc
	code, out := e.do(owner, "PATCH", base+"/settings", map[string]any{"Settings": map[string]any{"volumes": []map[string]any{
		{"name": "data", "path": "/data"}, {"name": "ro", "path": "/ro", "readOnly": true}}}})
	if code != 200 {
		t.Fatalf("set volumes = %d %v", code, out)
	}
	return e, f, owner, ws, svc
}

// filesPath is the files route for the app svc in workspace ws.
func filesPath(ws, svc, rest string) string {
	return "/api/v1/workspaces/" + ws + "/services/" + svc + "/files" + rest
}

// rawDo sends a request and gives its status, headers and body bytes.
func rawDo(t *testing.T, e *env, c *http.Client, method, path string, body io.Reader, chunked bool) (int, http.Header, []byte) {
	t.Helper()
	req, err := http.NewRequest(method, e.srv.URL+path, body)
	if err != nil {
		t.Fatal(err)
	}
	if chunked {
		req.ContentLength = -1 // sent with no length, as a streamed body is
	}
	res, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, res.Header, b
}

func TestFilesVolumesAreListedForEveryoneWhoSeesTheApp(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	code, out := e.do(viewer, "GET", filesPath(ws, svc, ""), nil)
	vols, _ := out["volumes"].([]any)
	if code != 200 || len(vols) != 2 {
		t.Fatalf("viewer lists volumes = %d %v", code, out)
	}
}

func TestFilesDownloadStreamsTheFile(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	developer, _ := e.join(owner, ws, "dev@example.com", "developer")
	f.files["site/index.html"] = []byte("<h1>hi</h1>")
	code, hdr, body := rawDo(t, e, developer, "GET", filesPath(ws, svc, "/download?volume=data&path="+url.QueryEscape("site/index.html")), nil, false)
	if code != 200 || string(body) != "<h1>hi</h1>" {
		t.Fatalf("download = %d %q", code, body)
	}
	if !strings.Contains(hdr.Get("Content-Disposition"), "index.html") {
		t.Errorf("Content-Disposition = %q, want the file's name", hdr.Get("Content-Disposition"))
	}
}

func TestFilesDownloadRefusedForViewer(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	viewer, _ := e.join(owner, ws, "viewer@example.com", "viewer")
	f.files["a.txt"] = []byte("x")
	code, _, _ := rawDo(t, e, viewer, "GET", filesPath(ws, svc, "/download?volume=data&path=a.txt"), nil, false)
	if code != 403 {
		t.Fatalf("viewer download = %d, want 403", code)
	}
	if f.lastOp() != "" {
		t.Errorf("a refused download still reached the helper (%q)", f.lastOp())
	}
}

func TestFilesSecretDownloadNeedsAdmin(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	developer, _ := e.join(owner, ws, "dev@example.com", "developer")
	f.files[".env"] = []byte("KEY=1")
	code, _, _ := rawDo(t, e, developer, "GET", filesPath(ws, svc, "/download?volume=data&path=.env"), nil, false)
	if code != 403 {
		t.Fatalf("developer reads .env = %d, want 403", code)
	}
	code, _, body := rawDo(t, e, owner, "GET", filesPath(ws, svc, "/download?volume=data&path=.env"), nil, false)
	if code != 200 || string(body) != "KEY=1" {
		t.Fatalf("owner reads .env = %d %q", code, body)
	}
}

func TestFilesMissingFileSaysSo(t *testing.T) {
	e, _, owner, ws, svc := newFilesEnv(t)
	code, _, body := rawDo(t, e, owner, "GET", filesPath(ws, svc, "/download?volume=data&path=nope.txt"), nil, false)
	if code != 422 || !strings.Contains(string(body), "nope.txt was not found") {
		t.Fatalf("missing file = %d %s", code, body)
	}
}

func TestFilesArchiveLeavesSecretsOutForDevelopers(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	developer, _ := e.join(owner, ws, "dev@example.com", "developer")
	f.files["site"] = []byte("ARCHIVE")
	code, hdr, body := rawDo(t, e, developer, "GET", filesPath(ws, svc, "/archive?volume=data&path=site"), nil, false)
	if code != 200 || string(body) != "ARCHIVE" || hdr.Get("Content-Type") != "application/gzip" {
		t.Fatalf("archive = %d %q %q", code, hdr.Get("Content-Type"), body)
	}
	if !strings.Contains(hdr.Get("Content-Disposition"), "site.tar.gz") {
		t.Errorf("Content-Disposition = %q, want site.tar.gz", hdr.Get("Content-Disposition"))
	}
	f.mu.Lock()
	last := f.jobs[len(f.jobs)-1].Files
	f.mu.Unlock()
	if last.Op != proto.FilesTar || last.IncludeSecret {
		t.Errorf("developer archive job = %+v, want a tar without secrets", last)
	}
	code, _, _ = rawDo(t, e, owner, "GET", filesPath(ws, svc, "/archive?volume=data&path=site"), nil, false)
	f.mu.Lock()
	last = f.jobs[len(f.jobs)-1].Files
	f.mu.Unlock()
	if code != 200 || !last.IncludeSecret {
		t.Errorf("owner archive = %d, job %+v, want secrets included", code, last)
	}
}

func TestFilesUploadStreamsAndIsRecorded(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	developer, _ := e.join(owner, ws, "dev@example.com", "developer")
	code, _, body := rawDo(t, e, developer, "PUT", filesPath(ws, svc, "/upload?volume=data&path=docs/a.txt"), bytes.NewReader([]byte("hello")), false)
	if code != 200 {
		t.Fatalf("upload = %d %s", code, body)
	}
	f.mu.Lock()
	got := string(f.uploads["docs/a.txt"])
	f.mu.Unlock()
	if got != "hello" {
		t.Errorf("uploaded = %q, want hello", got)
	}
	var n int
	_ = e.deps.Pool.QueryRow(context.Background(), `select count(*) from activity where action = 'files.upload'`).Scan(&n)
	if n != 1 {
		t.Errorf("files.upload activity rows = %d, want 1", n)
	}
}

func TestFilesUploadNeedsItsSize(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	code, _, _ := rawDo(t, e, owner, "PUT", filesPath(ws, svc, "/upload?volume=data&path=a.txt"), strings.NewReader("streamed"), true)
	if code != 422 {
		t.Fatalf("upload without a size = %d, want 422", code)
	}
	f.mu.Lock()
	n := len(f.uploads)
	f.mu.Unlock()
	if n != 0 {
		t.Errorf("an upload without a size was stored")
	}
}

func TestFilesUploadSecretNeedsAdmin(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	developer, _ := e.join(owner, ws, "dev@example.com", "developer")
	code, _, _ := rawDo(t, e, developer, "PUT", filesPath(ws, svc, "/upload?volume=data&path=.env"), bytes.NewReader([]byte("K=2")), false)
	if code != 403 {
		t.Fatalf("developer uploads .env = %d, want 403", code)
	}
	f.mu.Lock()
	n := len(f.uploads)
	f.mu.Unlock()
	if n != 0 {
		t.Errorf("a refused secret upload was stored")
	}
}

func TestFilesUploadRefusedOnReadOnlyVolume(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	code, _, body := rawDo(t, e, owner, "PUT", filesPath(ws, svc, "/upload?volume=ro&path=a.txt"), bytes.NewReader([]byte("x")), false)
	if code != 422 || !strings.Contains(string(body), "read-only") {
		t.Fatalf("upload to a read-only volume = %d %s", code, body)
	}
	f.mu.Lock()
	n := len(f.uploads)
	f.mu.Unlock()
	if n != 0 {
		t.Errorf("a read-only volume took an upload")
	}
}

// A path that leaves the volume is refused before the helper is asked, for
// every way the Files tab names one (#815; the V7 Files tab, 2026-12-01).
func TestFilesPathOutsideTheVolumeIsRefused(t *testing.T) {
	e, f, owner, ws, svc := newFilesEnv(t)
	out := url.QueryEscape("../../etc/passwd")
	for _, c := range []struct {
		method, path string
		body         any
	}{
		{"GET", filesPath(ws, svc, "?volume=data&path="+out), nil},
		{"GET", filesPath(ws, svc, "/download?volume=data&path="+out), nil},
		{"GET", filesPath(ws, svc, "/archive?volume=data&path="+out), nil},
		{"GET", filesPath(ws, svc, "/content?volume=data&path="+out), nil},
		{"PUT", filesPath(ws, svc, "/content?volume=data"), map[string]any{"path": "../x.txt", "content": "x"}},
		{"POST", filesPath(ws, svc, "/folders?volume=data&path="+out), nil},
		{"POST", filesPath(ws, svc, "/rename?volume=data"), map[string]any{"path": "a.txt", "to": "../a.txt"}},
		{"POST", filesPath(ws, svc, "/rename?volume=data"), map[string]any{"path": "../a.txt", "to": "b.txt"}},
		{"DELETE", filesPath(ws, svc, "?volume=data&path="+out), nil},
	} {
		code, body := e.do(owner, c.method, c.path, c.body)
		if code < 400 || code >= 500 {
			t.Errorf("%s %s = %d %v, want it refused", c.method, c.path, code, body)
		}
	}
	code, _, _ := rawDo(t, e, owner, "PUT", filesPath(ws, svc, "/upload?volume=data&path="+out), strings.NewReader("x"), false)
	if code < 400 || code >= 500 {
		t.Errorf("upload outside the volume = %d, want it refused", code)
	}
	if op := f.lastOp(); op != "" {
		t.Errorf("a path outside the volume reached the helper (%q)", op)
	}
}
