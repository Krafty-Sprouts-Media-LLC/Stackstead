// Tests for what a helper reports about a copy that stopped (#960): its last
// lines, cut to the limits, whether it exited on its own or was replaced.
package agent_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// A copy that exits keeps its last lines and how it ended.
func TestExitedCopyKeepsItsLastLines(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	f.mu.Lock()
	f.containers[name].State, f.containers[name].ExitCode = "exited", 3
	f.said = map[string][]string{name: {"starting", "Error: P1001 cannot reach the database", "migrate failed, exiting"}}
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := r.TakeStopped()
	if len(got) != 1 || got[0].ServiceID != web.ID || got[0].Container != name || got[0].Replaced ||
		got[0].ExitCode == nil || *got[0].ExitCode != 3 || len(got[0].Lines) != 3 || got[0].Lines[2].Text != "migrate failed, exiting" {
		t.Fatalf("stopped = %+v, want the exited copy with its 3 lines and exit code 3", got)
	}
	if again := r.TakeStopped(); len(again) != 0 {
		t.Fatalf("taken twice: %+v", again)
	}
}

// A copy replaced by a new version keeps its lines too, marked replaced, with no exit code.
func TestReplacedCopyKeepsItsLastLines(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	v1 := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, v1)); err != nil {
		t.Fatal(err)
	}
	old := proto.ContainerName(v1, 1)
	v2 := svc("aaaaaaaa-0000", "web:v2", 1)
	if err := r.Apply(context.Background(), desired(2, v2)); err != nil {
		t.Fatal(err)
	}
	got := r.TakeStopped()
	if len(got) != 1 || got[0].Container != old || !got[0].Replaced || got[0].ExitCode != nil {
		t.Fatalf("stopped = %+v, want the old copy %s, replaced, no exit code", got, old)
	}
}

// A copy a deploy replaced that wrote nothing is still reported, replaced and
// with no lines, so Logs can say where it stopped (#1786).
func TestReplacedCopyThatWroteNothingIsReported(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	v1 := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, v1)); err != nil {
		t.Fatal(err)
	}
	old := proto.ContainerName(v1, 1)
	f.mu.Lock()
	f.said = map[string][]string{old: {}}
	f.mu.Unlock()
	if err := r.Apply(context.Background(), desired(2, svc("aaaaaaaa-0000", "web:v2", 1))); err != nil {
		t.Fatal(err)
	}
	got := r.TakeStopped()
	if len(got) != 1 || got[0].Container != old || !got[0].Replaced || len(got[0].Lines) != 0 {
		t.Fatalf("stopped = %+v, want the old copy %s, replaced, with no lines", got, old)
	}
}

// A long log is cut to the newest lines and bytes: a crash loop cannot send or store more.
func TestStoppedCopyLinesAreCut(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	var many []string
	for i := 0; i < 5000; i++ {
		many = append(many, fmt.Sprintf("line %04d %s", i, strings.Repeat("x", 100)))
	}
	f.mu.Lock()
	f.containers[name].State = "exited"
	f.said = map[string][]string{name: many}
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := r.TakeStopped()
	if len(got) != 1 {
		t.Fatalf("stopped = %d copies, want 1", len(got))
	}
	ls := got[0].Lines
	bytes := 0
	for _, l := range ls {
		bytes += len(l.Text)
	}
	if len(ls) > proto.StoppedCopyMaxLines || bytes > proto.StoppedCopyMaxBytes || !strings.HasPrefix(ls[len(ls)-1].Text, "line 4999") {
		t.Fatalf("%d lines, %d bytes, last %q: want the newest lines within %d lines and %d bytes",
			len(ls), bytes, ls[len(ls)-1].Text, proto.StoppedCopyMaxLines, proto.StoppedCopyMaxBytes)
	}
}

// A copy that wrote nothing keeps nothing, and a sample carries a bounded number.
func TestStoppedCopiesPerSampleAreBounded(t *testing.T) {
	f := newFakeDocker()
	r := newReconciler(t, f, t.TempDir())
	var all []proto.DesiredService
	for i := 0; i < 12; i++ {
		all = append(all, svc(fmt.Sprintf("aaaaaaaa-%04d", i), "web:v1", 1))
	}
	if err := r.Apply(context.Background(), desired(1, all...)); err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(context.Background(), desired(2)); err != nil { // every part removed
		t.Fatal(err)
	}
	first, second := r.TakeStopped(), r.TakeStopped()
	if len(first) != 8 || len(second) != 4 {
		t.Fatalf("samples carried %d then %d stopped copies, want 8 then 4", len(first), len(second))
	}
}

// tailDocker is the fake Docker with Docker's tail read: a stopped copy is
// read through it, asking for only the lines kept (#1008 review).
type tailDocker struct {
	*fakeDocker
	asked []int
}

func (t *tailDocker) LogsTail(ctx context.Context, id string, n int) (<-chan proto.LogLine, error) {
	t.mu.Lock()
	t.asked = append(t.asked, n)
	t.mu.Unlock()
	out := make(chan proto.LogLine, 1)
	out <- proto.LogLine{Text: "the last line"}
	close(out)
	return out, nil
}

func TestStoppedCopyReadsOnlyItsTail(t *testing.T) {
	f := &tailDocker{fakeDocker: newFakeDocker()}
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	web := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, web)); err != nil {
		t.Fatal(err)
	}
	name := proto.ContainerName(web, 1)
	f.mu.Lock()
	f.containers[name].State, f.containers[name].ExitCode = "exited", 1
	f.mu.Unlock()
	if err := r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := r.TakeStopped()
	if len(f.asked) != 1 || f.asked[0] != proto.StoppedCopyMaxLines {
		t.Fatalf("tail asked for %v; want once, %d lines", f.asked, proto.StoppedCopyMaxLines)
	}
	if len(got) != 1 || len(got[0].Lines) != 1 || got[0].Lines[0].Text != "the last line" {
		t.Fatalf("stopped = %+v", got)
	}
}

// hangDocker is the fake Docker whose tail read never answers until it is cut off.
type hangDocker struct{ *fakeDocker }

func (h *hangDocker) LogsTail(ctx context.Context, id string, n int) (<-chan proto.LogLine, error) {
	out := make(chan proto.LogLine)
	go func() { <-ctx.Done(); close(out) }()
	return out, nil
}

// A log read that runs out of time says nothing about the copy: it is not a replaced copy that
// "wrote nothing" (#1786 review).
func TestReplacedCopyWhoseLogReadTimedOutIsNotReported(t *testing.T) {
	f := &hangDocker{fakeDocker: newFakeDocker()}
	r, err := agent.NewReconciler(f, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	v1 := svc("aaaaaaaa-0000", "web:v1", 1)
	if err := r.Apply(context.Background(), desired(1, v1)); err != nil {
		t.Fatal(err)
	}
	if err := r.Apply(context.Background(), desired(2, svc("aaaaaaaa-0000", "web:v2", 1))); err != nil {
		t.Fatal(err)
	}
	if got := r.TakeStopped(); len(got) != 0 {
		t.Fatalf("stopped = %+v, want nothing for a read that timed out", got)
	}
}
