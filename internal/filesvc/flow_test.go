// Tests for downloads' flow control (#1078): the hub's read loop never
// waits on a person's browser, the helper gets credit as bytes are read,
// and an older helper (no window) still downloads everything.
package filesvc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

const frame = 64 << 10 // the helper's frame size

// keepsWindow is the helper's empty acknowledgement for stream id.
func keepsWindow(t *testing.T, id uint32) proto.Envelope {
	t.Helper()
	b, err := proto.Encode(proto.TypeTunnelAck, proto.TunnelAck{StreamID: id})
	if err != nil {
		t.Fatal(err)
	}
	env, err := proto.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// within fails the test when fn has not returned after d.
func within(t *testing.T, d time.Duration, what string, fn func()) {
	t.Helper()
	ok := make(chan struct{})
	go func() { fn(); close(ok) }()
	select {
	case <-ok:
	case <-time.After(d):
		t.Fatalf("%s waited (more than %s)", what, d)
	}
}

// sentOf returns the messages of type typ the control server sent.
func sentOf(h *fakeHelper, typ string) []proto.Envelope {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []proto.Envelope
	for _, e := range h.sent {
		if e.Type == typ {
			out = append(out, e)
		}
	}
	return out
}

func TestFrameNeverWaitsForANobodyReadingDownload(t *testing.T) {
	s := NewStreams()
	h := newFake(nil)
	srv := uuid.New()
	id := s.NextID()
	rd := s.Open(id, srv, h)
	defer func() { _ = rd.Close() }()
	s.Handle(context.Background(), srv, keepsWindow(t, id))
	// A whole window arrives and nobody reads: the read loop goes on.
	within(t, 2*time.Second, "Frame", func() {
		for range proto.FilesWindow / frame {
			s.Frame(srv, id, make([]byte, frame))
		}
	})
}

func TestReadingAcknowledgesTheBytes(t *testing.T) {
	s := NewStreams()
	h := newFake(nil)
	srv := uuid.New()
	id := s.NextID()
	rd := s.Open(id, srv, h)
	s.Handle(context.Background(), srv, keepsWindow(t, id))
	n := proto.FilesWindow / frame
	for range n {
		s.Frame(srv, id, make([]byte, frame))
	}
	s.Frame(srv, id, nil)
	got, err := io.ReadAll(rd)
	if err != nil || len(got) != n*frame {
		t.Fatalf("ReadAll = %d bytes, %v; want %d", len(got), err, n*frame)
	}
	acked := 0
	for _, e := range sentOf(h, proto.TypeTunnelAck) {
		var a proto.TunnelAck
		_ = json.Unmarshal(e.Body, &a)
		if a.StreamID != id {
			t.Errorf("ack for stream %d, want %d", a.StreamID, id)
		}
		acked += a.Bytes
	}
	if acked < n*frame-proto.FilesAckEvery {
		t.Errorf("acknowledged %d of %d bytes read", acked, n*frame)
	}
	_ = rd.Close()
	if c := sentOf(h, proto.TypeTunnelClose); len(c) != 0 {
		t.Errorf("a finished download told the helper to stop: %v", c)
	}
}

func TestAHelperPastTheWindowEndsOnlyItsDownload(t *testing.T) {
	s := NewStreams()
	h := newFake(nil)
	srv := uuid.New()
	id := s.NextID()
	rd := s.Open(id, srv, h)
	s.Handle(context.Background(), srv, keepsWindow(t, id))
	within(t, 2*time.Second, "Frame", func() {
		for range proto.FilesQueueMax/frame + 2 {
			s.Frame(srv, id, make([]byte, frame))
		}
	})
	_, err := io.ReadAll(rd)
	var ie *actions.InvalidError
	if !errors.As(err, &ie) {
		t.Errorf("err = %v, want the download stopped in words", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for len(sentOf(h, proto.TypeTunnelClose)) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if len(sentOf(h, proto.TypeTunnelClose)) != 1 {
		t.Error("the helper was not told to stop the download")
	}
}

func TestAnOlderHelperStillDownloadsEverything(t *testing.T) {
	s := NewStreams()
	h := newFake(nil)
	srv := uuid.New()
	id := s.NextID()
	rd := s.Open(id, srv, h)
	// No acknowledgement: a helper from before #1078 sends without a window.
	// Past the queue it waits for the reader, as before; nothing is lost.
	want := make([]byte, 0, proto.FilesQueueMax+4*frame)
	go func() {
		for i := range proto.FilesQueueMax/frame + 4 {
			p := bytes.Repeat([]byte{byte(i)}, frame)
			want = append(want, p...)
			s.Frame(srv, id, p)
		}
		s.Frame(srv, id, nil)
	}()
	got, err := io.ReadAll(rd)
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("ReadAll = %d bytes, %v; want %d intact", len(got), err, len(want))
	}
	if a := sentOf(h, proto.TypeTunnelAck); len(a) != 0 {
		t.Errorf("an older helper was sent %d acknowledgements", len(a))
	}
}

func TestAnotherServerCannotReachADownload(t *testing.T) {
	s := NewStreams()
	h := newFake(nil)
	srv, other := uuid.New(), uuid.New()
	id := s.NextID()
	rd := s.Open(id, srv, h)
	s.Frame(other, id, []byte("not yours"))
	s.Frame(other, id, nil)
	s.Handle(context.Background(), other, keepsWindow(t, id))
	s.Frame(srv, id, []byte("mine"))
	s.Frame(srv, id, nil)
	got, err := io.ReadAll(rd)
	if err != nil || string(got) != "mine" {
		t.Errorf("ReadAll = %q, %v; want only this server's bytes", got, err)
	}
}

func TestClosingADownloadEarlyStopsItOnTheHelper(t *testing.T) {
	s := NewStreams()
	h := newFake(nil)
	srv := uuid.New()
	id := s.NextID()
	rd := s.Open(id, srv, h)
	s.Frame(srv, id, []byte("part"))
	_ = rd.Close() // the person went away
	c := sentOf(h, proto.TypeTunnelClose)
	if len(c) != 1 {
		t.Fatalf("TunnelClose sent %d times, want 1", len(c))
	}
	var tc proto.TunnelClose
	_ = json.Unmarshal(c[0].Body, &tc)
	if tc.StreamID != id {
		t.Errorf("closed stream %d, want %d", tc.StreamID, id)
	}
	within(t, time.Second, "Frame after close", func() { s.Frame(srv, id, make([]byte, frame)) })
}

func TestDownloadAsksForTheWindow(t *testing.T) {
	s := NewStreams()
	var seen proto.FilesJob
	h := newFake(func(h *fakeHelper, j proto.Job) proto.JobResult {
		seen = *j.Files
		s.Frame(h.server, j.Stream, nil)
		return proto.JobResult{ID: j.ID, OK: true}
	})
	tr := &Transport{Jobs: h, Starter: h, Hub: h, Streams: s}
	rd, err := tr.Download(context.Background(), target(false), proto.FilesJob{Op: proto.FilesGet, Path: "a"})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(rd)
	if seen.Window != proto.FilesWindow {
		t.Errorf("job window = %d, want %d", seen.Window, proto.FilesWindow)
	}
}

// cancelJobs runs a download job the way the hub does: one frame, then it
// waits until the request's context ends and returns that.
type cancelJobs struct {
	*fakeHelper
	s *Streams
}

func (c cancelJobs) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	c.s.Frame(server, j.Stream, []byte("part"))
	<-ctx.Done()
	return proto.JobResult{}, ctx.Err()
}

// #1139: when the person's browser drops the download, the request's
// context ends and the job wait fails before the reader is closed. The
// helper must still be told to stop, or its Files container waits forever.
func TestACancelledDownloadStopsItOnTheHelper(t *testing.T) {
	s := NewStreams()
	h := newFake(nil)
	tr := &Transport{Jobs: cancelJobs{h, s}, Starter: h, Hub: h, Streams: s}
	ctx, cancel := context.WithCancel(context.Background())
	tg := target(false)
	h.mu.Lock()
	h.server = tg.Server
	h.mu.Unlock()
	rd, err := tr.Download(ctx, tg, proto.FilesJob{Op: proto.FilesGet, Path: "a"})
	if err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 4)
	if _, err := io.ReadFull(rd, buf); err != nil {
		t.Fatal(err)
	}
	cancel() // the browser went away
	// The job wait fails first (as it usually does): the reader sees why.
	if _, err := io.ReadAll(rd); err == nil {
		t.Fatal("a cancelled download read to a clean end")
	}
	_ = rd.Close()
	eventually := time.Now().Add(2 * time.Second)
	for len(sentOf(h, proto.TypeTunnelClose)) == 0 {
		if time.Now().After(eventually) {
			t.Fatal("the helper was never told to stop a cancelled download")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
