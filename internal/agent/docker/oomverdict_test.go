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
	if !oomVerdict(137, inspect, func() bool { return false }, 10, time.Millisecond) {
		t.Fatal("exit 137 marked on the third look was not called out of memory")
	}
	// The oom event alone is enough too.
	if !oomVerdict(137, func() (bool, bool) { return false, true }, func() bool { return true }, 10, time.Millisecond) {
		t.Fatal("the oom event was ignored")
	}
	// A plain failure is not asked about again.
	calls = 0
	if oomVerdict(1, func() (bool, bool) { calls++; return false, true }, func() bool { return false }, 10, time.Millisecond) || calls != 1 {
		t.Fatalf("exit 1 looked %d times, want one and no", calls)
	}
	// 137 never marked ends after its tries.
	calls = 0
	if oomVerdict(137, func() (bool, bool) { calls++; return false, true }, func() bool { return false }, 3, time.Millisecond) || calls != 4 {
		t.Fatalf("looked %d times", calls)
	}
}
