// Streamed Files transfers on the control server (issue #815): a download's
// bytes arrive from a helper as binary frames and are handed to the person's
// response as they come; an upload's bytes go the other way, to the helper,
// as frames after the job that prepares the stream. Nothing opens on a server,
// and nothing is held whole in memory.
package filesvc

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/files"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// StreamTimeout bounds one transfer. A large file takes time; this only stops
// a stuck one from holding a request forever.
const StreamTimeout = time.Hour

// Messenger sends messages to helpers (the Hub): a download's
// acknowledgements, and its end when the person stops reading.
type Messenger interface {
	Send(ctx context.Context, server uuid.UUID, typ string, body any) error
}

// Streams carries the frames of Files downloads, one queue per stream id.
// Frame runs on the hub's read loop for the helper's server, so it never
// waits on a person's browser (#1078): the helper keeps to a window of
// unacknowledged bytes, and the download acknowledges them as they are read.
// The helper's answer ends a stream: Finish when it ended cleanly, Fail when
// the job failed.
type Streams struct {
	mu   sync.Mutex
	open map[uint32]*sink
	ups  map[uint32]*upload
	next atomic.Uint32
}

// upload is an upload's window: the bytes the helper has not yet
// acknowledged (#1110), and its word to stop.
type upload struct {
	server uuid.UUID
	win    *proto.Window
	gone   chan struct{}
	once   sync.Once
}

func (u *upload) stop() { u.once.Do(func() { close(u.gone) }) }

// sink is one download: frames queued for its reader.
type sink struct {
	id     uint32
	server uuid.UUID
	hub    Messenger
	q      *proto.Queue
	flow   atomic.Bool   // the helper keeps to the window
	taken  chan struct{} // a frame was read (an older helper waits on it)
	done   chan struct{} // closed when the stream ends, for whatever reason
	clean  atomic.Bool   // the helper ended it: its empty end frame, or the job finished (#1139)
	once   sync.Once
	err    error // what the reader sees once the queue is empty: io.EOF or why it failed

	// The reader's own state: one reader at a time.
	left []byte
	read int // bytes read since the last acknowledgement, counted by FrameCost
}

// NewStreams returns no open streams.
func NewStreams() *Streams {
	return &Streams{open: map[uint32]*sink{}, ups: map[uint32]*upload{}}
}

// NextID is a stream id no other transfer uses (proto.FilesStreamBase up).
func (s *Streams) NextID() uint32 {
	return proto.FilesStreamBase + s.next.Add(1)%(1<<30)
}

// Open readies a download from server's helper before its job is sent, so
// its first frame has somewhere to go. hub carries its acknowledgements. The
// caller must Close the reader when done with it.
func (s *Streams) Open(id uint32, server uuid.UUID, hub Messenger) io.ReadCloser {
	k := &sink{id: id, server: server, hub: hub, q: proto.NewQueue(proto.FilesQueueMax),
		taken: make(chan struct{}, 1), done: make(chan struct{})}
	s.mu.Lock()
	s.open[id] = k
	s.mu.Unlock()
	return &reader{s: s, k: k}
}

// get returns server's open stream id, or nil: a helper never reaches
// another server's download.
func (s *Streams) get(server uuid.UUID, id uint32) *sink {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k := s.open[id]; k != nil && k.server == server {
		return k
	}
	return nil
}

// Frame takes bytes server's helper sent for a stream (from the Hub's
// OnFrame). An empty frame ends the stream cleanly. A helper that keeps to
// the window is never waited for; one that sends past it ends its download.
// An older helper (no window, while helpers update) cannot be asked to slow
// down, so once the queue is full Frame waits for the reader, as every
// download did before #1078, rather than cut its download short.
func (s *Streams) Frame(server uuid.UUID, id uint32, p []byte) {
	k := s.get(server, id)
	if k == nil {
		return // a stream nobody reads any more, or not this server's
	}
	select {
	case <-k.done:
		return // ended: what still comes is dropped
	default:
	}
	if len(p) == 0 {
		k.clean.Store(true)
		k.end(io.EOF)
		return
	}
	for !k.q.Put(p) {
		if k.flow.Load() || proto.FrameCost(len(p)) > proto.FilesQueueMax {
			// The window was ignored: end the download, not the connection.
			if k.end(actions.Invalid("The server sent the download faster than it was read, so it was stopped. Nothing on the server changed. Download it again.")) {
				go k.stop() // a send: not on the read loop
			}
			return
		}
		select {
		case <-k.taken:
		case <-k.done:
			return
		}
	}
}

// Handle takes Files messages from helpers: a helper's empty acknowledgement
// says it keeps to the download's window.
// An upload's acknowledgements give it credit back, and a helper's
// TunnelClose on an upload stops it.
func (s *Streams) Handle(_ context.Context, server uuid.UUID, env proto.Envelope) {
	switch env.Type {
	case proto.TypeTunnelAck:
		var a proto.TunnelAck
		if json.Unmarshal(env.Body, &a) != nil || a.StreamID < proto.FilesStreamBase {
			return
		}
		if u := s.upload(server, a.StreamID); u != nil {
			u.win.Give(a.Bytes)
			return
		}
		if k := s.get(server, a.StreamID); k != nil {
			k.flow.Store(true)
		}
	case proto.TypeTunnelClose:
		var c proto.TunnelClose
		if json.Unmarshal(env.Body, &c) != nil || c.StreamID < proto.FilesStreamBase {
			return
		}
		if u := s.upload(server, c.StreamID); u != nil {
			u.stop()
		}
	}
}

// upload returns server's upload on stream id, or nil.
func (s *Streams) upload(server uuid.UUID, id uint32) *upload {
	s.mu.Lock()
	defer s.mu.Unlock()
	if u := s.ups[id]; u != nil && u.server == server {
		return u
	}
	return nil
}

// sending registers an upload that keeps to window bytes.
func (s *Streams) sending(id uint32, server uuid.UUID, window int) *upload {
	u := &upload{server: server, win: proto.NewWindow(window), gone: make(chan struct{})}
	s.mu.Lock()
	s.ups[id] = u
	s.mu.Unlock()
	return u
}

func (s *Streams) sent(id uint32) {
	s.mu.Lock()
	delete(s.ups, id)
	s.mu.Unlock()
}

// Finish ends a stream cleanly: its reader sees io.EOF after the bytes
// already queued.
func (s *Streams) Finish(id uint32) {
	s.mu.Lock()
	k := s.open[id]
	s.mu.Unlock()
	if k != nil {
		k.clean.Store(true)
		k.end(io.EOF)
	}
}

// Fail ends a stream with err: its reader sees err after the bytes already
// queued.
func (s *Streams) Fail(id uint32, err error) { s.endWith(id, err) }

func (s *Streams) endWith(id uint32, err error) {
	s.mu.Lock()
	k := s.open[id]
	s.mu.Unlock()
	if k != nil {
		k.end(err)
	}
}

// Close forgets a stream. A download that did not end on the helper's
// side (its reader left early, or it failed here first: a cancelled request,
// the stream's time limit, a lost connection) is stopped on the helper too,
// so nothing keeps waiting for credit there (#1139).
func (s *Streams) Close(id uint32) {
	s.mu.Lock()
	k := s.open[id]
	delete(s.open, id)
	s.mu.Unlock()
	if k == nil {
		return
	}
	if k.end(errReaderGone) || !k.clean.Load() {
		k.stop()
	}
}

var errReaderGone = errors.New("the download was closed")

// end ends the stream with err, once; it reports whether this call ended it.
func (k *sink) end(err error) bool {
	ended := false
	k.once.Do(func() {
		k.err = err
		close(k.done)
		ended = true
	})
	return ended
}

// stop tells the helper to stop sending: the download ended on this side.
func (k *sink) stop() {
	if k.hub == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = k.hub.Send(ctx, k.server, proto.TypeTunnelClose, proto.TunnelClose{StreamID: k.id, Reason: "the download was stopped"})
}

// reader is a download's bytes as they arrive, acknowledged as they are read.
type reader struct {
	s *Streams
	k *sink
}

func (r *reader) Read(p []byte) (int, error) {
	k := r.k
	if len(k.left) == 0 {
		f, err := k.q.Get(context.Background(), k.done)
		if err != nil {
			if k.err == nil {
				return 0, io.EOF
			}
			return 0, k.err
		}
		select {
		case k.taken <- struct{}{}:
		default:
		}
		k.left = f
		k.read += proto.FrameCost(len(f))
		if k.read >= proto.FilesAckEvery && k.flow.Load() && k.hub != nil {
			n := k.read
			k.read = 0
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			_ = k.hub.Send(ctx, k.server, proto.TypeTunnelAck, proto.TunnelAck{StreamID: k.id, Bytes: n})
			cancel()
		}
	}
	n := copy(p, k.left)
	k.left = k.left[n:]
	return n, nil
}

func (r *reader) Close() error {
	r.s.Close(r.k.id)
	return nil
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

// FrameSender sends binary frames and messages to a helper (the Hub).
type FrameSender interface {
	Messenger
	SendFrame(ctx context.Context, server uuid.UUID, streamID uint32, p []byte) error
}

// Download starts a file (or a folder as .tar.gz) coming from the helper and
// gives its bytes as they arrive. The first Read says whether it worked: a
// refusal (the file is a folder, the server is off) comes back as that
// Read's error before any byte, so the caller can still answer with it.
func (tr *Transport) Download(ctx context.Context, t Target, job proto.FilesJob) (io.ReadCloser, error) {
	id := tr.Streams.NextID()
	rd := tr.Streams.Open(id, t.Server, tr.Hub)
	job.Volume, job.User, job.ReadOnly = t.Volume, t.User, t.ReadOnly
	job.Window = proto.FilesWindow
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

// Fits answers whether an upload of size bytes to path would be taken, without
// sending any of them: the helper must guard files, a file that is there needs
// replace, and the disk must keep proto.FilesUploadMargin free. The dashboard
// asks this before it sends a file's bytes, so a refusal is answered in words
// rather than a dropped connection; Upload asks again, and the helper checks
// once more as it writes (#1234).
func (tr *Transport) Fits(ctx context.Context, t Target, path string, size int64, replace bool) error {
	h, _ := tr.Hub.(Helloer)
	if err := Guarded(h, t.Server); err != nil {
		return err
	}
	st, err := Run(ctx, tr.Jobs, t, proto.FilesJob{Op: proto.FilesStat, Path: path})
	if err != nil {
		return err
	}
	if len(st.Entries) > 0 && !replace {
		return &RefusedError{Code: proto.FilesExists, Message: st.Entries[0].Name + " is already there, and an upload replaces it only when you choose Replace."}
	}
	if size > st.Free-proto.FilesUploadMargin {
		return &RefusedError{Code: proto.FilesNoRoom, Message: files.NoRoomWords(size, st.Free)}
	}
	return nil
}

// Upload sends body to the helper as the file job's Path, exactly size bytes.
// The helper replaces the file only when all of them arrived; a body that
// stops early leaves the file as it was and the answer says so.
//
// A file that is there is replaced only with replace (the person chose
// Replace), and an upload that would leave the disk under
// proto.FilesUploadMargin free is refused (#1234). Both are checked before a
// byte is sent, and the helper checks again as it writes.
//
// A helper that takes windowed streams (#1110) gets at most a window of
// bytes it has not acknowledged, so a slow disk on the server slows this
// upload alone, never the helper's connection. An older helper gets the
// bytes as before, and its connection waits while its disk catches up.
func (tr *Transport) Upload(ctx context.Context, t Target, path string, size int64, body io.Reader, replace bool) error {
	if err := tr.Fits(ctx, t, path, size, replace); err != nil {
		return err
	}
	h, _ := tr.Hub.(Helloer)
	id := tr.Streams.NextID()
	job := proto.FilesJob{Volume: t.Volume, User: t.User, ReadOnly: t.ReadOnly, Op: proto.FilesPut, Path: path, Size: size, Replace: replace}
	var up *upload
	if h != nil {
		if hello, ok := h.Hello(t.Server); ok && hello.TakesWindowedStreams() {
			job.Window = proto.InWindow
			up = tr.Streams.sending(id, t.Server, job.Window)
			defer tr.Streams.sent(id)
		}
	}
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
	// Waiting for credit ends when the helper answers or tells it to stop.
	halt := make(chan struct{})
	if up != nil {
		go func() {
			select {
			case <-done:
			case <-up.gone:
			}
			close(halt)
		}()
	}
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
			if up != nil {
				if err := up.win.Wait(ctx, halt); err != nil {
					break
				}
				up.win.Add(proto.FrameCost(n))
			}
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
		return refusal(res, msg)
	}
	return nil
}
