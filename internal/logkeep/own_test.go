// Tests for a program's own log (#880): whole lines kept without the
// logger's date, partial writes joined, and found again by Search.
package logkeep

import (
	"context"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func ownSearch(t *testing.T, o *Own, text string) []proto.LogLine {
	t.Helper()
	if err := o.Store.Flush(); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	p, err := o.Search(context.Background(), proto.LogQuery{From: now.Add(-time.Hour), To: now.Add(time.Hour), Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return p.Lines
}

func TestOwnKeepsALoggersLines(t *testing.T) {
	o := NewOwn(t.TempDir(), ControlServer)
	l := log.New(o, "", log.LstdFlags)
	l.Printf("Stackstead control server %s starting", "v1.6.1")
	l.Printf("Could not renew the certificate for %s: timeout\nsecond line", "a.example.com")
	got := ownSearch(t, o, "")
	var texts []string
	for _, x := range got {
		texts = append(texts, x.Text)
		if x.Container != "control server" {
			t.Fatalf("source = %q", x.Container)
		}
	}
	// Newest first; the logger's date is not part of the text.
	want := "second line|Could not renew the certificate for a.example.com: timeout|Stackstead control server v1.6.1 starting"
	if strings.Join(texts, "|") != want {
		t.Fatalf("lines = %q, want %q", texts, want)
	}
	if got := ownSearch(t, o, "renew"); len(got) != 1 || got[0].Level == "" {
		t.Fatalf("search = %+v", got)
	}
}

func TestOwnJoinsAWriteSplitInTwo(t *testing.T) {
	o := NewOwn(t.TempDir(), Helper)
	_, _ = o.Write([]byte("half of a "))
	if got := ownSearch(t, o, ""); len(got) != 0 {
		t.Fatalf("a line without its end was kept: %+v", got)
	}
	_, _ = o.Write([]byte("line\n"))
	if got := ownSearch(t, o, ""); len(got) != 1 || got[0].Text != "half of a line" {
		t.Fatalf("lines = %+v", got)
	}
}

func TestOwnAroundFindsTheLine(t *testing.T) {
	o := NewOwn(t.TempDir(), Helper)
	for _, s := range []string{"one\n", "two\n", "three\n"} {
		_, _ = o.Write([]byte(s))
	}
	hit := ownSearch(t, o, "two")
	if len(hit) != 1 {
		t.Fatalf("search = %+v", hit)
	}
	p, err := o.Around(context.Background(), hit[0].Cursor)
	if err != nil || len(p.Lines) != 3 {
		t.Fatalf("around = %+v, %v", p, err)
	}
}

// On a control server that also runs apps, the control server and its helper
// keep their logs on one machine (#1259): even under one folder, each search
// reads only its own writer's lines, and never the mixed files of 1.6.1's
// first builds.
func TestOwnWritersOnOneMachineReadOnlyTheirOwn(t *testing.T) {
	root := t.TempDir()
	control, helper := NewOwn(root, ControlServer), NewOwn(root, Helper)
	_, _ = control.Write([]byte("workspace Okafor Bakeries signed in from 203.0.113.7\n"))
	_, _ = helper.Write([]byte("Docker is not available\n"))
	_ = control.Store.Flush()
	_ = helper.Store.Flush()
	old := &Store{Root: root, DailyCap: OwnDailyCap}
	_ = old.Write("own", proto.LogLine{At: time.Now(), Text: "a mixed line from before"})
	_ = old.Flush()
	if got := ownSearch(t, helper, ""); len(got) != 1 || got[0].Text != "Docker is not available" {
		t.Fatalf("the helper's search = %+v, want only its own line", got)
	}
	if got := ownSearch(t, control, ""); len(got) != 1 || !strings.HasPrefix(got[0].Text, "workspace Okafor") {
		t.Fatalf("the control server's search = %+v, want only its own line", got)
	}
}

// The folder both writers shared in 1.6.1's first builds is removed at
// start by either of them; each writer's own folder stays (#1259). A page
// says whose log it is, so the control server can tell a helper that keeps
// its own apart from one that does not.
func TestOwnRemoveSharedAndWriter(t *testing.T) {
	root := t.TempDir()
	control := NewOwn(root, ControlServer)
	_, _ = control.Write([]byte("kept\n"))
	_ = control.Store.Flush()
	old := &Store{Root: root, DailyCap: OwnDailyCap}
	_ = old.Write("own", proto.LogLine{At: time.Now(), Text: "mixed"})
	_ = old.Flush()
	RemoveShared(root, filepath.Join(t.TempDir(), "done"))
	if _, err := os.Stat(filepath.Join(root, "own")); !os.IsNotExist(err) {
		t.Fatalf("the shared folder is still there: %v", err)
	}
	now := time.Now()
	p, err := control.Search(context.Background(), proto.LogQuery{From: now.Add(-time.Hour), To: now.Add(time.Hour)})
	if err != nil || len(p.Lines) != 1 || p.Writer != "control" {
		t.Fatalf("after removing the shared folder: %+v, %v", p, err)
	}
	if p, _ := control.Around(context.Background(), p.Lines[0].Cursor); p.Writer != "control" {
		t.Fatalf("around writer = %q", p.Writer)
	}
}

// The helper removes the shared folder as root in a folder another user owns
// (#1273 review): it never follows a link out of the log folder, whether the
// shared folder or the log folder itself is one, and it runs once.
func TestOwnRemoveSharedFollowsNoLinkAndRunsOnce(t *testing.T) {
	outside := t.TempDir()
	keep := filepath.Join(outside, "own", "keep")
	_ = os.MkdirAll(filepath.Dir(keep), 0o700)
	_ = os.WriteFile(keep, []byte("x"), 0o600)

	// The shared folder is a link to elsewhere.
	root := t.TempDir()
	_ = os.Symlink(filepath.Join(outside, "own"), filepath.Join(root, "own"))
	RemoveShared(root, filepath.Join(t.TempDir(), "done"))
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("a file the shared link points at was removed: %v", err)
	}

	// The log folder itself is a link to elsewhere.
	parent := t.TempDir()
	_ = os.Symlink(outside, filepath.Join(parent, "own-log"))
	RemoveShared(filepath.Join(parent, "own-log"), filepath.Join(t.TempDir(), "done"))
	if _, err := os.Stat(keep); err != nil {
		t.Fatalf("a file under a linked log folder was removed: %v", err)
	}

	// Once done, it is not done again.
	root = t.TempDir()
	done := filepath.Join(t.TempDir(), "done")
	_ = os.MkdirAll(filepath.Join(root, "own"), 0o700)
	RemoveShared(root, done)
	if _, err := os.Stat(filepath.Join(root, "own")); !os.IsNotExist(err) {
		t.Fatalf("the shared folder is still there: %v", err)
	}
	if _, err := os.Stat(done); err != nil {
		t.Fatalf("not marked done: %v", err)
	}
	_ = os.MkdirAll(filepath.Join(root, "own"), 0o700)
	RemoveShared(root, done)
	if _, err := os.Stat(filepath.Join(root, "own")); err != nil {
		t.Fatalf("ran again after it was done: %v", err)
	}
}
