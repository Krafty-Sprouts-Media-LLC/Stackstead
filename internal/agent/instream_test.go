// Streams sent to this helper (#1110): an upload's bytes or an image copy's
// arrive on the connection's read loop, which must never wait for the
// stream's reader. With a window the bytes are queued and acknowledged as
// they are read; a reader that never reads holds up only its own stream.
package agent_test

import (
	"bytes"
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// inRig is a helper's incoming streams, with what they told the control server.
type inRig struct {
	s    *agent.Streams
	mu   sync.Mutex
	acks map[uint32]int
	gone []proto.TunnelClose
}

func newInRig() *inRig {
	g := &inRig{s: agent.NewStreams(), acks: map[uint32]int{}}
	g.s.Ack = func(a proto.TunnelAck) error {
		g.mu.Lock()
		g.acks[a.StreamID] += a.Bytes
		g.mu.Unlock()
		return nil
	}
	g.s.Gone = func(c proto.TunnelClose) error {
		g.mu.Lock()
		g.gone = append(g.gone, c)
		g.mu.Unlock()
		return nil
	}
	return g
}

func (g *inRig) acked(id uint32) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.acks[id]
}

func (g *inRig) closed() []proto.TunnelClose {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]proto.TunnelClose(nil), g.gone...)
}

// quick fails the test when fn takes longer than d: the read loop's calls
// must never wait.
func quick(t *testing.T, d time.Duration, what string, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { fn(); close(done) }()
	select {
	case <-done:
	case <-time.After(d):
		t.Fatalf("%s waited (more than %s): the connection's read loop would be held up", what, d)
	}
}

const inFrame = 64 << 10

func TestInStream_AReaderThatNeverReadsHoldsUpOnlyItsOwnStream(t *testing.T) {
	g := newInRig()
	const stuck, other = proto.FilesStreamBase + 1, proto.FilesStreamBase + 2
	const window = 1 << 20
	g.s.Prepare(stuck, window)
	g.s.Prepare(other, window)
	rs := g.s.Take(stuck) // its reader never reads
	defer func() { _ = rs.Close() }()

	// A whole window for the stuck stream goes in without waiting.
	quick(t, time.Second, "frames for a stream nobody reads", func() {
		for range window / inFrame {
			g.s.Frame(stuck, bytes.Repeat([]byte{1}, inFrame))
		}
	})
	// The other stream still flows, to its end.
	want := bytes.Repeat([]byte{2}, 5*inFrame) // over a quarter window, so some is acknowledged
	quick(t, time.Second, "frames for another stream", func() {
		for i := 0; i < len(want); i += inFrame {
			g.s.Frame(other, want[i:i+inFrame])
		}
		g.s.Frame(other, nil)
	})
	ro := g.s.Take(other)
	got, err := io.ReadAll(ro)
	_ = ro.Close()
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("the other stream read %d bytes, %v; want %d", len(got), err, len(want))
	}
	if n := g.acked(stuck); n != 0 {
		t.Errorf("the stuck stream acknowledged %d bytes it never read", n)
	}
	if n := g.acked(other); n == 0 {
		t.Error("the other stream acknowledged nothing it read, so its sender would stop")
	}
}

func TestInStream_AcknowledgesWhatItsReaderTakes(t *testing.T) {
	g := newInRig()
	const id = proto.CopyStreamBase + 5
	const window = 4 * inFrame
	g.s.Prepare(id, window)
	r := g.s.Take(id)
	defer func() { _ = r.Close() }()
	for range 4 {
		g.s.Frame(id, bytes.Repeat([]byte{3}, inFrame))
	}
	if n := g.acked(id); n != 0 {
		t.Fatalf("acknowledged %d bytes before anything was read", n)
	}
	buf := make([]byte, inFrame)
	for range 2 {
		if _, err := io.ReadFull(r, buf); err != nil {
			t.Fatal(err)
		}
	}
	// Acknowledged every quarter window: the sender may send this much more.
	if n := g.acked(id); n < 1*inFrame || n > 2*inFrame {
		t.Errorf("acknowledged %d bytes after reading %d", n, 2*inFrame)
	}
}

func TestInStream_ASenderPastTheWindowEndsOnlyItsStream(t *testing.T) {
	g := newInRig()
	const id, other = proto.FilesStreamBase + 7, proto.FilesStreamBase + 8
	const window = 2 * inFrame
	g.s.Prepare(id, window)
	g.s.Prepare(other, window)
	r := g.s.Take(id)
	defer func() { _ = r.Close() }()
	quick(t, time.Second, "a sender that ignores the window", func() {
		for range proto.InQueueMax(window)/inFrame + 2 {
			g.s.Frame(id, bytes.Repeat([]byte{4}, inFrame))
		}
	})
	if _, err := io.ReadAll(r); err == nil {
		t.Error("a stream sent past its window read to a clean end")
	}
	// The word goes out on its own, so a frame never waits for it.
	for end := time.Now().Add(5 * time.Second); len(g.closed()) == 0 && time.Now().Before(end); {
		time.Sleep(time.Millisecond)
	}
	if c := g.closed(); len(c) != 1 || c[0].StreamID != id {
		t.Errorf("closes = %+v, want the one stream told to stop", c)
	}
	// The other stream is untouched.
	g.s.Frame(other, []byte("ok"))
	g.s.Frame(other, nil)
	ro := g.s.Take(other)
	if got, err := io.ReadAll(ro); err != nil || string(got) != "ok" {
		t.Errorf("the other stream read %q, %v", got, err)
	}
	_ = ro.Close()
}

func TestInStream_EndArrivingBeforeTheReaderStartsKeepsEverything(t *testing.T) {
	g := newInRig()
	const id = proto.FilesStreamBase + 9
	g.s.Prepare(id, proto.InWindow)
	g.s.Frame(id, []byte("all of it"))
	g.s.Frame(id, nil) // the job's goroutine has not taken the stream yet
	r := g.s.Take(id)
	if r == nil {
		t.Fatal("a stream that ended before its reader started was lost")
	}
	defer func() { _ = r.Close() }()
	if got, err := io.ReadAll(r); err != nil || string(got) != "all of it" {
		t.Errorf("read %q, %v", got, err)
	}
}

func TestInStream_AReaderThatStopsEarlyTellsTheSender(t *testing.T) {
	g := newInRig()
	const id = proto.CopyStreamBase + 11
	g.s.Prepare(id, proto.InWindow)
	r := g.s.Take(id)
	g.s.Frame(id, []byte("part"))
	_ = r.Close() // the import failed half way
	if c := g.closed(); len(c) != 1 || c[0].StreamID != id {
		t.Fatalf("closes = %+v, want the sender told to stop", c)
	}
	quick(t, time.Second, "frames after the reader left", func() { g.s.Frame(id, []byte("more")) })
}

func TestInStream_ACleanEndDoesNotTellTheSenderToStop(t *testing.T) {
	g := newInRig()
	const id = proto.FilesStreamBase + 12
	g.s.Prepare(id, proto.InWindow)
	g.s.Frame(id, []byte("x"))
	g.s.Frame(id, nil)
	r := g.s.Take(id)
	_, _ = io.ReadAll(r)
	_ = r.Close()
	if c := g.closed(); len(c) != 0 {
		t.Errorf("closes = %+v after a clean end", c)
	}
}

func TestInStream_ControlServerClosingTheStreamEndsItsReader(t *testing.T) {
	g := newInRig()
	const id = proto.CopyStreamBase + 13
	g.s.Prepare(id, proto.InWindow)
	r := g.s.Take(id)
	defer func() { _ = r.Close() }()
	done := make(chan error, 1)
	go func() { _, err := io.ReadAll(r); done <- err }()
	g.s.Fail(id, "the sending server stopped")
	select {
	case err := <-done:
		if err == nil {
			t.Error("a stream the control server closed read to a clean end")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("a closed stream kept its reader waiting")
	}
}

// An older control server asks for no window: the stream works as before.
func TestInStream_WithoutAWindowWorksAsBefore(t *testing.T) {
	g := newInRig()
	const id = proto.FilesStreamBase + 14
	g.s.Prepare(id, 0)
	r := g.s.Take(id)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	got := make(chan []byte, 1)
	go func() { b, _ := io.ReadAll(r); got <- b }()
	g.s.Frame(id, []byte("abc"))
	g.s.Frame(id, nil)
	select {
	case b := <-got:
		if string(b) != "abc" {
			t.Errorf("read %q", b)
		}
	case <-ctx.Done():
		t.Fatal("no bytes")
	}
	if n := g.acked(id); n != 0 {
		t.Errorf("acknowledged %d bytes to a control server that asked for none", n)
	}
}

// The connection the streams came on ended: a reader waiting for bytes is
// told, not left waiting for its job's time limit.
func TestInStream_AConnectionThatEndedEndsItsStreams(t *testing.T) {
	g := newInRig()
	const windowed, piped = proto.CopyStreamBase + 15, proto.FilesStreamBase + 16
	g.s.Prepare(windowed, proto.InWindow)
	g.s.Prepare(piped, 0)
	for _, id := range []uint32{windowed, piped} {
		r := g.s.Take(id)
		done := make(chan error, 1)
		go func() { _, err := io.ReadAll(r); done <- err }()
		if id == piped {
			g.s.EndAll("the connection to the control server ended")
		}
		defer func() {
			select {
			case err := <-done:
				if err == nil {
					t.Errorf("stream %d read to a clean end", id)
				}
			case <-time.After(2 * time.Second):
				t.Errorf("stream %d kept its reader waiting after the connection ended", id)
			}
		}()
	}
}
