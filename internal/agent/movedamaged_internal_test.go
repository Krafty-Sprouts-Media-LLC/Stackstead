package agent

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// #1397 item 2 / #1408 item 5: a lease file that cannot be read (empty
// after a power cut) no longer stops the helper starting. What was
// stopped stays stopped, no move arms or commits, the control server's
// undo starts the parts but stays refused, and "move end" clears it.
func TestDamagedLeaseStartsTheHelperAndHoldsWhatWasStopped(t *testing.T) {
	ctx := context.Background()
	w := newLeaseWorld(t)
	// files has a volume, as a part a move stops; web, stopped too, has
	// none: a move never stops it, so it heals as always.
	des := w.r.desired
	for i := range des.Services {
		if des.Services[i].ID == "files" {
			des.Services[i].Volumes = []proto.Mount{{Volume: "uploads", Path: "/data"}}
		}
	}
	if err := saveJSON(w.dir, desiredFile, des); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"files", "web"} {
		name, err := w.r.runningContainer(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		if err := w.d.Stop(ctx, name, 0); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(w.dir, leaseFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w.restart() // fails the test if NewReconciler refuses
	if w.r.damagedWhy() == "" {
		t.Fatal("the damaged lease was not noticed")
	}
	if _, err := os.Stat(filepath.Join(w.dir, damagedLeaseFile)); err != nil {
		t.Fatalf("the damaged file was not moved aside: %v", err)
	}
	for range 2 {
		if err := w.r.Heal(ctx); err != nil {
			t.Fatal(err)
		}
	}
	if motd, _ := os.ReadFile(w.r.MotdPath); !strings.Contains(string(motd), "move end") {
		t.Fatalf("the login message is %q", motd)
	}
	if w.d.running("files") || !w.d.running("web") || !w.d.running("cache") {
		t.Fatalf("after heals: files %v web %v cache %v", w.d.running("files"), w.d.running("web"), w.d.running("cache"))
	}
	if res := w.job(proto.MoveQuietArm, proto.MoveQuietJob{App: "Shop", To: "B", From: "A", ForMs: time.Minute.Milliseconds()}); res.OK || !strings.Contains(res.Message, "could not be read") {
		t.Fatalf("arm under a damaged lease: %+v", res)
	}
	if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); res.OK || res.MoveQuiet.Committed || res.MoveQuiet.NotQuiet == "" {
		t.Fatalf("commit under a damaged lease: %+v %+v", res, res.MoveQuiet)
	}
	// The control server's undo gives nothing back: the helper cannot tell
	// whether the move committed (security review of #1526).
	if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{}); res.OK || res.MoveQuiet.Undone || !strings.Contains(res.Message, "move end") {
		t.Fatalf("undo under a damaged lease: %+v %+v", res, res.MoveQuiet)
	}
	if err := w.r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if w.d.running("files") || w.r.damagedWhy() == "" {
		t.Fatal("the control server's undo let the held part run")
	}
	// A restart keeps the safe side: the moved-aside file is the mark.
	w.restart()
	if w.r.damagedWhy() == "" {
		t.Fatal("a restart dropped the damaged record")
	}
	_ = w.r.Heal(ctx)
	if w.d.running("files") {
		t.Fatal("a restart let the held part run")
	}
	if a := w.r.EndByHand(ctx, ""); !a.OK {
		t.Fatalf("move end: %+v", a)
	}
	if w.r.damagedWhy() != "" {
		t.Fatal("move end did not clear the damaged record")
	}
	if _, err := os.Stat(filepath.Join(w.dir, damagedLeaseFile)); !os.IsNotExist(err) {
		t.Fatalf("the damaged file is still where move end looks: %v", err)
	}
	if _, err := os.Stat(w.r.MotdPath); !os.IsNotExist(err) {
		t.Fatal("the login message outlived move end")
	}
	_ = w.r.Heal(ctx)
	if !w.d.running("files") {
		t.Fatal("the held part did not run again after move end")
	}
	// A restart after it starts clean, and the control server's undo is
	// never told "given back" (review of #1526): ended by hand.
	for range 2 {
		res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{})
		if res.OK || res.MoveQuiet.Undone || res.MoveQuiet.EndedByHand == nil || !strings.Contains(res.Message, "could not give back") {
			t.Fatalf("undo after move end: %+v %+v", res, res.MoveQuiet)
		}
		w.restart()
		if w.r.damagedWhy() != "" {
			t.Fatal("the damaged record came back after a restart")
		}
	}
	// The undone move never arms again (an arm answered after its undo).
	if res := w.job(proto.MoveQuietArm, proto.MoveQuietJob{App: "Shop", To: "B", From: "A", ForMs: time.Minute.Milliseconds()}); res.OK {
		t.Fatalf("a late arm of the move ended by hand: %+v", res)
	}
	// Another move arms as before.
	q := proto.MoveQuietJob{MoveID: "m9", Op: proto.MoveQuietArm, App: "Shop", To: "B", From: "A", ForMs: time.Minute.Milliseconds()}
	if res := w.r.RunJob(ctx, proto.Job{ID: "a", Kind: proto.JobMoveQuiet, MoveQuiet: &q}); !res.OK {
		t.Fatalf("a new move cannot arm after move end: %+v", res)
	}
}

// While the record is damaged, no database user or change is made: which
// app moved is not known (review of #1526).
func TestDamagedRecordHoldsDatabaseChanges(t *testing.T) {
	w := newLeaseWorld(t)
	if err := os.WriteFile(filepath.Join(w.dir, leaseFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.restart()
	if app, _, held := w.r.underLease("any-database"); !held || app == "" {
		t.Fatal("a database change is allowed under a damaged record")
	}
}

// A damaged file of how the last move ended is the same safe side: it
// may have said "committed" (security review of #1526).
func TestDamagedEndedFileIsTheSameSafeSide(t *testing.T) {
	w := newLeaseWorld(t)
	if err := os.WriteFile(filepath.Join(w.dir, endedFile), []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.restart()
	if w.r.damagedWhy() == "" {
		t.Fatal("a damaged ended file was forgotten")
	}
	if _, err := os.Stat(filepath.Join(w.dir, damagedEndedFile)); err != nil {
		t.Fatalf("the damaged ended file was not moved aside: %v", err)
	}
	if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{}); res.OK || res.MoveQuiet.Undone {
		t.Fatalf("undo with a damaged ended file: %+v %+v", res, res.MoveQuiet)
	}
	w.restart()
	if w.r.damagedWhy() == "" {
		t.Fatal("a restart dropped the damaged ended record")
	}
	if a := w.r.EndByHand(context.Background(), ""); !a.OK {
		t.Fatalf("move end: %+v", a)
	}
	w.restart()
	if w.r.damagedWhy() != "" {
		t.Fatal("the damaged ended record came back after move end")
	}
}

// A move whose end is known here is answered as before, damaged or not.
func TestDamagedLeaseKeepsKnownEnds(t *testing.T) {
	w := newLeaseWorld(t)
	if err := saveJSON(w.dir, endedFile, leaseEnded{MoveID: "m1", Why: "committed"}); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.dir, leaseFile), []byte("{\"moveId\":"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.restart()
	if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); !res.OK || !res.MoveQuiet.Committed {
		t.Fatalf("a repeated commit of a committed move: %+v", res)
	}
	if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{}); res.OK || !res.MoveQuiet.Committed {
		t.Fatalf("an undo of a committed move: %+v", res)
	}
}

// "move end" on a damaged record says what the helper cannot give back
// and asks for "end" typed.
func TestMoveEndOnADamagedRecord(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, damagedLeaseFile), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if code := MoveEnd(context.Background(), dir, strings.NewReader("no\n"), &out, time.Now()); code != 1 || !strings.Contains(out.String(), "Nothing was changed") || !strings.Contains(out.String(), "database") {
		t.Fatalf("code %d: %s", code, out.String())
	}
	out.Reset()
	if code := MoveEnd(context.Background(), dir, strings.NewReader("end\n"), &out, time.Now()); code != 1 || !strings.Contains(out.String(), "helper is not running") {
		t.Fatalf("code %d: %s", code, out.String())
	}
	// The file itself still damaged (the helper not restarted yet).
	if err := os.WriteFile(filepath.Join(dir, leaseFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if code := MoveEnd(context.Background(), dir, strings.NewReader(""), &out, time.Now()); code != 1 || !strings.Contains(out.String(), "Nothing was changed") {
		t.Fatalf("code %d: %s", code, out.String())
	}
}

// #1527 item 5: a lease that can't be read at all (a disk error; here a
// folder where the file should be) is damaged like one that is not JSON:
// the helper starts and says so, rather than stopping.
func TestUnreadableLeaseStartsTheHelper(t *testing.T) {
	w := newLeaseWorld(t)
	if err := os.Mkdir(filepath.Join(w.dir, leaseFile), 0o700); err != nil {
		t.Fatal(err)
	}
	w.restart() // fails the test if NewReconciler refuses
	if w.r.damagedWhy() == "" {
		t.Fatal("the unreadable lease was not noticed")
	}
}

// #1527 item 3: the helper tells the control server about a damaged record,
// even with no lease of its own left.
func TestDamagedRecordIsInTheLeaseState(t *testing.T) {
	w := newLeaseWorld(t)
	if err := os.WriteFile(filepath.Join(w.dir, leaseFile), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	w.restart()
	s := w.r.LeaseState()
	if s == nil || !strings.Contains(s.Damaged, "could not be read") {
		t.Fatalf("lease state = %+v", s)
	}
	// And in every report after it, so the page follows a "move end".
	if a := w.r.Actual(context.Background()); !strings.Contains(a.MoveDamaged, "could not be read") {
		t.Fatalf("the report does not carry the damage: %q", a.MoveDamaged)
	}
}
