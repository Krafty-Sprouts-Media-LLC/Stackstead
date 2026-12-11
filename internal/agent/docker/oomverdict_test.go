package docker

import (
	"testing"
	"time"
)

// #1569: Docker can report exit 137 before it sets OOMKilled. The verdict
// asks again, so a mark that arrives a moment later still counts.
func TestOOMVerdictWaitsForTheMarkOn137(t *testing.T) {
	calls := 0
	inspect := func() (bool, bool) { calls++; return calls >= 3, true }
	if !oomVerdict(137, inspect, func() bool { return false }, false, 10, time.Millisecond) {
		t.Fatal("exit 137 marked on the third look was not called out of memory")
	}
	// The oom event alone is enough too.
	if !oomVerdict(137, func() (bool, bool) { return false, true }, func() bool { return true }, false, 10, time.Millisecond) {
		t.Fatal("the oom event was ignored")
	}
	// A plain failure is not asked about again.
	calls = 0
	if oomVerdict(1, func() (bool, bool) { calls++; return false, true }, func() bool { return false }, false, 10, time.Millisecond) || calls != 1 {
		t.Fatalf("exit 1 looked %d times, want one and no", calls)
	}
	// 137 never marked ends after its tries.
	calls = 0
	if oomVerdict(137, func() (bool, bool) { calls++; return false, true }, func() bool { return false }, false, 3, time.Millisecond) || calls != 4 {
		t.Fatalf("looked %d times", calls)
	}
}

// #1667: on a busy host Docker never sets OOMKilled for some kills (its
// memory event is lost when the container's cgroup goes as fast as the
// process: 1 in about 10 runs here), so no amount of asking again helps. A
// one-off with a memory cap that Stackstead did not stop itself and that
// ended with the kill signal was killed for memory.
func TestOOMVerdictCappedExit137IsMemoryEvenUnmarked(t *testing.T) {
	never := func() (bool, bool) { return false, true }
	no := func() bool { return false }
	if !oomVerdict(137, never, no, true, 3, time.Millisecond) {
		t.Fatal("a capped exit 137 that Docker never marked was not called out of memory")
	}
	if oomVerdict(137, never, no, false, 3, time.Millisecond) {
		t.Fatal("an uncapped exit 137 was called out of memory with nothing saying so")
	}
	if oomVerdict(1, never, no, true, 3, time.Millisecond) {
		t.Fatal("a capped exit 1 was called out of memory")
	}
}
