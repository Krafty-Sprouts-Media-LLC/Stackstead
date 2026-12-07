//go:build linux

// #815, decision 0021, end to end with real Docker: the helper runs the SFTP
// container from a desired state, a client signs in with the made key, sees
// only the volume (not through a symlink to /etc, nor its own settings),
// gets no shell, its changes are told, files are made as the volume's
// owner, and turning SFTP off ends the open session.
package agent

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent/docker"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestSFTPContainer_RealDocker(t *testing.T) {
	if runtime.GOOS != "linux" || os.Geteuid() != 0 {
		t.Skip("runs on Linux as root, with Docker")
	}
	if testing.Short() {
		t.Skip("builds the helper")
	}
	ctx := context.Background()
	d, err := docker.New()
	if err != nil {
		t.Skip("Docker is not available:", err)
	}
	if err := d.Ping(ctx); err != nil {
		t.Skip("Docker is not available:", err)
	}
	if !d.HasImage(ctx, RsyncImage) {
		if err := d.Pull(ctx, RsyncImage, nil); err != nil {
			t.Skip("the SFTP image could not be downloaded:", err)
		}
	}
	// The helper's own program, as the container runs it.
	bin := filepath.Join(t.TempDir(), "agent")
	build := exec.Command("go", "build", "-o", bin, "../../cmd/agent")
	build.Env = append(os.Environ(), "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, out)
	}
	old := sftpProgram
	sftpProgram = func() (string, error) { return bin, nil }
	t.Cleanup(func() { sftpProgram = old })

	b := make([]byte, 4)
	_, _ = rand.Read(b)
	run := hex.EncodeToString(b)
	vol := "ss-vol-sftptest-" + run
	if err := d.EnsureVolume(ctx, vol, nil); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.RemoveVolume(context.Background(), vol) })
	dir, err := d.VolumeDir(ctx, vol)
	if err != nil {
		t.Fatal(err)
	}
	// The app's files belong to 1000:1000, as an app running as a user makes them.
	if err := os.WriteFile(filepath.Join(dir, "a.txt"), []byte("in the volume"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("/etc", filepath.Join(dir, "etc")); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{dir, filepath.Join(dir, "a.txt")} {
		if err := os.Chown(p, 1000, 1000); err != nil {
			t.Fatal(err)
		}
	}

	pub, priv, _ := ed25519.GenerateKey(rand.Reader)
	sshPub, _ := ssh.NewPublicKey(pub)
	signer, _ := ssh.NewSignerFromKey(priv)
	_, hostPriv, _ := ed25519.GenerateKey(rand.Reader)
	hostBlock, _ := ssh.MarshalPrivateKey(hostPriv, "")
	port := freeSFTPPort(t)
	id := "test" + run
	a := proto.SFTPAccess{ID: id, Volume: vol, Port: port, User: "web-data",
		AuthorizedKey: strings.TrimSpace(string(ssh.MarshalAuthorizedKey(sshPub))),
		HostKey:       string(pem.EncodeToMemory(hostBlock)), Until: time.Now().Add(time.Hour).Unix()}
	r, err := NewReconciler(d, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r.Logf = t.Logf
	t.Cleanup(func() { _ = d.RemoveSFTP(context.Background(), proto.SFTPContainerName(id)) })
	want := proto.Desired{Revision: 1, Volumes: []proto.Volume{{Name: vol}}, SFTP: []proto.SFTPAccess{a}}
	if err := r.Apply(ctx, want); err != nil {
		t.Fatal(err)
	}
	if st := r.SFTPStates(); len(st) != 1 || !st[0].Running {
		t.Fatalf("states %+v", st)
	}
	// As Docker runs it: read-only root, no capabilities, no new
	// privileges, the volume's owner, three mounts.
	out, err := exec.Command("docker", "inspect", "-f",
		"{{.HostConfig.ReadonlyRootfs}} {{.HostConfig.CapDrop}} {{.HostConfig.SecurityOpt}} {{.Config.User}} {{len .Mounts}} {{.HostConfig.PidsLimit}} {{.HostConfig.Privileged}}",
		proto.SFTPContainerName(id)).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "true [ALL] [no-new-privileges:true] 1000:1000 3 64 false" {
		t.Fatalf("inspect: %v %s", err, out)
	}

	var conn *ssh.Client
	cfg := &ssh.ClientConfig{User: "web-data", Auth: []ssh.AuthMethod{ssh.PublicKeys(signer)},
		HostKeyCallback: ssh.HostKeyCallback(func(_ string, _ net.Addr, k ssh.PublicKey) error {
			hs, _ := ssh.NewSignerFromKey(hostPriv)
			if string(k.Marshal()) != string(hs.PublicKey().Marshal()) {
				return fmt.Errorf("not the host key it was given")
			}
			return nil
		}), Timeout: 5 * time.Second}
	for end := time.Now().Add(30 * time.Second); ; {
		if conn, err = ssh.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port), cfg); err == nil || time.Now().After(end) {
			break
		}
		time.Sleep(300 * time.Millisecond)
	}
	if err != nil {
		t.Fatalf("sign in: %v", err)
	}
	defer func() { _ = conn.Close() }()

	// No shell, no command.
	if sess, err := conn.NewSession(); err == nil {
		if err := sess.Run("id"); err == nil {
			t.Fatal("a command ran")
		}
		_ = sess.Close()
	}
	c, err := sftp.NewClient(conn)
	if err != nil {
		t.Fatal(err)
	}
	f, err := c.Open("/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	got, _ := io.ReadAll(f)
	_ = f.Close()
	if string(got) != "in the volume" {
		t.Fatalf("read %q", got)
	}
	// Nothing outside: not through the symlink, not "..", not its settings.
	for _, p := range []string{"/etc/passwd", "/../etc/passwd", "/stackstead-sftp.json", "/../stackstead-sftp.json", "../../../proc/self/environ"} {
		if f, err := c.Open(p); err == nil {
			b, _ := io.ReadAll(f)
			_ = f.Close()
			t.Fatalf("read %s outside the volume: %q", p, b)
		}
	}
	w, err := c.Create("/new.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("from sftp"))
	_ = w.Close()
	st, err := os.Stat(filepath.Join(dir, "new.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if sys := st.Sys().(*syscall.Stat_t); sys.Uid != 1000 || sys.Gid != 1000 {
		t.Fatalf("made as %d:%d, not the volume's owner", sys.Uid, sys.Gid)
	}

	// Told: the sign-in and the change.
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if ev := r.PendingSFTP(); len(ev) >= 2 {
			break
		}
		time.Sleep(200 * time.Millisecond)
	}
	ev := r.PendingSFTP()
	var signin, change bool
	for _, e := range ev {
		signin = signin || e.Kind == "signin" && e.AccessID == id
		change = change || e.Kind == "change" && e.Op == "write" && e.Path == "/new.txt"
	}
	if !signin || !change {
		t.Fatalf("events %+v", ev)
	}

	// Turned off: the container goes, and the open session with it.
	want.Revision, want.SFTP = 2, nil
	if err := r.Apply(ctx, want); err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { _, err := c.ReadDir("/"); ended <- err }()
	select {
	case err := <-ended:
		if err == nil {
			t.Fatal("the session still answers after SFTP was turned off")
		}
	case <-time.After(15 * time.Second):
		t.Fatal("the session still hangs on after SFTP was turned off")
	}
	if _, err := ssh.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", port), cfg); err == nil {
		t.Fatal("signed in after SFTP was turned off")
	}
}

// freeSFTPPort is a port from 2222 to 2299 nothing listens on here.
func freeSFTPPort(t *testing.T) int {
	t.Helper()
	for p := proto.SFTPPortLast; p >= proto.SFTPPortFirst; p-- {
		ln, err := net.Listen("tcp", fmt.Sprintf(":%d", p))
		if err == nil {
			_ = ln.Close()
			return p
		}
	}
	t.Skip("no SFTP port is free here")
	return 0
}
