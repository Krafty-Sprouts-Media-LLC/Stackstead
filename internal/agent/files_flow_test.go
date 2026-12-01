// Tests for Files downloads keeping to the control server's window (#1078):
// the helper sends at most a window unacknowledged, says it keeps to it, and
// stops when the control server closes the download.
package agent

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// flowRig is a Reconciler whose frames and acknowledgements are recorded.
type flowRig struct {
	r      *Reconciler
	mu     sync.Mutex
	frames int
	bytes  int
	ended  bool
	acks   []proto.TunnelAck
}

func newFlowRig(t *testing.T, dir string) *flowRig {
	t.Helper()
	g := &flowRig{}
	g.r = &Reconciler{Driver: &volumeRunner{dir: dir}, Streams: NewStreams()}
	g.r.SendFrame = func(_ uint32, p []byte) error {
		g.mu.Lock()
		defer g.mu.Unlock()
		if len(p) == 0 {
			g.ended = true
		} else {
			g.frames++
			g.bytes += len(p)
		}
		return nil
	}
	g.r.FilesFlow = NewFilesFlow(func(a proto.TunnelAck) error {
		g.mu.Lock()
		defer g.mu.Unlock()
		g.acks = append(g.acks, a)
		return nil
	})
	return g
}

func (g *flowRig) sent() (frames, n int, ended bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.frames, g.bytes, g.ended
}

func bigFile(t *testing.T, dir string, n int) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "big.bin"), bytes.Repeat([]byte{7}, n), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestDownloadKeepsToTheWindow(t *testing.T) {
	dir := t.TempDir()
	bigFile(t, dir, 10*frameSize)
	g := newFlowRig(t, dir)
	const id = proto.FilesStreamBase + 21
	j := fileJob(id, proto.FilesGet, "big.bin")
	j.Files.Window = 3 * frameSize
	g.r.FilesFlow.Expect(id, j.Files.Window) // as the read loop does
	done := make(chan proto.JobResult, 1)
	go func() { done <- g.r.files(context.Background(), j) }()

	time.Sleep(200 * time.Millisecond)
	// At most a window plus one frame goes out unacknowledged.
	if _, n, _ := g.sent(); n < 2*frameSize || n > 4*frameSize {
		t.Fatalf("sent %d bytes with nothing acknowledged, want about the window's %d", n, 3*frameSize)
	}
	g.mu.Lock()
	if len(g.acks) != 1 || g.acks[0].StreamID != id || g.acks[0].Bytes != 0 {
		t.Errorf("acks = %+v, want one empty ack saying it keeps to the window", g.acks)
	}
	g.mu.Unlock()
	select {
	case <-done:
		t.Fatal("the download finished without credit")
	default:
	}
	// Credit as the control server reads: the rest follows.
	for range 10 {
		g.r.FilesFlow.Acked(id, 3*frameSize)
		time.Sleep(20 * time.Millisecond)
	}
	select {
	case res := <-done:
		if !res.OK {
			t.Fatalf("download failed: %s", res.Message)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the download did not finish with credit")
	}
	if f, n, ended := g.sent(); n != 10*frameSize || !ended {
		t.Errorf("sent %d frames, %d bytes, ended %v; want the whole file and the end", f, n, ended)
	}
}

func TestDownloadStopsWhenTheControlServerClosesIt(t *testing.T) {
	dir := t.TempDir()
	bigFile(t, dir, 10*frameSize)
	g := newFlowRig(t, dir)
	const id = proto.FilesStreamBase + 22
	j := fileJob(id, proto.FilesGet, "big.bin")
	j.Files.Window = frameSize
	g.r.FilesFlow.Expect(id, j.Files.Window)
	done := make(chan proto.JobResult, 1)
	go func() { done <- g.r.files(context.Background(), j) }()
	time.Sleep(100 * time.Millisecond)
	g.r.FilesFlow.Stop(id) // the person went away
	select {
	case res := <-done:
		if res.OK {
			t.Error("a stopped download reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a closed download kept waiting for credit")
	}
}

func TestDownloadClosedBeforeItStartsDoesNotRun(t *testing.T) {
	dir := t.TempDir()
	bigFile(t, dir, 10*frameSize)
	g := newFlowRig(t, dir)
	const id = proto.FilesStreamBase + 23
	j := fileJob(id, proto.FilesGet, "big.bin")
	j.Files.Window = frameSize
	g.r.FilesFlow.Expect(id, j.Files.Window)
	g.r.FilesFlow.Stop(id) // closed while the job was on its way
	done := make(chan proto.JobResult, 1)
	go func() { done <- g.r.files(context.Background(), j) }()
	select {
	case res := <-done:
		if res.OK {
			t.Error("a download closed before it started reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a download closed before it started kept waiting")
	}
}

func TestDownloadWithoutAWindowSendsAsBefore(t *testing.T) {
	dir := t.TempDir()
	bigFile(t, dir, 10*frameSize)
	g := newFlowRig(t, dir)
	const id = proto.FilesStreamBase + 24
	j := fileJob(id, proto.FilesGet, "big.bin") // an older control server: no window
	g.r.FilesFlow.Expect(id, j.Files.Window)
	res := g.r.files(context.Background(), j)
	if !res.OK {
		t.Fatalf("download failed: %s", res.Message)
	}
	if _, n, ended := g.sent(); n != 10*frameSize || !ended {
		t.Errorf("sent %d bytes, ended %v; want the whole file", n, ended)
	}
	if len(g.acks) != 0 {
		t.Errorf("acks = %+v: an older control server does not expect any", g.acks)
	}
	g.r.FilesFlow.mu.Lock()
	left := len(g.r.FilesFlow.dls)
	g.r.FilesFlow.mu.Unlock()
	if left != 0 {
		t.Errorf("%d downloads left registered", left)
	}
}

// #1139: a Files job ends at its own time limit (plus filesGrace), even when
// the control server's word to stop never arrives.
func TestDownloadEndsAtItsTimeLimit(t *testing.T) {
	old := filesGrace
	filesGrace = 0
	defer func() { filesGrace = old }()
	dir := t.TempDir()
	bigFile(t, dir, 10*frameSize)
	g := newFlowRig(t, dir)
	const id = proto.FilesStreamBase + 25
	j := fileJob(id, proto.FilesGet, "big.bin")
	j.Kind, j.Timeout = proto.JobFiles, 300*time.Millisecond
	j.Files.Window = frameSize
	g.r.FilesFlow.Expect(id, j.Files.Window)
	done := make(chan proto.JobResult, 1)
	go func() { done <- g.r.RunJob(context.Background(), j) }() // no credit, no stop
	select {
	case res := <-done:
		if res.OK {
			t.Error("a download cut off by its time limit reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a download with no credit waited past its time limit")
	}
}

// #1173: a copy job sent to a helper that cannot build leaves no window
// behind in FilesFlow; each such job used to leave one entry for good.
func TestExport_NoBuilderForgetsItsWindow(t *testing.T) {
	r := &Reconciler{FilesFlow: NewFilesFlow(func(proto.TunnelAck) error { return nil })}
	const id = proto.CopyStreamBase + 77
	r.FilesFlow.Expect(id, 64<<10)
	res := r.exportImage(context.Background(), proto.Job{ID: "export", Kind: proto.JobImageExport, Stream: id, Copy: &proto.ImageCopy{Window: 64 << 10}})
	if res.OK {
		t.Fatalf("export without a builder = %+v", res)
	}
	r.FilesFlow.mu.Lock()
	defer r.FilesFlow.mu.Unlock()
	if _, left := r.FilesFlow.dls[id]; left {
		t.Fatal("the export's window was left in FilesFlow")
	}
}
