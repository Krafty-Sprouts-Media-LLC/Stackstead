// Integration test for app terminals: a docker exec with a terminal inside a
// running copy, as the image's user, its echo read from the host, and its
// shell ended when the terminal closes. Needs Docker on Linux, like the
// driver tests.
package docker_test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestDriver_ExecTTYRunsInTheCopy(t *testing.T) {
	d, netName, run := setup(t)
	ctx := context.Background()
	s := service("svc-term-"+run, busybox, netName, run)
	s.Command = []string{"sleep", "300"}
	id, err := d.Start(ctx, s, "ss-term-"+run)
	if err != nil {
		t.Fatal(err)
	}
	if user, err := d.ImageUser(ctx, id); err != nil || user != "" {
		t.Fatalf("busybox user = %q, %v (names none, so root)", user, err)
	}
	if !d.HasPath(ctx, id, "/bin/sh") || d.HasPath(ctx, id, "/bin/bash") {
		t.Fatal("busybox has sh and no bash")
	}
	p, err := d.ExecTTY(ctx, id, "", []string{"/bin/sh"}, []string{"TERM=xterm"}, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = p.Close() }()
	read := func(want string) string {
		t.Helper()
		var got strings.Builder
		done := make(chan struct{})
		go func() {
			buf := make([]byte, 4096)
			for !strings.Contains(got.String(), want) {
				n, err := p.Read(buf)
				got.Write(buf[:n])
				if err != nil {
					break
				}
			}
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			t.Fatalf("waited for %q, got %q", want, got.String())
		}
		return got.String()
	}
	if _, err := p.Write([]byte("echo I am $(id -u)\r")); err != nil {
		t.Fatal(err)
	}
	read("I am 0")
	// The helper reads the exec's terminal through /proc as root; a test
	// run as another user (CI) cannot, so echo is checked only as root.
	asRoot := os.Geteuid() == 0
	if on, err := p.Echo(); asRoot && (err != nil || !on) {
		t.Fatalf("echo = %v, %v", on, err)
	}
	// A password prompt: whole lines, not echoed. The shell's own line
	// editor turns echo off too, but it shows keys itself.
	_, _ = p.Write([]byte("stty -echo icanon; read -r x; echo got\r"))
	time.Sleep(500 * time.Millisecond)
	if on, err := p.Echo(); asRoot && (err != nil || on) {
		t.Fatalf("at a hidden prompt, echo = %v, %v", on, err)
	}
	_, _ = p.Write([]byte("secret\r"))
	read("got")
	if err := p.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	_ = p.Close()
	// The shell has ended once the terminal closes: reading says so.
	buf := make([]byte, 64)
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, err := p.Read(buf); err != nil {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the shell still answers after Close")
		}
	}
}
