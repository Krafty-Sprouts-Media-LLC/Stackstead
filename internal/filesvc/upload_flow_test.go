// Tests for uploads' flow control (#1110): a helper that takes windowed
// streams gets at most a window it has not acknowledged, so a slow disk
// slows only its own upload; an older helper gets the bytes as before.
package filesvc

import (
	"bytes"
	"context"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// windowHelper is a fake helper that says, in its hello, whether it takes
// windowed streams.
type windowHelper struct {
	*fakeHelper
	takes bool
}

func (w windowHelper) Hello(uuid.UUID) (proto.Hello, bool) {
	if !w.takes {
		return proto.Hello{Caps: &proto.HelperCaps{FilesGuard: true}}, true
	}
	return proto.Hello{Caps: &proto.HelperCaps{InWindow: true, FilesGuard: true}}, true
}

func (w windowHelper) uploaded(id uint32) int {
	w.mu.Lock()
	defer w.mu.Unlock()
	return len(w.frames[id])
}

func envelope(t *testing.T, typ string, body any) proto.Envelope {
	t.Helper()
	b, err := proto.Encode(typ, body)
	if err != nil {
		t.Fatal(err)
	}
	env, err := proto.Decode(b)
	if err != nil {
		t.Fatal(err)
	}
	return env
}

// uploadRig starts an upload of size bytes and returns its stream and job.
func uploadRig(t *testing.T, takes bool, size int) (windowHelper, *Streams, Target, chan proto.Job, chan error) {
	t.Helper()
	s := NewStreams()
	jobs := make(chan proto.Job, 1)
	h := windowHelper{fakeHelper: newFake(func(_ *fakeHelper, j proto.Job) proto.JobResult {
		if j.Files.Op == proto.FilesStat { // the check before the bytes: a new name, room enough
			return proto.JobResult{ID: j.ID, OK: true, Files: &proto.FilesResult{Free: 100 << 30}}
		}
		jobs <- j
		return proto.JobResult{ID: j.ID, OK: true}
	}), takes: takes}
	tr := &Transport{Jobs: h, Starter: h, Hub: h, Streams: s}
	tg := target(false)
	done := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		done <- tr.Upload(ctx, tg, "big.bin", int64(size), bytes.NewReader(make([]byte, size)), false)
	}()
	return h, s, tg, jobs, done
}

func TestUploadKeepsToTheHelpersWindow(t *testing.T) {
	size := 3 * proto.InWindow
	h, s, tg, jobs, done := uploadRig(t, true, size)
	j := <-jobs
	if j.Files.Window != proto.InWindow {
		t.Fatalf("job window = %d, want %d", j.Files.Window, proto.InWindow)
	}
	// A whole window goes out (on a slow machine it takes a while), then no
	// more: at most a window plus one frame unacknowledged.
	for end := time.Now().Add(5 * time.Second); h.uploaded(j.Stream) < proto.InWindow-frame && time.Now().Before(end); {
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if n := h.uploaded(j.Stream); n < proto.InWindow-frame || n > proto.InWindow+frame {
		t.Fatalf("sent %d bytes with nothing acknowledged, want about the window's %d", n, proto.InWindow)
	}
	// Another server's acknowledgement gives no credit.
	s.Handle(context.Background(), uuid.New(), envelope(t, proto.TypeTunnelAck, proto.TunnelAck{StreamID: j.Stream, Bytes: size}))
	time.Sleep(100 * time.Millisecond)
	if n := h.uploaded(j.Stream); n > proto.InWindow+frame {
		t.Fatalf("another server's acknowledgement let %d bytes out", n)
	}
	// The helper's acknowledgements let the rest follow. Like a real helper,
	// it acknowledges what has arrived (on a slow machine, a little at a time).
	acked := 0
	for end := time.Now().Add(20 * time.Second); ; {
		select {
		case err := <-done:
			if err != nil {
				t.Fatal(err)
			}
		case <-time.After(10 * time.Millisecond):
			if time.Now().After(end) {
				t.Fatalf("the upload did not finish with credit: %d of %d bytes sent", h.uploaded(j.Stream), size)
			}
			if n := h.uploaded(j.Stream); n > acked {
				s.Handle(context.Background(), tg.Server, envelope(t, proto.TypeTunnelAck, proto.TunnelAck{StreamID: j.Stream, Bytes: n - acked}))
				acked = n
			}
			continue
		}
		break
	}
	if n := h.uploaded(j.Stream); n != size {
		t.Errorf("uploaded %d bytes, want %d", n, size)
	}
}

func TestUploadStopsWhenTheHelperClosesIt(t *testing.T) {
	_, s, tg, jobs, done := uploadRig(t, true, 3*proto.InWindow)
	j := <-jobs
	time.Sleep(100 * time.Millisecond)
	s.Handle(context.Background(), tg.Server, envelope(t, proto.TypeTunnelClose, proto.TunnelClose{StreamID: j.Stream, Reason: "the stream's reader stopped"}))
	select {
	case err := <-done:
		t.Logf("the closed upload ended with: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("an upload the helper closed kept waiting for credit")
	}
}

func TestUploadToAnOlderHelperSendsAsBefore(t *testing.T) {
	size := 2 * proto.InWindow
	h, _, _, jobs, done := uploadRig(t, false, size)
	j := <-jobs
	if j.Files.Window != 0 {
		t.Errorf("job window = %d for a helper that takes none", j.Files.Window)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("an upload to an older helper waited for acknowledgements it never gets")
	}
	if n := h.uploaded(j.Stream); n != size {
		t.Errorf("uploaded %d bytes, want %d", n, size)
	}
}
