// Streamed Files transfers on the control server (issue #815): a download's
// bytes arrive from a helper as binary frames and are handed to the person's
// response as they come; an upload's bytes go the other way, to the helper,
// as frames after the job that prepares the stream. Nothing opens on a server,
// and nothing is held whole in memory.
package filesvc

import (
	"context"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// StreamTimeout bounds one transfer. A large file takes time; this only stops
// a stuck one from holding a request forever.
const StreamTimeout = time.Hour

// Streams carries the frames of Files transfers, one pipe per stream id. The
// helper's answer ends a stream: Finish when it ended cleanly, Fail when the
// job failed.
type Streams struct {
	mu   sync.Mutex
	open map[uint32]*sink
	next atomic.Uint32
}

type sink struct {
	r *io.PipeReader
	w *io.PipeWriter
}

// NewStreams returns no open streams.
func NewStreams() *Streams { return &Streams{open: map[uint32]*sink{}} }

// NextID is a stream id no other transfer uses (proto.FilesStreamBase up).
func (s *Streams) NextID() uint32 {
	return proto.FilesStreamBase + s.next.Add(1)%(1<<30)
}

// Open readies a stream before its job is sent, so its first frame has a
// reader. The caller must Close it when done with it.
func (s *Streams) Open(id uint32) io.ReadCloser {
	r, w := io.Pipe()
	s.mu.Lock()
	s.open[id] = &sink{r: r, w: w}
	s.mu.Unlock()
	return r
}

// Frame takes bytes a helper sent for a stream (from the Hub's OnFrame). An
// empty frame ends the stream cleanly. It waits while the reader catches up.
func (s *Streams) Frame(id uint32, p []byte) {
	s.mu.Lock()
	k := s.open[id]
	s.mu.Unlock()
	if k == nil {
		return // a stream nobody reads any more
	}
	if len(p) == 0 {
		s.Finish(id)
		return
	}
	_, _ = k.w.Write(p) // a closed reader makes this fail; the transfer is over
}

// Finish ends a stream cleanly: its reader sees io.EOF.
func (s *Streams) Finish(id uint32) {
	s.mu.Lock()
	k := s.open[id]
	s.mu.Unlock()
	if k != nil {
		_ = k.w.Close()
	}
}

// Fail ends a stream with err: its reader sees err.
func (s *Streams) Fail(id uint32, err error) {
	s.mu.Lock()
	k := s.open[id]
	s.mu.Unlock()
	if k != nil {
		_ = k.w.CloseWithError(err)
	}
}

// Close forgets a stream and releases its reader.
func (s *Streams) Close(id uint32) {
	s.mu.Lock()
	k := s.open[id]
	delete(s.open, id)
	s.mu.Unlock()
	if k != nil {
		_ = k.r.Close()
	}
}

// Transport is what a transfer needs: jobs on helpers, frames to them, and
// the streams it reads.
type Transport struct {
	Jobs    Jobs
	Starter Starter
	Hub     FrameSender
	Streams *Streams
}

// Starter sends a job and returns a function that waits for its answer.
type Starter interface {
	StartJob(ctx context.Context, server uuid.UUID, j proto.Job) (wait func() (proto.JobResult, error), err error)
}

// FrameSender sends binary frames to a helper.
type FrameSender interface {
	SendFrame(ctx context.Context, server uuid.UUID, streamID uint32, p []byte) error
}

// Download starts a file (or a folder as .tar.gz) coming from the helper and
// gives its bytes as they arrive. The first Read says whether it worked: a
// refusal (the file is a folder, the server is off) comes back as that
// Read's error before any byte, so the caller can still answer with it.
func (tr *Transport) Download(ctx context.Context, t Target, job proto.FilesJob) (io.ReadCloser, error) {
	id := tr.Streams.NextID()
	rd := tr.Streams.Open(id)
	job.Volume, job.User, job.ReadOnly = t.Volume, t.User, t.ReadOnly
	go func() {
		jctx, cancel := context.WithTimeout(ctx, StreamTimeout)
		defer cancel()
		res, err := tr.Jobs.RunJob(jctx, t.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobFiles, Timeout: StreamTimeout, Stream: id, Files: &job}, nil)
		switch {
		case err != nil:
			tr.Streams.Fail(id, ErrOffline)
		case !res.OK:
			msg := res.Message
			if msg == "" {
				msg = "The download could not finish."
			}
			tr.Streams.Fail(id, actions.Invalid(msg))
		default:
			tr.Streams.Finish(id)
		}
	}()
	return rd, nil
}

// Upload sends body to the helper as the file job's Path, exactly size bytes.
// The helper replaces the file only when all of them arrived; a body that
// stops early leaves the file as it was and the answer says so.
func (tr *Transport) Upload(ctx context.Context, t Target, path string, size int64, body io.Reader) error {
	id := tr.Streams.NextID()
	job := proto.FilesJob{Volume: t.Volume, User: t.User, ReadOnly: t.ReadOnly, Op: proto.FilesPut, Path: path, Size: size}
	wait, err := tr.Starter.StartJob(ctx, t.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobFiles, Timeout: StreamTimeout, Stream: id, Files: &job})
	if err != nil {
		return ErrOffline
	}
	done := make(chan struct{})
	var res proto.JobResult
	var werr error
	go func() {
		res, werr = wait()
		close(done)
	}()
	buf := make([]byte, 64<<10)
	for {
		select {
		case <-done:
			// The helper answered first (it refused, or it had what it needed).
			return uploadResult(res, werr)
		default:
		}
		n, rerr := body.Read(buf)
		if n > 0 {
			if err := tr.Hub.SendFrame(ctx, t.Server, id, append([]byte(nil), buf[:n]...)); err != nil {
				break
			}
		}
		if rerr != nil {
			break // io.EOF ends the body; any other error ends it short
		}
	}
	// The empty frame ends the stream. A body that stopped early arrives short
	// and the helper refuses it, keeping the old file.
	_ = tr.Hub.SendFrame(ctx, t.Server, id, nil)
	<-done
	return uploadResult(res, werr)
}

func uploadResult(res proto.JobResult, err error) error {
	switch {
	case err != nil:
		return ErrOffline
	case !res.OK:
		msg := res.Message
		if msg == "" {
			msg = "The upload could not finish. The file was not replaced."
		}
		return actions.Invalid(msg)
	}
	return nil
}
