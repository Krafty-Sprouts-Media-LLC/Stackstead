// The sending side of an image copy keeps to the receiving helper's credit
// when the control server names a window (#1110), and stops when it is told
// the receiver went away.
package agent_test

import (
	"context"
	"crypto/rand"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// storeDriver is a builder whose images are a copyStore's; nothing else
// of it is used by an export.
type storeDriver struct {
	agent.BuilderDriver
	s *copyStore
}

func (d storeDriver) SaveImage(ctx context.Context, ref string) (io.ReadCloser, error) {
	return d.s.SaveImage(ctx, ref)
}

type exportRig struct {
	r    *agent.Reconciler
	mu   sync.Mutex
	sent int
	end  bool
}

func newExportRig(t *testing.T) (*exportRig, string) {
	t.Helper()
	src := newCopyStore()
	layer := make([]byte, 1<<20) // does not compress: about 1 MiB travels
	_, _ = rand.Read(layer)
	id, _ := src.add(t, string(layer))
	g := &exportRig{}
	g.r = &agent.Reconciler{Builder: &agent.Builder{Driver: storeDriver{s: src}, WorkDir: t.TempDir()}}
	g.r.SendFrame = func(_ uint32, p []byte) error {
		g.mu.Lock()
		defer g.mu.Unlock()
		if len(p) == 0 {
			g.end = true
		}
		g.sent += len(p)
		return nil
	}
	g.r.FilesFlow = agent.NewFilesFlow(func(proto.TunnelAck) error { return nil })
	return g, id
}

func (g *exportRig) bytes() (int, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.sent, g.end
}

func TestExport_KeepsToTheReceiversCredit(t *testing.T) {
	g, id := newExportRig(t)
	const out = proto.CopyStreamBase + 31
	const window = 128 << 10
	j := proto.Job{ID: "export", Kind: proto.JobImageExport, Stream: out, Copy: &proto.ImageCopy{Digest: id, Window: window}, Timeout: time.Minute}
	g.r.FilesFlow.Expect(out, window) // as the read loop does when the job arrives
	done := make(chan proto.JobResult, 1)
	go func() { done <- g.r.RunJob(context.Background(), j) }()

	// The window goes out (on a slow machine it takes a while), then no more.
	for end := time.Now().Add(5 * time.Second); time.Now().Before(end); {
		if n, _ := g.bytes(); n >= window {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	time.Sleep(200 * time.Millisecond)
	if n, _ := g.bytes(); n < window || n > window+64<<10 {
		t.Fatalf("sent %d bytes with nothing acknowledged, want at most the window %d and a frame", n, window)
	}
	select {
	case <-done:
		t.Fatal("the export finished without credit")
	default:
	}
	// Acknowledge what has arrived, as a receiver does, until the export ends.
	acked := 0
	for end := time.Now().Add(20 * time.Second); ; {
		select {
		case res := <-done:
			if !res.OK {
				t.Fatalf("export failed: %s", res.Message)
			}
		case <-time.After(10 * time.Millisecond):
			if time.Now().After(end) {
				t.Fatal("the export did not finish with credit")
			}
			if n, _ := g.bytes(); n > acked {
				g.r.FilesFlow.Acked(out, n-acked)
				acked = n
			}
			continue
		}
		break
	}
	if n, end := g.bytes(); n < 1<<20 || !end {
		t.Errorf("sent %d bytes, ended %v; want the whole image and its end", n, end)
	}
}

func TestExport_StopsWhenTheReceiverWentAway(t *testing.T) {
	g, id := newExportRig(t)
	const out = proto.CopyStreamBase + 32
	j := proto.Job{ID: "export", Kind: proto.JobImageExport, Stream: out, Copy: &proto.ImageCopy{Digest: id, Window: 64 << 10}, Timeout: time.Minute}
	g.r.FilesFlow.Expect(out, j.Copy.Window)
	done := make(chan proto.JobResult, 1)
	go func() { done <- g.r.RunJob(context.Background(), j) }()
	time.Sleep(200 * time.Millisecond)
	g.r.FilesFlow.Stop(out) // the control server passed on the receiver's close
	select {
	case res := <-done:
		if res.OK {
			t.Error("a stopped export reported success")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("a stopped export kept waiting for credit")
	}
}
