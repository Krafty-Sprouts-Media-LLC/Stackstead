// A slow or stuck upload must not stall the helper's connection (#1110):
// the control server keeps to a window, the helper queues what arrives and
// acknowledges it as the Files container reads, so everything else on the
// connection (another upload, a deploy step) goes on as usual.
package agent_test

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/filesvc"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// filesDocker is a fake Docker whose Files container takes uploads: "stuck"
// never reads, "slow" reads at a trickle, anything else reads at once.
type filesDocker struct {
	*fakeDocker
	mu  sync.Mutex
	got map[string][]byte
}

func (f *filesDocker) RunOnce(ctx context.Context, o docker.OneShot, stdin io.Reader, stdout io.Writer) (string, error) {
	if len(o.Cmd) >= 3 && o.Cmd[1] == proto.FilesStat {
		// The check before an upload: a new name, and room enough.
		return "", json.NewEncoder(stdout).Encode(proto.FilesResult{Free: 100 << 30})
	}
	if len(o.Cmd) < 3 || o.Cmd[1] != proto.FilesPut {
		return "", nil
	}
	path := o.Cmd[2]
	var buf bytes.Buffer
	switch path {
	case "stuck":
		<-ctx.Done()
		return "", ctx.Err()
	case "slow":
		// A slow disk: 32 KiB every 10 ms, about 3 MB/s.
		chunk := make([]byte, 32<<10)
		for {
			n, err := stdin.Read(chunk)
			buf.Write(chunk[:n])
			if err != nil {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	default:
		_, _ = io.Copy(&buf, stdin)
	}
	f.mu.Lock()
	f.got[path] = buf.Bytes()
	f.mu.Unlock()
	return "", nil
}

func (f *filesDocker) HasImage(context.Context, string) bool { return true }

func (f *filesDocker) wrote(path string) []byte {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.got[path]
}

// hubJobs starts jobs on helpers through the test's hub, as the deploy
// engine does, and waits for their answers.
type hubJobs struct{ b *brain }

func (h hubJobs) StartJob(ctx context.Context, server uuid.UUID, j proto.Job) (func() (proto.JobResult, error), error) {
	if err := h.b.hub.Send(ctx, server, proto.TypeJob, j); err != nil {
		return nil, err
	}
	return func() (proto.JobResult, error) {
		for {
			if r, ok := h.b.jobResult(j.ID); ok {
				return r, nil
			}
			select {
			case <-ctx.Done():
				return proto.JobResult{}, ctx.Err()
			case <-time.After(10 * time.Millisecond):
			}
		}
	}, nil
}

// RunJob is StartJob and its wait, for the check before an upload.
func (h hubJobs) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	wait, err := h.StartJob(ctx, server, j)
	if err != nil {
		return proto.JobResult{}, err
	}
	return wait()
}

func (b *brain) jobResult(id string) (proto.JobResult, bool) {
	for _, raw := range b.received(proto.TypeJobResult) {
		var r proto.JobResult
		if json.Unmarshal(raw, &r) == nil && r.ID == id {
			return r, true
		}
	}
	return proto.JobResult{}, false
}

// runFilesHelper joins a helper whose Docker takes uploads and runs it.
func runFilesHelper(t *testing.T, b *brain) (uuid.UUID, *filesDocker, *filesvc.Transport) {
	t.Helper()
	dir := t.TempDir()
	if err := agent.Join(context.Background(), joinOpts(b, dir)); err != nil {
		t.Fatal(err)
	}
	st, _ := agent.LoadState(dir)
	id := uuid.MustParse(st.ServerID)
	f := &filesDocker{fakeDocker: newFakeDocker(), got: map[string][]byte{}}
	rec, err := agent.NewReconciler(f, dir)
	if err != nil {
		t.Fatal(err)
	}
	rec.LogRoot = t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- agent.Run(ctx, agent.RunOptions{StateDir: dir, Collector: &fakeCollector{}, Backoff: fastBackoff, Reconciler: rec, DockerVersion: "29.9.3"})
	}()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Logf("run ended with: %v", err)
		}
	})
	waitFor(t, "connected", 3*time.Second, func() bool { return b.hub.Connected(id) })
	tr := &filesvc.Transport{Jobs: hubJobs{b}, Starter: hubJobs{b}, Hub: b.hub, Streams: filesvc.NewStreams()}
	b.mu.Lock()
	b.also = tr.Streams.Handle
	b.mu.Unlock()
	return id, f, tr
}

// deployStep sends a deploy step (pulling an image) and reports how long
// its answer took.
func deployStep(t *testing.T, b *brain, server uuid.UUID, id string) time.Duration {
	t.Helper()
	start := time.Now()
	j := proto.Job{ID: id, Kind: proto.JobPull, Service: svc("aaaaaaaa-0000", "web:v1", 1), Timeout: time.Minute}
	if err := b.hub.Send(context.Background(), server, proto.TypeJob, j); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the deploy step's answer", 10*time.Second, func() bool { _, ok := b.jobResult(id); return ok })
	return time.Since(start)
}

func TestRun_AnUploadNobodyReadsDoesNotHoldUpTheConnection(t *testing.T) {
	b := newBrain(t)
	id, f, tr := runFilesHelper(t, b)
	target := filesvc.Target{Server: id, Volume: "data"}

	// An upload whose container never reads: 16 MiB, four windows.
	stuck := bytes.Repeat([]byte{1}, 16<<20)
	uctx, stop := context.WithCancel(context.Background())
	defer stop()
	go func() { _ = tr.Upload(uctx, target, "stuck", int64(len(stuck)), bytes.NewReader(stuck), false) }()
	time.Sleep(500 * time.Millisecond)

	// Another upload still goes through, whole.
	small := bytes.Repeat([]byte{2}, 256<<10)
	sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := tr.Upload(sctx, target, "small", int64(len(small)), bytes.NewReader(small), false); err != nil {
		t.Fatalf("a second upload behind a stuck one: %v", err)
	}
	if got := f.wrote("small"); !bytes.Equal(got, small) {
		t.Fatalf("the second upload wrote %d bytes, want %d", len(got), len(small))
	}
	// And so does a deploy step.
	if took := deployStep(t, b, id, "after-stuck"); took > 2*time.Second {
		t.Errorf("a deploy step behind a stuck upload took %s", took)
	}
}

func TestRun_ASlowUploadLetsADeployStepThroughOnTime(t *testing.T) {
	b := newBrain(t)
	id, f, tr := runFilesHelper(t, b)
	target := filesvc.Target{Server: id, Volume: "data"}

	// 12 MiB into a container that takes about 3 MB/s: four seconds or so.
	big := make([]byte, 12<<20)
	for i := range big {
		big[i] = byte(i * 7)
	}
	errc := make(chan error, 1)
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		errc <- tr.Upload(ctx, target, "slow", int64(len(big)), bytes.NewReader(big), false)
	}()
	time.Sleep(500 * time.Millisecond)

	took := deployStep(t, b, id, "during-slow")
	t.Logf("deploy step took %s", took)
	if took > time.Second {
		t.Errorf("a deploy step during a slow upload took %s, want under a second", took)
	}
	select {
	case err := <-errc:
		if err != nil {
			t.Fatalf("the slow upload: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("the slow upload did not finish")
	}
	if got := f.wrote("slow"); !bytes.Equal(got, big) {
		t.Fatalf("the slow upload wrote %d bytes, want exactly the %d sent", len(got), len(big))
	}
}

// A job can carry a 1 MiB text file as base64, and uploads arrive in 64 KiB
// frames: both are over the WebSocket library's 32 KiB default, which ended
// the helper's whole connection on the first of them.
func TestRun_ALargeMessageKeepsTheConnection(t *testing.T) {
	b := newBrain(t)
	id, _, _ := runFilesHelper(t, b)
	j := proto.Job{ID: "write-1mib", Kind: proto.JobFiles, Timeout: time.Minute,
		Files: &proto.FilesJob{Volume: "data", Op: proto.FilesWrite, Path: "big.txt", Content: bytes.Repeat([]byte("x"), proto.FilesMaxText)}}
	if err := b.hub.Send(context.Background(), id, proto.TypeJob, j); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "the large job's answer", 5*time.Second, func() bool { _, ok := b.jobResult(j.ID); return ok })
	b.mu.Lock()
	conns := len(b.live)
	b.mu.Unlock()
	if conns != 1 {
		t.Errorf("the helper connected %d times: the large message dropped its connection", conns)
	}
}
