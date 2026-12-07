package sftpd

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/pem"
	"io"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
)

type rig struct {
	dir, outside string
	addr         string
	cancel       context.CancelFunc
	done         chan error
	mu           sync.Mutex
	events       []Event
	key          ssh.Signer
}

func pemKey(t *testing.T) (string, ssh.Signer) {
	t.Helper()
	_, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b, err := ssh.MarshalPrivateKey(priv, "")
	if err != nil {
		t.Fatal(err)
	}
	s, err := ssh.NewSignerFromKey(priv)
	if err != nil {
		t.Fatal(err)
	}
	return string(pem.EncodeToMemory(b)), s
}

// serve runs a server on a volume next to a folder it must never reach:
// the volume has a.txt, sub/, and symlinks out (to /etc), up (to ..) and
// esc (to ../outside).
func serve(t *testing.T, cfg func(*Config, ssh.Signer)) *rig {
	t.Helper()
	base := t.TempDir()
	r := &rig{dir: filepath.Join(base, "vol"), outside: filepath.Join(base, "outside")}
	for _, d := range []string{r.dir, r.outside, filepath.Join(r.dir, "sub")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	must := func(err error) {
		if err != nil {
			t.Fatal(err)
		}
	}
	must(os.WriteFile(filepath.Join(r.dir, "a.txt"), []byte("hello"), 0o644))
	must(os.WriteFile(filepath.Join(r.outside, "secret.txt"), []byte("outside"), 0o644))
	must(os.Symlink("/etc", filepath.Join(r.dir, "out")))
	must(os.Symlink("..", filepath.Join(r.dir, "up")))
	must(os.Symlink("../outside", filepath.Join(r.dir, "esc")))
	must(os.Symlink("a.txt", filepath.Join(r.dir, "inside-link")))
	hostKey, _ := pemKey(t)
	_, clientKey := pemKey(t)
	r.key = clientKey
	c := Config{User: "web-uploads", HostKey: hostKey, AuthorizedKey: string(ssh.MarshalAuthorizedKey(clientKey.PublicKey()))}
	if cfg != nil {
		cfg(&c, clientKey)
	}
	s := &Server{Config: c, Dir: r.dir, Events: func(e Event) {
		r.mu.Lock()
		r.events = append(r.events, e)
		r.mu.Unlock()
	}}
	if err := s.Prepare(); err != nil {
		t.Fatal(err)
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	r.addr = ln.Addr().String()
	ctx, cancel := context.WithCancel(context.Background())
	r.cancel, r.done = cancel, make(chan error, 1)
	go func() { r.done <- s.Serve(ctx, ln) }()
	t.Cleanup(func() {
		cancel()
		if err := <-r.done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	return r
}

func (r *rig) dial(t *testing.T, user string, auth ssh.AuthMethod) (*ssh.Client, error) {
	t.Helper()
	return ssh.Dial("tcp", r.addr, &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{auth},
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), Timeout: 10 * time.Second}) //nolint:gosec // a test's own server
}

func (r *rig) client(t *testing.T) (*sftp.Client, *ssh.Client) {
	t.Helper()
	sc, err := r.dial(t, "web-uploads", ssh.PublicKeys(r.key))
	if err != nil {
		t.Fatal(err)
	}
	c, err := sftp.NewClient(sc)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close(); _ = sc.Close() })
	return c, sc
}

func (r *rig) seen() []Event {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Event(nil), r.events...)
}

func TestSFTP_KeySignInReadsAndWritesTheVolume(t *testing.T) {
	r := serve(t, nil)
	c, _ := r.client(t)
	f, err := c.Open("/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(f)
	_ = f.Close()
	if string(b) != "hello" {
		t.Fatalf("read %q", b)
	}
	w, err := c.Create("/sub/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("made")); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(filepath.Join(r.dir, "sub", "new.txt")); string(got) != "made" {
		t.Fatalf("written %q", got)
	}
	if err := c.Mkdir("/made"); err != nil {
		t.Fatal(err)
	}
	if err := c.Rename("/made", "/renamed"); err != nil {
		t.Fatal(err)
	}
	if err := c.RemoveDirectory("/renamed"); err != nil {
		t.Fatal(err)
	}
	if err := c.Remove("/sub/new.txt"); err != nil {
		t.Fatal(err)
	}
	// A link that stays inside works.
	if f, err := c.Open("/inside-link"); err != nil {
		t.Fatalf("a link inside the volume: %v", err)
	} else {
		_ = f.Close()
	}
	list, err := c.ReadDir("/")
	if err != nil || len(list) == 0 {
		t.Fatalf("list: %v %v", list, err)
	}
	_ = c.Close()
	ev := r.seen()
	var ops []string
	signins := 0
	for _, e := range ev {
		switch e.Kind {
		case EventSignIn:
			signins++
			if e.Remote != "127.0.0.1" {
				t.Fatalf("sign-in from %q", e.Remote)
			}
		case EventChange:
			ops = append(ops, e.Op+" "+e.Path+" "+e.To)
		}
	}
	want := []string{"write /sub/new.txt ", "mkdir /made ", "rename /made /renamed", "rmdir /renamed ", "delete /sub/new.txt "}
	if signins != 1 || strings.Join(ops, "|") != strings.Join(want, "|") {
		t.Fatalf("events: %d sign-ins, changes %q", signins, ops)
	}
}

// Nothing outside the volume can be reached: not by "..", an absolute
// path, or any symlink in the volume, for reading, writing, listing or
// renaming; and no link can be made.
func TestSFTP_CannotLeaveTheVolume(t *testing.T) {
	r := serve(t, nil)
	c, _ := r.client(t)
	for _, p := range []string{"/../outside/secret.txt", "../outside/secret.txt", "/etc/passwd", "/out/passwd", "/up/outside/secret.txt",
		"/esc/secret.txt", "/sub/../../outside/secret.txt", "out/hostname"} {
		if f, err := c.Open(p); err == nil {
			b, _ := io.ReadAll(f)
			_ = f.Close()
			t.Fatalf("read %s: %q", p, b)
		}
	}
	for _, p := range []string{"/out", "/up", "/esc", "/.."} {
		if list, err := c.ReadDir(p); err == nil && p != "/.." {
			t.Fatalf("listed %s: %d entries", p, len(list))
		} else if p == "/.." && err == nil {
			// "/.." is the volume's top again: it must list the volume, not its parent.
			for _, fi := range list {
				if fi.Name() == "outside" || fi.Name() == "vol" {
					t.Fatalf("/.. listed the parent: %s", fi.Name())
				}
			}
		}
	}
	for _, p := range []string{"/esc/new.txt", "/up/outside/new.txt", "/../outside/new.txt", "/out/stackstead-test"} {
		if w, err := c.Create(p); err == nil {
			_, _ = w.Write([]byte("x"))
			_ = w.Close()
			if _, err := os.Stat(filepath.Join(r.outside, "new.txt")); err == nil {
				t.Fatalf("wrote outside through %s", p)
			}
		}
	}
	if _, err := os.Stat(filepath.Join(r.outside, "new.txt")); err == nil {
		t.Fatal("a file was made outside the volume")
	}
	if err := c.Rename("/a.txt", "/esc/moved.txt"); err == nil {
		t.Fatal("renamed a file out of the volume")
	}
	if err := c.Rename("/esc/secret.txt", "/stolen.txt"); err == nil {
		t.Fatal("renamed a file into the volume from outside")
	}
	if err := c.Mkdir("/esc/made"); err == nil {
		t.Fatal("made a folder outside")
	}
	if err := c.Remove("/esc/secret.txt"); err == nil {
		t.Fatal("deleted a file outside")
	}
	if err := c.Chmod("/esc/secret.txt", 0o777); err == nil {
		t.Fatal("changed rights outside")
	}
	if err := c.Symlink("/etc/passwd", "/link"); err == nil {
		t.Fatal("made a symlink")
	}
	if err := c.Link("/a.txt", "/hard"); err == nil {
		t.Fatal("made a hard link")
	}
	if _, err := c.ReadLink("/out"); err == nil {
		t.Fatal("read where a link points")
	}
	if b, _ := os.ReadFile(filepath.Join(r.outside, "secret.txt")); string(b) != "outside" {
		t.Fatalf("the outside file changed: %q", b)
	}
	st, _ := os.Stat(filepath.Join(r.outside, "secret.txt"))
	if st.Mode().Perm() != 0o644 {
		t.Fatalf("outside rights changed: %v", st.Mode())
	}
}

// Only SFTP: no shell, no command, no forwarding either way.
func TestSFTP_NoShellCommandOrForwarding(t *testing.T) {
	r := serve(t, nil)
	_, sc := r.client(t)
	sess, err := sc.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.Shell(); err == nil {
		t.Fatal("a shell was started")
	}
	_ = sess.Close()
	sess, err = sc.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if out, err := sess.CombinedOutput("id"); err == nil {
		t.Fatalf("a command ran: %q", out)
	}
	sess, err = sc.NewSession()
	if err != nil {
		t.Fatal(err)
	}
	if err := sess.RequestPty("xterm", 24, 80, ssh.TerminalModes{}); err == nil {
		t.Fatal("a terminal was given")
	}
	_ = sess.Close()
	if conn, err := sc.Dial("tcp", r.addr); err == nil {
		_ = conn.Close()
		t.Fatal("forwarded a connection out")
	}
	if ln, err := sc.Listen("tcp", "127.0.0.1:0"); err == nil {
		_ = ln.Close()
		t.Fatal("forwarded a port in")
	}
}

// A read-only volume refuses every change, and stays as it was.
func TestSFTP_ReadOnlyRefusesWrites(t *testing.T) {
	r := serve(t, func(c *Config, _ ssh.Signer) { c.ReadOnly = true })
	c, _ := r.client(t)
	if f, err := c.Open("/a.txt"); err != nil {
		t.Fatalf("reading a read-only volume: %v", err)
	} else {
		_ = f.Close()
	}
	if w, err := c.Create("/new.txt"); err == nil {
		_ = w.Close()
		t.Fatal("made a file")
	}
	if w, err := c.OpenFile("/a.txt", os.O_WRONLY); err == nil {
		_, _ = w.Write([]byte("x"))
		_ = w.Close()
		t.Fatal("opened a file for writing")
	}
	for name, err := range map[string]error{
		"mkdir":    c.Mkdir("/d"),
		"rename":   c.Rename("/a.txt", "/b.txt"),
		"remove":   c.Remove("/a.txt"),
		"rmdir":    c.RemoveDirectory("/sub"),
		"chmod":    c.Chmod("/a.txt", 0o600),
		"truncate": c.Truncate("/a.txt", 0),
		"chtimes":  c.Chtimes("/a.txt", time.Now(), time.Now()),
	} {
		if err == nil {
			t.Fatalf("%s was allowed", name)
		}
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, "a.txt")); string(b) != "hello" {
		t.Fatalf("a.txt is %q", b)
	}
	for _, e := range r.seen() {
		if e.Kind == EventChange {
			t.Fatalf("a change was recorded: %+v", e)
		}
	}
}

// A wrong key, the right key with another user, or a wrong password is
// refused, and each refusal is told.
func TestSFTP_WrongSignInIsRefused(t *testing.T) {
	r := serve(t, nil)
	_, other := pemKey(t)
	if sc, err := r.dial(t, "web-uploads", ssh.PublicKeys(other)); err == nil {
		_ = sc.Close()
		t.Fatal("a wrong key signed in")
	}
	if sc, err := r.dial(t, "root", ssh.PublicKeys(r.key)); err == nil {
		_ = sc.Close()
		t.Fatal("the right key signed in as another user")
	}
	if sc, err := r.dial(t, "web-uploads", ssh.Password("guess")); err == nil {
		_ = sc.Close()
		t.Fatal("a password signed in where only the key may")
	}
	refused := 0
	for _, e := range r.seen() {
		switch e.Kind {
		case EventRefused:
			refused++
		case EventSignIn:
			t.Fatalf("a sign-in was recorded: %+v", e)
		}
	}
	if refused < 2 {
		t.Fatalf("%d refusals told", refused)
	}

	hash, err := bcrypt.GenerateFromPassword([]byte("right-password-24-chars!"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	p := serve(t, func(c *Config, _ ssh.Signer) { c.AuthorizedKey, c.PasswordHash = "", string(hash) })
	if sc, err := p.dial(t, "web-uploads", ssh.Password("wrong")); err == nil {
		_ = sc.Close()
		t.Fatal("a wrong password signed in")
	}
	if sc, err := p.dial(t, "web-uploads", ssh.PublicKeys(p.key)); err == nil {
		_ = sc.Close()
		t.Fatal("a key signed in where only the password may")
	}
	sc, err := p.dial(t, "web-uploads", ssh.Password("right-password-24-chars!"))
	if err != nil {
		t.Fatalf("the right password: %v", err)
	}
	_ = sc.Close()
}

// Turning SFTP off (the server stopping) ends an open session at once.
func TestSFTP_TurningOffEndsSessions(t *testing.T) {
	r := serve(t, nil)
	c, _ := r.client(t)
	if _, err := c.Stat("/a.txt"); err != nil {
		t.Fatal(err)
	}
	r.cancel()
	select {
	case err := <-r.done:
		r.done <- err
		if err != nil {
			t.Fatalf("serve: %v", err)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("the server did not stop")
	}
	if _, err := c.Stat("/a.txt"); err == nil {
		t.Fatal("the session went on after SFTP was turned off")
	}
	if _, err := r.dial(t, "web-uploads", ssh.PublicKeys(r.key)); err == nil {
		t.Fatal("a new sign-in was taken after SFTP was turned off")
	}
}

func TestSFTP_SettingsNeedOneWayIn(t *testing.T) {
	host, k := pemKey(t)
	key := string(ssh.MarshalAuthorizedKey(k.PublicKey()))
	for _, c := range []Config{
		{User: "u", HostKey: host},
		{User: "u", HostKey: host, AuthorizedKey: key, PasswordHash: "$2a$x"},
		{HostKey: host, AuthorizedKey: key},
		{User: "u", HostKey: "nope", AuthorizedKey: key},
	} {
		s := &Server{Config: c, Dir: t.TempDir()}
		if err := s.Prepare(); err == nil {
			t.Fatalf("%+v was taken", c)
		}
	}
}

// #815 review: a write is told as soon as it starts, so one cut off before
// its file is closed is still told; and a path too long to tell is refused.
func TestSFTP_WriteIsToldBeforeClose(t *testing.T) {
	r := serve(t, nil)
	c, _ := r.client(t)
	f, err := c.OpenFile("/early.txt", os.O_WRONLY|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	told := false
	for !told && time.Now().Before(deadline) {
		for _, e := range r.seen() {
			told = told || e.Kind == EventChange && e.Op == "write" && e.Path == "/early.txt"
		}
		time.Sleep(20 * time.Millisecond)
	}
	if !told {
		t.Fatalf("an open write was not told: %+v", r.seen())
	}
	_ = f.Close()
	n := 0
	for _, e := range r.seen() {
		if e.Op == "write" && e.Path == "/early.txt" {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("told %d times", n)
	}
	long := "/" + strings.Repeat("d", MaxPath)
	if err := c.Mkdir(long); err == nil {
		t.Fatal("a path over MaxPath was taken")
	}
}

// SFTP never fills the server's disk: a write that would leave less than
// keepFree free is refused, checked on each write of an open file (one
// handle can write many gigabytes), and a file is not even opened for
// writing when the disk is already that full (#1474 review).
func TestSFTP_RefusesWritesThatWouldFillTheDisk(t *testing.T) {
	// The disk has keepFree and 5000 bytes free, less whatever the file
	// being written already holds.
	var free atomic.Int64
	free.Store(keepFree + 5000)
	old := freeSpace
	freeSpace = func(f *os.File) (int64, error) {
		st, err := f.Stat()
		if err != nil {
			return 0, err
		}
		return free.Load() - st.Size(), nil
	}
	t.Cleanup(func() { freeSpace = old })
	r := serve(t, nil)
	c, _ := r.client(t)
	f, err := c.OpenFile("/big.bin", os.O_WRONLY|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	chunk := bytes.Repeat([]byte("x"), 2000)
	for i := range 2 {
		if _, err := f.Write(chunk); err != nil {
			t.Fatalf("write %d, with room: %v", i, err)
		}
	}
	if _, err := f.Write(chunk); err == nil || !strings.Contains(err.Error(), "free") {
		t.Fatalf("the write that would leave less than keepFree was taken: %v", err)
	}
	// Writing over bytes already there adds nothing, so it is taken.
	if _, err := f.WriteAt([]byte("y"), 0); err != nil {
		t.Fatalf("overwriting in place: %v", err)
	}
	_ = f.Close()
	if st, err := os.Stat(filepath.Join(r.dir, "big.bin")); err != nil || st.Size() != 4000 {
		t.Fatalf("the file holds %v bytes (%v), not the 4000 that had room", st.Size(), err)
	}
	// Already too full: nothing is made or emptied.
	free.Store(keepFree - 1)
	if _, err := c.OpenFile("/other.bin", os.O_WRONLY|os.O_CREATE); err == nil {
		t.Fatal("a file was opened for writing on a full disk")
	}
	if _, err := c.OpenFile("/a.txt", os.O_WRONLY|os.O_TRUNC); err == nil {
		t.Fatal("a file was emptied on a full disk")
	}
	if b, _ := os.ReadFile(filepath.Join(r.dir, "a.txt")); string(b) != "hello" {
		t.Fatalf("a.txt is now %q", b)
	}
	if _, err := os.Stat(filepath.Join(r.dir, "other.bin")); err == nil {
		t.Fatal("other.bin was made on a full disk")
	}
}

// diskFree reads the real disk.
func TestDiskFree_ReadsTheDisk(t *testing.T) {
	f, err := os.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	if n, err := diskFree(f); err != nil || n <= 0 {
		t.Fatalf("free %d, %v", n, err)
	}
}

// stubDisk makes freeSpace read a base less what the files in dir take on
// disk (their blocks), so a file made long and empty costs nothing until
// it is filled, as on a real disk. room sets the base so that n bytes more
// than keepFree are free now.
func stubDisk(t *testing.T, dir string) (room func(n int64)) {
	t.Helper()
	used := func() int64 {
		var n int64
		_ = filepath.WalkDir(dir, func(_ string, d fs.DirEntry, err error) error {
			if err != nil || !d.Type().IsRegular() {
				return err
			}
			if info, err := d.Info(); err == nil {
				if st, ok := info.Sys().(*syscall.Stat_t); ok {
					n += int64(st.Blocks) * 512
				}
			}
			return nil
		})
		return n
	}
	var base atomic.Int64
	old := freeSpace
	freeSpace = func(*os.File) (int64, error) { return base.Load() - used(), nil }
	t.Cleanup(func() { freeSpace = old })
	return func(n int64) { base.Store(keepFree + n + used()) }
}

// A file made long and empty first, by setstat or by a write far past its
// end, is still checked as it is filled; and two files written at once are
// each checked against what the other took (owner's round 2 of #1474).
func TestSFTP_FillingAFileMadeLongFirstIsChecked(t *testing.T) {
	r := serve(t, nil)
	room := stubDisk(t, r.dir)
	c, _ := r.client(t)
	room(20000)

	// setstat to a larger size is checked as if it were written.
	if err := os.WriteFile(filepath.Join(r.dir, "long.bin"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := c.Truncate("/long.bin", 1<<20); err == nil {
		t.Fatal("a file was made 1 MiB long with 20,000 bytes of room")
	}
	if st, _ := os.Stat(filepath.Join(r.dir, "long.bin")); st.Size() != 0 {
		t.Fatalf("the refused setstat changed the size to %d", st.Size())
	}

	// A far write, then the gap below it filled: each fill is checked.
	f, err := c.OpenFile("/far.bin", os.O_WRONLY|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("z"), 1<<20); err != nil {
		t.Fatalf("one byte far out: %v", err)
	}
	room(12000) // room for one 8000-byte fill, not two
	chunk := bytes.Repeat([]byte("x"), 8000)
	if _, err := f.WriteAt(chunk, 0); err != nil {
		t.Fatalf("the first fill, with room: %v", err)
	}
	if _, err := f.WriteAt(chunk, 8000); err == nil {
		t.Fatal("filling the gap past the margin was taken")
	}
	_ = f.Close()
	_ = c.Remove("/far.bin")

	// Two handles at once: the second's writes count against the first's.
	room(20000) // room for two 8000-byte writes, not three
	a, err := c.OpenFile("/a.bin", os.O_WRONLY|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	b, err := c.OpenFile("/b.bin", os.O_WRONLY|os.O_CREATE)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(chunk); err != nil {
		t.Fatal(err)
	}
	if _, err := b.Write(chunk); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Write(chunk); err == nil {
		t.Fatal("two handles together passed the margin")
	}
	_ = a.Close()
	_ = b.Close()
}

// Append works: each write goes at the end (Go's WriteAt refuses a file
// opened O_APPEND, so the program does not open it so).
func TestSFTP_AppendWritesAtTheEnd(t *testing.T) {
	r := serve(t, nil)
	c, _ := r.client(t)
	f, err := c.OpenFile("/a.txt", os.O_WRONLY|os.O_APPEND)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.Write([]byte(" world")); err != nil {
		t.Fatalf("append: %v", err)
	}
	if _, err := f.Write([]byte("!")); err != nil {
		t.Fatalf("second append: %v", err)
	}
	_ = f.Close()
	if b, _ := os.ReadFile(filepath.Join(r.dir, "a.txt")); string(b) != "hello world!" {
		t.Fatalf("a.txt is %q", b)
	}
}
