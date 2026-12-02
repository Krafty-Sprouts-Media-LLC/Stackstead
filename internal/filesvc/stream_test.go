// Tests for the control server's streamed Files transfers with a fake helper
// that sends frames on the stream the job names (issue #815).
package filesvc

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeHelper answers jobs and sends frames for them, as a helper would.
type fakeHelper struct {
	mu     sync.Mutex
	frames map[uint32][]byte
	ended  map[uint32]bool
	endCh  map[uint32]chan struct{}
	// server is the server the last job went to; sent holds the messages
	// the control server sent (acknowledgements, ends).
	server uuid.UUID
	sent   []proto.Envelope
	// serve runs when a job arrives, on the job's stream.
	serve func(h *fakeHelper, j proto.Job) proto.JobResult
}

// RunJob answers a job as a download helper does: the job's own frames are
// consumed first, then the result is given.
func (h *fakeHelper) RunJob(_ context.Context, server uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	h.mu.Lock()
	h.server = server
	h.mu.Unlock()
	return h.serve(h, j), nil
}

// Send records a message the control server sent to the helper.
func (h *fakeHelper) Send(_ context.Context, _ uuid.UUID, typ string, body any) error {
	b, err := proto.Encode(typ, body)
	if err != nil {
		return err
	}
	env, err := proto.Decode(b)
	if err != nil {
		return err
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sent = append(h.sent, env)
	return nil
}

// StartJob answers an upload as the real helper does: a refusal at once,
// otherwise only after the end frame (it reads the body to its end first).
func (h *fakeHelper) StartJob(_ context.Context, _ uuid.UUID, j proto.Job) (func() (proto.JobResult, error), error) {
	res := h.serve(h, j)
	if !res.OK {
		return func() (proto.JobResult, error) { return res, nil }, nil
	}
	ch := h.endChan(j.Stream)
	return func() (proto.JobResult, error) {
		<-ch
		return res, nil
	}, nil
}

func (h *fakeHelper) endChan(id uint32) chan struct{} {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.endCh[id] == nil {
		h.endCh[id] = make(chan struct{})
	}
	return h.endCh[id]
}

// SendFrame is the control server sending bytes to the helper: the helper
// records them (upload) and an empty frame ends the stream.
func (h *fakeHelper) SendFrame(_ context.Context, _ uuid.UUID, id uint32, p []byte) error {
	if len(p) == 0 {
		h.mu.Lock()
		defer h.mu.Unlock()
		if !h.ended[id] {
			h.ended[id] = true
			if h.endCh[id] == nil {
				h.endCh[id] = make(chan struct{})
			}
			close(h.endCh[id])
		}
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.frames[id] = append(h.frames[id], p...)
	return nil
}

func newFake(serve func(h *fakeHelper, j proto.Job) proto.JobResult) *fakeHelper {
	return &fakeHelper{frames: map[uint32][]byte{}, ended: map[uint32]bool{}, endCh: map[uint32]chan struct{}{}, serve: serve}
}

func TestStreamsFramesEndAndFail(t *testing.T) {
	s := NewStreams()
	id := s.NextID()
	srv := uuid.New()
	rd := s.Open(id, srv, nil)
	go func() {
		s.Frame(srv, id, []byte("ab"))
		s.Frame(srv, id, []byte("cd"))
		s.Frame(srv, id, nil)
	}()
	got, err := io.ReadAll(rd)
	if err != nil || string(got) != "abcd" {
		t.Errorf("ReadAll = %q, %v", got, err)
	}

	id2 := s.NextID()
	rd2 := s.Open(id2, srv, nil)
	boom := errors.New("the job failed")
	s.Fail(id2, boom)
	if _, err := io.ReadAll(rd2); !errors.Is(err, boom) {
		t.Errorf("after Fail err = %v, want %v", err, boom)
	}
	if id2 == id || id2 < proto.FilesStreamBase {
		t.Errorf("stream ids = %d, %d: want distinct, from FilesStreamBase", id, id2)
	}
}

func TestDownloadStreamsBytesFromTheHelper(t *testing.T) {
	s := NewStreams()
	h := newFake(func(h *fakeHelper, j proto.Job) proto.JobResult {
		// The frames are consumed (by the download's reader) before the answer.
		s.Frame(h.server, j.Stream, []byte("hello "))
		s.Frame(h.server, j.Stream, []byte("world"))
		s.Frame(h.server, j.Stream, nil)
		return proto.JobResult{ID: j.ID, OK: true}
	})
	tr := &Transport{Jobs: h, Starter: h, Hub: h, Streams: s}
	rd, err := tr.Download(context.Background(), target(false), proto.FilesJob{Op: proto.FilesGet, Path: "a.txt"})
	if err != nil {
		t.Fatal(err)
	}
	got, err := io.ReadAll(rd)
	if err != nil || string(got) != "hello world" {
		t.Errorf("download = %q, %v", got, err)
	}
}

func TestDownloadRefusalComesBackAsInvalid(t *testing.T) {
	s := NewStreams()
	h := newFake(func(h *fakeHelper, j proto.Job) proto.JobResult {
		// The helper refuses before any frame: ends the stream with its words.
		go s.Fail(j.Stream, actions.Invalid("d is a folder"))
		return proto.JobResult{ID: j.ID, OK: false, Message: "d is a folder"}
	})
	tr := &Transport{Jobs: h, Starter: h, Hub: h, Streams: s}
	rd, _ := tr.Download(context.Background(), target(false), proto.FilesJob{Op: proto.FilesGet, Path: "d"})
	_, err := io.ReadAll(rd)
	var ie *actions.InvalidError
	if !errors.As(err, &ie) || ie.Message != "d is a folder" {
		t.Errorf("err = %v, want the helper's refusal", err)
	}
}

func TestUploadSendsTheBodyThenTheEndFrame(t *testing.T) {
	s := NewStreams()
	var seen proto.FilesJob
	h := guardHelper{guards: true, fakeHelper: newFake(func(h *fakeHelper, j proto.Job) proto.JobResult {
		if j.Files.Op == proto.FilesStat {
			return proto.JobResult{ID: j.ID, OK: true, Files: &proto.FilesResult{Free: 100 << 30}}
		}
		seen = *j.Files
		return proto.JobResult{ID: j.ID, OK: true}
	})}
	tr := &Transport{Jobs: h, Starter: h, Hub: h, Streams: s}
	body := strings.NewReader("the whole file")
	if err := tr.Upload(context.Background(), target(false), "docs/a.txt", 14, body, false); err != nil {
		t.Fatal(err)
	}
	if seen.Op != proto.FilesPut || seen.Size != 14 || seen.Path != "docs/a.txt" {
		t.Errorf("job = %+v", seen)
	}
	var id uint32
	for k := range h.frames {
		id = k
	}
	if string(h.frames[id]) != "the whole file" || !h.ended[id] {
		t.Errorf("frames = %q, ended = %v", h.frames[id], h.ended[id])
	}
}

func TestUploadRefusalIsReturned(t *testing.T) {
	s := NewStreams()
	h := guardHelper{guards: true, fakeHelper: newFake(func(h *fakeHelper, j proto.Job) proto.JobResult {
		if j.Files.Op == proto.FilesStat {
			return proto.JobResult{ID: j.ID, OK: true, Files: &proto.FilesResult{Free: 100 << 30}}
		}
		return proto.JobResult{ID: j.ID, OK: false, Message: "the upload stopped after 4 of 14 bytes, so the file was not replaced"}
	})}
	tr := &Transport{Jobs: h, Starter: h, Hub: h, Streams: s}
	err := tr.Upload(context.Background(), target(false), "a.txt", 14, strings.NewReader("half"), false)
	var ie *actions.InvalidError
	if !errors.As(err, &ie) || !strings.Contains(ie.Message, "not replaced") {
		t.Errorf("err = %v, want the helper's refusal", err)
	}
}
