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
	files, err := w.r.runningContainer(ctx, "files")
	if err != nil {
		t.Fatal(err)
	}
	if err := w.d.Stop(ctx, files, 0); err != nil {
		t.Fatal(err)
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
	// The control server ends the move: the part runs again, the answer
	// is still a refusal, and moves still cannot arm.
	if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{}); res.OK || res.MoveQuiet.Undone || !strings.Contains(res.Message, "check that the app can write") {
		t.Fatalf("undo under a damaged lease: %+v %+v", res, res.MoveQuiet)
	}
	if err := w.r.Heal(ctx); err != nil {
		t.Fatal(err)
	}
	if !w.d.running("files") {
		t.Fatal("the held part did not run again after the undo")
	}
	if w.r.damagedWhy() == "" {
		t.Fatal("the undo cleared the damaged record; only a person may")
	}
	// The part stopping again later is a crash, not a held part.
	_ = w.d.Stop(ctx, files, 0)
	_ = w.r.Heal(ctx)
	if !w.d.running("files") {
		t.Fatal("a part was held again after the undo")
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
	// A restart after it starts clean.
	w.restart()
	if w.r.damagedWhy() != "" {
		t.Fatal("the damaged record came back after a restart")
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
	if code := MoveEnd(context.Background(), dir, strings.NewReader(""), &out, time.Now()); code != 1 || !strings.Contains(out.String(), "Restart the helper") {
		t.Fatalf("code %d: %s", code, out.String())
	}
}
