package agent

// The helper's SSH login to a Dokploy server during a move (Phase 6 design,
// sections 5 and 10). It logs in as root with the move's key, only after
// the server's host key matches the one the owner confirmed. Nothing is
// installed there: it runs commands the Dokploy host already has.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"golang.org/x/crypto/ssh"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// dockerVolumes is where Docker keeps named volumes on the Dokploy host.
const dockerVolumes = "/var/lib/docker/volumes/"

// errIdentityChanged is a host key that is not the confirmed one.
var errIdentityChanged = errors.New("The Dokploy server's identity changed since you confirmed it. Nothing was copied.") //nolint:staticcheck // a sentence for people

// errKeyRead ends the host key job once the key is read, before logging in.
var errKeyRead = errors.New("host key read")

const sshTimeout = 15 * time.Second

func sshAddress(a string) string {
	if _, _, err := net.SplitHostPort(a); err == nil {
		return a
	}
	return net.JoinHostPort(a, "22")
}

// dialSSH opens a TCP connection and runs the SSH handshake with cfg.
func dialSSH(ctx context.Context, address string, cfg *ssh.ClientConfig) (*ssh.Client, error) {
	d := net.Dialer{Timeout: sshTimeout}
	conn, err := d.DialContext(ctx, "tcp", sshAddress(address))
	if err != nil {
		return nil, err
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, chans, reqs, err := ssh.NewClientConn(conn, sshAddress(address), cfg)
	if err != nil {
		_ = conn.Close()
		return nil, err
	}
	_ = conn.SetDeadline(time.Time{})
	return ssh.NewClient(c, chans, reqs), nil
}

// hostKey reads the server's host key fingerprint without logging in.
func hostKey(ctx context.Context, address string) (string, error) {
	var fp string
	cfg := &ssh.ClientConfig{User: "root", Timeout: sshTimeout, HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
		fp = ssh.FingerprintSHA256(k)
		return errKeyRead
	}}
	c, err := dialSSH(ctx, address, cfg)
	if c != nil {
		_ = c.Close()
	}
	if fp != "" {
		return fp, nil
	}
	return "", err
}

// dokployLogin is a logged-in session with a Dokploy server, with the host
// key it checked (for the rsync container's known_hosts).
type dokployLogin struct {
	c       *ssh.Client
	address string
	hostKey ssh.PublicKey
}

// login logs in with the move's key once the host key is the pinned one.
func login(ctx context.Context, j *proto.ImportJob) (*dokployLogin, error) {
	if j.Fingerprint == "" {
		return nil, errors.New("this server's host key has not been confirmed yet")
	}
	signer, err := ssh.ParsePrivateKey(j.PrivateKey)
	if err != nil {
		return nil, errors.New("the move's key could not be read")
	}
	changed := false
	var seen ssh.PublicKey
	cfg := &ssh.ClientConfig{User: "root", Timeout: sshTimeout, Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: func(_ string, _ net.Addr, k ssh.PublicKey) error {
			if ssh.FingerprintSHA256(k) != j.Fingerprint {
				changed = true
				return errIdentityChanged
			}
			seen = k
			return nil
		}}
	c, err := dialSSH(ctx, j.Address, cfg)
	switch {
	case changed:
		return nil, errIdentityChanged
	case err != nil && strings.Contains(err.Error(), "unable to authenticate"):
		return nil, errors.New("the Dokploy server did not accept the move's key: check the line was added on it, as root")
	case err != nil:
		return nil, fmt.Errorf("could not reach the Dokploy server at %s: %w", j.Address, err)
	}
	return &dokployLogin{c: c, address: sshAddress(j.Address), hostKey: seen}, nil
}

func (l *dokployLogin) close() { _ = l.c.Close() }

// run runs one command and gives what it printed; a command that fails is
// an error carrying its last error line.
func (l *dokployLogin) run(ctx context.Context, cmd string) (string, error) {
	var out bytes.Buffer
	err := l.stream(ctx, cmd, nil, &out)
	return out.String(), err
}

// stream runs one command with stdin (or none), writing what it prints to
// stdout; a command that fails is an error carrying its last error line.
func (l *dokployLogin) stream(ctx context.Context, cmd string, stdin io.Reader, stdout io.Writer) error {
	s, err := l.c.NewSession()
	if err != nil {
		return err
	}
	defer func() { _ = s.Close() }()
	var errOut bytes.Buffer
	s.Stdout, s.Stderr = stdout, &errOut
	var in io.WriteCloser
	if stdin != nil {
		// A command may end without reading all its input; that is not a
		// failure, so the input's own copy is not waited on.
		if in, err = s.StdinPipe(); err != nil {
			return err
		}
	}
	if err := s.Start(cmd); err != nil {
		return err
	}
	if in != nil {
		go func() { _, _ = io.Copy(in, stdin); _ = in.Close() }()
	}
	done := make(chan error, 1)
	go func() { done <- s.Wait() }()
	select {
	case err = <-done:
	case <-ctx.Done():
		_ = s.Signal(ssh.SIGKILL)
		return ctx.Err()
	}
	if err != nil {
		lines := strings.Split(strings.TrimSpace(errOut.String()), "\n")
		return fmt.Errorf("%s (%w)", strings.TrimSpace(lines[len(lines)-1]), err)
	}
	return nil
}

// importJob runs a job of a move from Dokploy; a copy writes its progress
// to logs.
func (r *Reconciler) importJob(ctx context.Context, j proto.Job, logs func(proto.JobLog) error) proto.JobResult {
	res := proto.JobResult{ID: j.ID, Step: string(j.Kind), OK: true, Import: &proto.ImportResult{}}
	fail := func(err error) proto.JobResult {
		res.OK = false
		res.Message = err.Error()
		if !errors.Is(err, errIdentityChanged) && res.Message != "" {
			res.Message = strings.ToUpper(res.Message[:1]) + res.Message[1:] + "."
		}
		return res
	}
	ij := j.Import
	if ij == nil {
		return fail(errors.New("the job did not say which Dokploy server"))
	}
	if j.Kind == proto.JobImportHostKey {
		fp, err := hostKey(ctx, ij.Address)
		if err != nil {
			return fail(fmt.Errorf("could not read the host key of the Dokploy server at %s: %w", ij.Address, err))
		}
		res.Import.Fingerprint = fp
		return res
	}
	if _, err := uuid.Parse(ij.MoveID); err != nil {
		return fail(errors.New("the job's move id is not an id"))
	}
	l, err := login(ctx, ij)
	if err != nil {
		return fail(err)
	}
	defer l.close()
	switch j.Kind {
	case proto.JobImportSurvey:
		_, err := l.run(ctx, "command -v rsync")
		res.Import.HasRsync = err == nil
		for _, it := range ij.Items {
			res.Import.Survey = append(res.Import.Survey, survey(ctx, l, it))
		}
	case proto.JobImportCopy:
		c, err := r.copier(l, ij, j.ID, logs)
		if err != nil {
			return fail(err)
		}
		for _, it := range ij.Items {
			st, err := c.copy(ctx, it)
			if err != nil {
				return fail(err)
			}
			res.Import.Copied = append(res.Import.Copied, st)
		}
	case proto.JobImportCheck:
		c, err := r.copier(l, ij, j.ID, logs)
		if err != nil {
			return fail(err)
		}
		for _, it := range ij.Items {
			counts, err := c.check(ctx, it)
			if err != nil {
				return fail(err)
			}
			res.Import.Counts = append(res.Import.Counts, counts...)
		}
	case proto.JobImportForget:
		if _, err := l.run(ctx, "sed -i '/stackstead-move-"+ij.MoveID+"/d' /root/.ssh/authorized_keys"); err != nil {
			return fail(fmt.Errorf("could not remove the move's line: %w", err))
		}
	}
	return res
}

// survey sizes a volume or folder, or finds a service's running container.
func survey(ctx context.Context, l *dokployLogin, it proto.ImportItem) proto.SurveyItem {
	s := proto.SurveyItem{ID: it.ID}
	size := func(p string) {
		out, err := l.run(ctx, "du -sb "+ShellQuote(p))
		if err != nil {
			s.Error = "Could not size " + p + ": " + err.Error()
			return
		}
		n, err := strconv.ParseInt(strings.Fields(out + " x")[0], 10, 64)
		if err != nil {
			s.Error = "Could not size " + p + "."
		}
		s.SizeBytes = n
	}
	switch it.Kind {
	case "volume":
		if err := SafeName(it.Name); err != nil {
			s.Error = err.Error()
			return s
		}
		size(dockerVolumes + it.Name + "/_data")
	case "bind":
		if err := SafePath(it.Name, "/"); err != nil {
			s.Error = err.Error()
			return s
		}
		size(it.Name)
	case "service":
		if err := SafeName(it.Name); err != nil {
			s.Error = err.Error()
			return s
		}
		for _, label := range []string{"com.docker.swarm.service.name=", "com.docker.compose.project="} {
			out, err := l.run(ctx, "docker ps --filter "+ShellQuote("label="+label+it.Name)+" --format '{{.Names}}'")
			if name := strings.TrimSpace(strings.SplitN(out, "\n", 2)[0]); err == nil && name != "" {
				s.Container = name
				break
			}
		}
	default:
		s.Error = "Stackstead does not survey a " + it.Kind + "."
	}
	return s
}
