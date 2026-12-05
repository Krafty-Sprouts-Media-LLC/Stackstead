// Files (issue #815) on the helper: a file operation on a part's named
// volume runs in a short-lived container from RsyncImage (already pinned by
// digest and used for copies), which mounts ONLY that volume at a fixed path
// and runs as the part's own user. The helper's own executable is mounted
// into it, so the operation is this same code, under the same path rules
// (internal/files). The container has no network and is removed afterwards,
// so it works while the app is stopped and the image has no shell.
package agent

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/files"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Where the volume and the helper's program sit inside the Files container.
const (
	filesVolumeDir = "/stackstead-volume"
	filesProgram   = "/stackstead-files"
)

// filesRunner is what a Files job needs from Docker (docker.Driver).
type filesRunner interface {
	RunOnce(ctx context.Context, o docker.OneShot, stdin io.Reader, stdout io.Writer) (string, error)
	HasImage(ctx context.Context, ref string) bool
	Pull(ctx context.Context, image string, auth *proto.RegistryAuth) error
}

// filesOps names the operations a job may ask for.
var filesOps = map[string]bool{
	proto.FilesList: true, proto.FilesRead: true, proto.FilesWrite: true,
	proto.FilesMkdir: true, proto.FilesRename: true, proto.FilesDelete: true,
	proto.FilesGet: true, proto.FilesTar: true, proto.FilesPut: true,
	proto.FilesStat: true,
}

// jobFlags are a job's guards (#1234) as the in-volume program's last
// argument: "replace", "nosecret" and "base=<version>", comma-separated.
func jobFlags(f *proto.FilesJob) string {
	var out []string
	if f.Replace {
		out = append(out, "replace")
	}
	if f.NoSecret {
		out = append(out, "nosecret")
	}
	if f.Base != "" {
		out = append(out, "base="+f.Base)
	}
	return strings.Join(out, ",")
}

// guards reads jobFlags back.
type guards struct {
	replace, noSecret bool
	base              string
}

func parseFlags(s string) guards {
	var g guards
	for _, f := range strings.Split(s, ",") {
		switch {
		case f == "replace":
			g.replace = true
		case f == "nosecret":
			g.noSecret = true
		case strings.HasPrefix(f, "base="):
			g.base = strings.TrimPrefix(f, "base=")
		}
	}
	return g
}

// streamedOp reports whether op moves bytes on a stream, not in the answer.
func streamedOp(op string) bool {
	return op == proto.FilesGet || op == proto.FilesTar || op == proto.FilesPut
}

// files runs one Files job and reports what it found or changed. Paths are
// cleaned again here, and a read-only volume refuses every change, whatever
// the control server sent.
func (r *Reconciler) files(ctx context.Context, j proto.Job) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(msg string) proto.JobResult {
		res.OK, res.Message = false, msg
		return res
	}
	if j.Stream != 0 {
		defer r.FilesFlow.forget(j.Stream) // registered when the job arrived, even if refused here
		if j.Files != nil && j.Files.Op == proto.FilesPut && r.Streams != nil {
			defer r.Streams.Close(j.Stream) // prepared when the job arrived, even if refused here
		}
	}
	f := j.Files
	if f == nil || f.Volume == "" || !filesOps[f.Op] {
		return fail("The file request was not understood, so nothing was changed.")
	}
	path, err := files.Clean(f.Path)
	if err != nil {
		return fail(err.Error())
	}
	to := ""
	if f.Op == proto.FilesRename {
		if to, err = files.Clean(f.To); err != nil {
			return fail(err.Error())
		}
	}
	if f.ReadOnly && files.Writable(opOf(f.Op)) {
		return fail("This volume is read-only, so nothing can be changed in it. Its files stay as they are.")
	}
	if f.Base != "" && !files.GoodVersion(f.Base) {
		return fail("The file request was not understood, so nothing was changed.")
	}
	if f.Op == proto.FilesWrite && len(f.Content) > proto.FilesMaxText {
		return fail("This text is over 1 MiB, so it cannot be saved as text.")
	}
	run, ok := r.Driver.(filesRunner)
	if !ok {
		return fail("This server cannot reach into volumes, so Files is not available here.")
	}
	if streamedOp(f.Op) {
		return r.filesStreamed(ctx, j, f, run, path)
	}
	if !run.HasImage(ctx, RsyncImage) {
		if err := run.Pull(ctx, RsyncImage, nil); err != nil {
			return fail(fmt.Sprintf("could not download the file tool (%s): %v", RsyncImage, err))
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return fail("This server cannot find its own helper program, so Files is not available.")
	}
	if exe, err = filepath.EvalSymlinks(exe); err != nil {
		return fail("This server cannot find its own helper program, so Files is not available.")
	}
	mounts := []docker.Mount{
		{Volume: f.Volume, Target: filesVolumeDir, ReadOnly: f.ReadOnly},
		{Bind: exe, Target: filesProgram, ReadOnly: true},
	}
	o := docker.OneShot{
		Image: RsyncImage, Entrypoint: []string{filesProgram}, Cmd: []string{"files", f.Op, path, to, jobFlags(f)},
		Mounts: mounts, User: f.User, Network: "none",
		NanoCPUs: 500_000_000, Memory: 256 << 20, Labels: map[string]string{docker.LabelJob: "files"},
	}
	var stdin io.Reader
	if f.Op == proto.FilesWrite {
		stdin = bytes.NewReader(f.Content)
	}
	var out bytes.Buffer
	if _, err := run.RunOnce(ctx, o, stdin, &out); err != nil {
		return fail(fmt.Sprintf("The file change did not finish: %v. Nothing else was changed.", err))
	}
	var fr proto.FilesResult
	if err := json.Unmarshal(out.Bytes(), &fr); err != nil {
		return fail("The file tool gave an answer this helper could not read, so nothing is known to have changed.")
	}
	res.Files = &fr
	if fr.Error != "" {
		res.OK, res.Message = false, fr.Error
	}
	return res
}

// putAnswer reads the in-volume program's answer to an upload. A refusal
// (the name is there, no room) is a JSON answer, read even when the
// container's input was cut short by the refusal itself.
func putAnswer(out []byte) (proto.FilesResult, bool) {
	var fr proto.FilesResult
	if len(bytes.TrimSpace(out)) == 0 || json.Unmarshal(out, &fr) != nil {
		return fr, false
	}
	return fr, true
}

// filesStreamed runs a download (a file or a folder as .tar.gz) or an upload.
// Download bytes go out as frames on the job's stream, ended by an empty frame;
// upload bytes come in on the stream the helper prepared when the job arrived
// (run.go). Nothing is held whole in memory: the container's output or input
// is passed straight through.
func (r *Reconciler) filesStreamed(ctx context.Context, j proto.Job, f *proto.FilesJob, run filesRunner, path string) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true}
	fail := func(msg string) proto.JobResult {
		res.OK, res.Message = false, msg
		return res
	}
	if r.Streams == nil || j.Stream == 0 {
		return fail("This server cannot take or send files on a stream, so Files is not available here.")
	}
	exe, err := filesProgramPath()
	if err != nil {
		return fail("This server cannot find its own helper program, so Files is not available.")
	}
	o := docker.OneShot{
		Image: RsyncImage, Entrypoint: []string{filesProgram}, Cmd: []string{"files", f.Op, path},
		Mounts: []docker.Mount{{Volume: f.Volume, Target: filesVolumeDir, ReadOnly: f.ReadOnly}, {Bind: exe, Target: filesProgram, ReadOnly: true}},
		User:   f.User, Network: "none", NanoCPUs: 500_000_000, Memory: 256 << 20,
		Labels: map[string]string{docker.LabelJob: "files"},
	}
	if f.Op == proto.FilesTar && f.IncludeSecret {
		o.Cmd = append(o.Cmd, "1")
	}
	if f.Op == proto.FilesPut {
		if f.Size <= 0 {
			return fail("The upload did not say how big it is, so nothing was replaced.")
		}
		o.Cmd = append(o.Cmd, strconv.FormatInt(f.Size, 10), jobFlags(f))
		rd := r.Streams.Take(j.Stream)
		if rd == nil {
			return fail("The upload did not start on this server.")
		}
		defer func() { _ = rd.Close() }()
		var out bytes.Buffer
		_, err := run.RunOnce(ctx, o, rd, &out)
		if fr, ok := putAnswer(out.Bytes()); ok && fr.Error != "" {
			res.Files = &fr
			return fail(fr.Error)
		}
		if err != nil {
			return fail(fmt.Sprintf("The upload did not finish: %v. The file was not replaced.", err))
		}
		return res
	}
	// get or tar: the container's output goes out on the stream as it is made.
	if r.SendFrame == nil {
		return fail("This server cannot send files, so Files is not available here.")
	}
	// With a window (#1078) the bytes keep to the control server's credit,
	// and its TunnelClose stops the container, so a person who stops reading
	// holds nothing here.
	dctx, stop := context.WithCancel(ctx)
	defer stop()
	send := r.SendFrame
	if dl := r.FilesFlow.take(j.Stream, stop); dl != nil {
		if err := r.FilesFlow.Ack(proto.TunnelAck{StreamID: j.Stream}); err != nil {
			return fail("This server could not start the download. Nothing was changed.")
		}
		send = func(id uint32, p []byte) error {
			if len(p) > 0 {
				if err := dl.win.Wait(dctx, nil); err != nil {
					return err
				}
				dl.win.Add(proto.FrameCost(len(p)))
			}
			return r.SendFrame(id, p)
		}
	}
	w := &frameWriter{id: j.Stream, send: send}
	_, err = run.RunOnce(dctx, o, nil, w)
	// The empty frame ends the download even when it failed; the answer says why.
	_ = w.Close()
	if err != nil {
		return fail(fmt.Sprintf("The download did not finish: %v", err))
	}
	return res
}

// FilesFlow keeps the windows of the downloads in progress (#1078) and of
// the image copies sent from here (#1110): what the control server has
// acknowledged, and how to stop one it closed.
// Expect is called on the connection's read loop when the job arrives, so an
// acknowledgement or a close that follows at once is not lost.
type FilesFlow struct {
	// Ack tells the control server this helper keeps to a download's window.
	Ack func(a proto.TunnelAck) error

	mu  sync.Mutex
	dls map[uint32]*download
}

// download is one download's window and its stop.
type download struct {
	win     *proto.Window
	stop    func() // cancels the container; nil until the job starts
	stopped bool   // closed before the job started
}

// NewFilesFlow returns no downloads; ack sends acknowledgements.
func NewFilesFlow(ack func(a proto.TunnelAck) error) *FilesFlow {
	return &FilesFlow{Ack: ack, dls: map[uint32]*download{}}
}

// Expect registers a download the control server asked to keep to window
// bytes. A zero window (an older control server) registers nothing.
func (f *FilesFlow) Expect(id uint32, window int) {
	if f == nil || window <= 0 || f.Ack == nil {
		return
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dls[id] == nil {
		f.dls[id] = &download{win: proto.NewWindow(window)}
	}
}

// take hands the job its download, with stop to cancel it, or nil when it
// has no window. A download closed before its job started is stopped at once.
func (f *FilesFlow) take(id uint32, stop func()) *download {
	if f == nil {
		return nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	dl := f.dls[id]
	if dl == nil {
		return nil
	}
	dl.stop = stop
	if dl.stopped {
		stop()
	}
	return dl
}

// forget drops a download once its job is over, however it ended.
func (f *FilesFlow) forget(id uint32) {
	if f == nil {
		return
	}
	f.mu.Lock()
	delete(f.dls, id)
	f.mu.Unlock()
}

// Acked gives a download credit back: the control server passed on n bytes.
func (f *FilesFlow) Acked(id uint32, n int) {
	if f == nil {
		return
	}
	f.mu.Lock()
	dl := f.dls[id]
	f.mu.Unlock()
	if dl != nil {
		dl.win.Give(n)
	}
}

// Stop ends a download the control server closed: nobody reads it any more.
func (f *FilesFlow) Stop(id uint32) {
	if f == nil {
		return
	}
	f.mu.Lock()
	dl := f.dls[id]
	var stop func()
	if dl != nil {
		dl.stopped = true
		stop = dl.stop
	}
	f.mu.Unlock()
	if stop != nil {
		stop()
	}
}

// filesProgramPath is the helper's own executable, resolved, for the Files container.
func filesProgramPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.EvalSymlinks(exe)
}

// opOf maps a job operation to the rights table's operation.
func opOf(op string) files.Op {
	switch op {
	case proto.FilesWrite:
		return files.OpWrite
	case proto.FilesMkdir:
		return files.OpMkdir
	case proto.FilesRename:
		return files.OpRename
	case proto.FilesDelete:
		return files.OpDelete
	case proto.FilesRead:
		return files.OpRead
	case proto.FilesPut:
		return files.OpUpload
	case proto.FilesGet, proto.FilesTar:
		return files.OpDownload
	}
	return files.OpList
}

// RunFilesCommand is the program inside the Files container: "files <op>
// <path> [<to>]". Text to write comes on stdin; the answer is one JSON
// proto.FilesResult on stdout. A refusal is an answer, so it exits 0 and says
// why in Error; only a broken command line exits non-zero.
func RunFilesCommand(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	return runFilesIn(filesVolumeDir, args, stdin, stdout, stderr)
}

// runStreamed is get, tar or put: its output (or input) is the file's bytes,
// so a refusal is written to stderr with exit 1 rather than as JSON.
func runStreamed(v *files.Volume, op, p, flag string, g guards, stdin io.Reader, stdout, stderr io.Writer) int {
	fail := func(err error) int {
		_, _ = fmt.Fprintln(stderr, err.Error())
		return 1
	}
	switch op {
	case proto.FilesGet:
		f, _, err := v.OpenFile(p)
		if err != nil {
			return fail(err)
		}
		defer func() { _ = f.Close() }()
		if _, err := io.Copy(stdout, f); err != nil {
			return fail(err)
		}
	case proto.FilesTar:
		if err := v.TarGz(p, stdout, flag == "1"); err != nil {
			return fail(err)
		}
	case proto.FilesPut:
		// flag is the exact size the upload promised; WriteFrom replaces the
		// file only when that many bytes arrived.
		want, perr := strconv.ParseInt(flag, 10, 64)
		if perr != nil || want < 0 {
			return fail(errors.New("the upload did not say how big it is, so nothing was replaced"))
		}
		if _, err := v.WriteFrom(p, stdin, want, g.replace); err != nil {
			// The answer is JSON, so a refusal keeps its code (#1234).
			fr := proto.FilesResult{Error: fmt.Sprintf("%v, so the file was not replaced", err)}
			var rf *files.Refusal
			if errors.As(err, &rf) {
				fr = proto.FilesResult{Error: rf.Message, Code: rf.Code}
			}
			_ = json.NewEncoder(stdout).Encode(fr)
			return 1
		}
	}
	return 0
}

// runFilesIn is RunFilesCommand on the volume at dir (a test's folder).
func runFilesIn(dir string, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	if len(args) < 2 || !filesOps[args[0]] {
		_, _ = fmt.Fprintln(stderr, "usage: files <list|read|write|mkdir|rename|delete> <path> [<to>]")
		return 2
	}
	op, path, to := args[0], args[1], ""
	if len(args) > 2 {
		to = args[2]
	}
	var g guards
	if len(args) > 3 {
		g = parseFlags(args[3])
	}
	answer := func(fr proto.FilesResult) int {
		_ = json.NewEncoder(stdout).Encode(fr)
		return 0
	}
	// refused answers err, keeping a refusal's code (#1234).
	refused := func(err error) int {
		var rf *files.Refusal
		if errors.As(err, &rf) {
			return answer(proto.FilesResult{Error: rf.Message, Code: rf.Code})
		}
		return answer(proto.FilesResult{Error: err.Error()})
	}
	p, err := files.Clean(path)
	if err != nil {
		return answer(proto.FilesResult{Error: err.Error()})
	}
	v, err := files.OpenVolume(dir)
	if err != nil {
		return answer(proto.FilesResult{Error: err.Error()})
	}
	defer func() { _ = v.Close() }()
	v.NoSecret = g.noSecret
	if streamedOp(op) {
		return runStreamed(v, op, p, to, g, stdin, stdout, stderr)
	}
	switch op {
	case proto.FilesList:
		entries, trunc, err := v.List(p)
		if err != nil {
			return answer(proto.FilesResult{Error: err.Error()})
		}
		return answer(proto.FilesResult{Entries: entries, Truncated: trunc})
	case proto.FilesRead:
		b, err := v.Read(p)
		if err != nil {
			return answer(proto.FilesResult{Error: err.Error()})
		}
		return answer(proto.FilesResult{Content: b})
	case proto.FilesWrite:
		b, err := io.ReadAll(io.LimitReader(stdin, proto.FilesMaxText+1))
		if err != nil {
			return answer(proto.FilesResult{Error: "the text could not be read"})
		}
		if err := v.WriteIf(p, b, g.base); err != nil {
			return refused(err)
		}
	case proto.FilesMkdir:
		if err := v.Mkdir(p); err != nil {
			return answer(proto.FilesResult{Error: err.Error()})
		}
	case proto.FilesRename:
		t, err := files.Clean(to)
		if err != nil {
			return answer(proto.FilesResult{Error: err.Error()})
		}
		if err := v.Rename(p, t); err != nil {
			return refused(err)
		}
	case proto.FilesDelete:
		if err := v.Delete(p); err != nil {
			return refused(err)
		}
	case proto.FilesStat:
		free, err := v.Free()
		if err != nil {
			return answer(proto.FilesResult{Error: err.Error()})
		}
		e, err := v.Stat(p)
		if err != nil {
			return answer(proto.FilesResult{Error: err.Error()})
		}
		fr := proto.FilesResult{Free: free}
		if e != nil {
			fr.Entries = []proto.FileEntry{*e}
		}
		return answer(fr)
	}
	return answer(proto.FilesResult{})
}
