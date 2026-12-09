// Package sftpd is the SFTP server for one volume (issue #815, decision
// 0021). It runs in a container of its own on the part's server, with only
// that volume mounted, and answers only SFTP: no shell, no command, no
// forwarding of any kind. Every path goes through an os.Root at the
// volume's top, so nothing outside it can be reached, through ".." or a
// symlink. Each sign-in, refused sign-in and change is told to Events, one
// line each, for Activity.
package sftpd

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
)

// Port is where the server listens inside its container.
const Port = 2222

// Limits on sign-ins and connections (decision 0021, "Sign-in").
const (
	MaxAuthTries = 3
	MaxConns     = 4
	failPause    = time.Second
	// handshake is how long a connection has to sign in: long enough for a
	// person answering the host key question and typing a password (#1649
	// review); the per-address cap and admit's eviction keep connections
	// that never sign in from holding every place (#1493 item 9).
	handshake = 30 * time.Second
	// MaxPendingPerAddr: connections from one address not signed in yet.
	MaxPendingPerAddr = 2
)

// Config is what the server is told, in its settings file.
type Config struct {
	// User is the one user name it accepts.
	User string `json:"user"`
	// AuthorizedKey is the one public key it accepts (authorized_keys
	// form), or "" when it signs in with a password.
	AuthorizedKey string `json:"authorizedKey,omitempty"`
	// PasswordHash is the bcrypt hash of its password, or "".
	PasswordHash string `json:"passwordHash,omitempty"`
	// HostKey is the server's own private key (PEM).
	HostKey string `json:"hostKey"`
	// ReadOnly refuses every change.
	ReadOnly bool `json:"readOnly,omitempty"`
	// Until is when it ends by itself (unix seconds; 0 for never, in
	// tests): Main serves no longer than that, even if the helper never
	// hears that SFTP was turned off.
	Until int64 `json:"until,omitempty"`
}

// Event is one line for Activity.
type Event struct {
	Kind   string `json:"kind"`             // signin, refused, change
	Remote string `json:"remote,omitempty"` // the address it came from
	Op     string `json:"op,omitempty"`     // write, mkdir, rename, delete, rmdir, setstat
	Path   string `json:"path,omitempty"`
	To     string `json:"to,omitempty"`
}

// Event kinds.
const (
	EventSignIn  = "signin"
	EventRefused = "refused"
	EventChange  = "change"
)

// Server serves one volume.
type Server struct {
	Config Config
	// Dir is the volume's top folder.
	Dir string
	// Events is told each sign-in and change. It must not block for long.
	Events func(Event)

	ssh  *ssh.ServerConfig
	root *os.Root
	mu   sync.Mutex
	open map[net.Conn]*connState
}

// connState is one open connection: where from, since when, and whether
// it has signed in.
type connState struct {
	addr     string
	at       time.Time
	signedIn bool
}

// Prepare checks the settings and opens the volume.
func (s *Server) Prepare() error {
	host, err := ssh.ParsePrivateKey([]byte(s.Config.HostKey))
	if err != nil {
		return fmt.Errorf("the host key could not be read: %w", err)
	}
	if s.Config.User == "" || (s.Config.AuthorizedKey == "") == (s.Config.PasswordHash == "") {
		return errors.New("the settings need a user and exactly one of a key or a password")
	}
	cfg := &ssh.ServerConfig{MaxAuthTries: MaxAuthTries, ServerVersion: "SSH-2.0-Stackstead-SFTP"}
	cfg.AddHostKey(host)
	if s.Config.AuthorizedKey != "" {
		want, _, _, _, err := ssh.ParseAuthorizedKey([]byte(s.Config.AuthorizedKey))
		if err != nil {
			return fmt.Errorf("the key could not be read: %w", err)
		}
		wantB := want.Marshal()
		cfg.PublicKeyCallback = func(c ssh.ConnMetadata, key ssh.PublicKey) (*ssh.Permissions, error) {
			okUser := subtle.ConstantTimeCompare([]byte(c.User()), []byte(s.Config.User)) == 1
			okKey := subtle.ConstantTimeCompare(key.Marshal(), wantB) == 1
			if okUser && okKey {
				return &ssh.Permissions{}, nil
			}
			return nil, s.refused(c)
		}
	} else {
		hash := []byte(s.Config.PasswordHash)
		cfg.PasswordCallback = func(c ssh.ConnMetadata, pw []byte) (*ssh.Permissions, error) {
			okUser := subtle.ConstantTimeCompare([]byte(c.User()), []byte(s.Config.User)) == 1
			if bcrypt.CompareHashAndPassword(hash, pw) == nil && okUser {
				return &ssh.Permissions{}, nil
			}
			return nil, s.refused(c)
		}
	}
	root, err := os.OpenRoot(s.Dir)
	if err != nil {
		return fmt.Errorf("the volume could not be opened: %w", err)
	}
	s.ssh, s.root, s.open = cfg, root, map[net.Conn]*connState{}
	return nil
}

// refused pauses after a wrong sign-in and tells Events.
func (s *Server) refused(c ssh.ConnMetadata) error {
	time.Sleep(failPause)
	s.tell(Event{Kind: EventRefused, Remote: hostOf(c.RemoteAddr())})
	return errors.New("refused")
}

func (s *Server) tell(e Event) {
	if s.Events != nil {
		s.Events(fit(e))
	}
}

// eventMax is the longest event line, in bytes: the helper reads lines of
// up to 16 KiB, and a longer one would be lost, with its Activity entry.
const eventMax = 12 << 10

// fit shortens a path that would make the event's line too long (each odd
// byte can take 6 in JSON), keeping its start, so the change is still told.
func fit(e Event) Event {
	if b, err := json.Marshal(e); err == nil && len(b) <= eventMax {
		return e
	}
	cut := func(p string) string {
		if len(p) <= 1000 {
			return p
		}
		p = strings.ToValidUTF8(p[:1000], "")
		return p + "…"
	}
	e.Path, e.To = cut(e.Path), cut(e.To)
	return e
}

func hostOf(a net.Addr) string {
	if a == nil {
		return ""
	}
	h, _, err := net.SplitHostPort(a.String())
	if err != nil {
		return a.String()
	}
	return h
}

// Serve answers connections on ln until ctx ends, then closes every open
// session (turning SFTP off ends them).
func (s *Server) Serve(ctx context.Context, ln net.Listener) error {
	if s.ssh == nil {
		if err := s.Prepare(); err != nil {
			return err
		}
	}
	defer func() { _ = s.root.Close() }()
	stop := context.AfterFunc(ctx, func() {
		_ = ln.Close()
		s.mu.Lock()
		for c := range s.open {
			_ = c.Close()
		}
		s.mu.Unlock()
	})
	defer stop()
	var wg sync.WaitGroup
	defer wg.Wait()
	for {
		c, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				continue
			}
			return err
		}
		if !s.admit(c) {
			_ = c.Close()
			continue
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				s.mu.Lock()
				delete(s.open, c)
				s.mu.Unlock()
				_ = c.Close()
			}()
			s.conn(c)
		}()
	}
}

// admit takes a new connection, or says no (#1493 item 9). One address
// holds at most MaxPendingPerAddr connections that have not signed in. When
// every place is taken, the oldest connection that has not signed in gives
// way, so connections that never sign in can't keep a person out.
func (s *Server) admit(c net.Conn) bool {
	addr := hostOf(c.RemoteAddr())
	s.mu.Lock()
	defer s.mu.Unlock()
	pending := 0
	var oldest net.Conn
	for oc, st := range s.open {
		if st.signedIn {
			continue
		}
		if st.addr == addr {
			pending++
		}
		if oldest == nil || st.at.Before(s.open[oldest].at) {
			oldest = oc
		}
	}
	if pending >= MaxPendingPerAddr {
		return false
	}
	if len(s.open) >= MaxConns {
		if oldest == nil {
			return false // every place is a signed-in person
		}
		_ = oldest.Close()
		delete(s.open, oldest)
	}
	s.open[c] = &connState{addr: addr, at: time.Now()}
	return true
}

// conn is one connection: its sign-in, then its sessions.
func (s *Server) conn(c net.Conn) {
	_ = c.SetDeadline(time.Now().Add(handshake))
	sc, chans, reqs, err := ssh.NewServerConn(c, s.ssh)
	if err != nil {
		return
	}
	_ = c.SetDeadline(time.Time{})
	s.mu.Lock()
	if st := s.open[c]; st != nil {
		st.signedIn = true
	}
	s.mu.Unlock()
	defer func() { _ = sc.Close() }()
	remote := hostOf(sc.RemoteAddr())
	s.tell(Event{Kind: EventSignIn, Remote: remote})
	// No global request is honoured: tcpip-forward and the rest are refused.
	go ssh.DiscardRequests(reqs)
	for nc := range chans {
		if nc.ChannelType() != "session" {
			_ = nc.Reject(ssh.Prohibited, "only SFTP is offered here")
			continue
		}
		ch, creqs, err := nc.Accept()
		if err != nil {
			continue
		}
		go s.session(ch, creqs)
	}
}

// session starts SFTP when asked for the sftp subsystem, and refuses every
// other request: shell, exec, pty, env, forwarding.
func (s *Server) session(ch ssh.Channel, reqs <-chan *ssh.Request) {
	started := false
	for req := range reqs {
		ok := !started && req.Type == "subsystem" && subsystem(req.Payload) == "sftp"
		if req.WantReply {
			_ = req.Reply(ok, nil)
		}
		if !ok {
			continue
		}
		started = true
		go func() {
			defer func() { _ = ch.Close() }()
			fsys := &volumeFS{root: s.root, readOnly: s.Config.ReadOnly, changed: func(op, path, to string) {
				s.tell(Event{Kind: EventChange, Op: op, Path: path, To: to})
			}}
			h := sftp.Handlers{FileGet: fsys, FilePut: fsys, FileCmd: fsys, FileList: fsys}
			srv := sftp.NewRequestServer(ch, h)
			if err := srv.Serve(); err != nil && !errors.Is(err, io.EOF) {
				_ = srv.Close()
			}
		}()
	}
	if !started {
		_ = ch.Close()
	}
}

// subsystem is the name in a subsystem request's payload.
func subsystem(payload []byte) string {
	var m struct{ Name string }
	if ssh.Unmarshal(payload, &m) != nil {
		return ""
	}
	return m.Name
}

// Main is the program inside the SFTP container: "sftp <settings file>
// <volume folder>". It writes one JSON Event per line on stdout and ends
// when it is stopped.
func Main(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	if len(args) != 2 {
		_, _ = fmt.Fprintln(stderr, "usage: sftp <settings file> <volume folder>")
		return 2
	}
	b, err := os.ReadFile(args[0])
	if err != nil {
		_, _ = fmt.Fprintln(stderr, "the settings could not be read:", err)
		return 1
	}
	var cfg Config
	if err := json.Unmarshal(b, &cfg); err != nil {
		_, _ = fmt.Fprintln(stderr, "the settings could not be read:", err)
		return 1
	}
	var mu sync.Mutex
	enc := json.NewEncoder(stdout)
	s := &Server{Config: cfg, Dir: args[1], Events: func(e Event) {
		mu.Lock()
		_ = enc.Encode(e)
		mu.Unlock()
	}}
	if err := s.Prepare(); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if cfg.Until > 0 {
		until := time.Unix(cfg.Until, 0)
		if !time.Now().Before(until) {
			_, _ = fmt.Fprintln(stderr, "SFTP for this volume has ended.")
			return 0
		}
		var cancel context.CancelFunc
		ctx, cancel = context.WithDeadline(ctx, until)
		defer cancel()
	}
	ln, err := net.Listen("tcp", fmt.Sprintf(":%d", Port))
	if err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	if err := s.Serve(ctx, ln); err != nil {
		_, _ = fmt.Fprintln(stderr, err)
		return 1
	}
	return 0
}
