// The machine's facts are read at most once in ten seconds (#827).
package machine

import (
	"sync"
	"testing"
	"time"
)

// The facts are read at most once in ten seconds, however many pages ask
// (#827): reading them touches the disk and the host's files.
func TestCachedFactsReadsOnceInTenSeconds(t *testing.T) {
	reads := 0
	now := time.Unix(1000, 0)
	f := CachedFacts(func() Facts { reads++; return Facts{CPUCount: reads} }, 10*time.Second, func() time.Time { return now })
	first, second := f(), f()
	if first.CPUCount != 1 || second.CPUCount != 1 || reads != 1 {
		t.Fatalf("reads = %d", reads)
	}
	now = now.Add(9 * time.Second)
	if f(); reads != 1 {
		t.Fatalf("read again within ten seconds: %d", reads)
	}
	now = now.Add(2 * time.Second)
	if got := f().CPUCount; got != 2 || reads != 2 {
		t.Fatalf("after ten seconds: %d, %d reads", got, reads)
	}
	// Many pages at once, the facts gone stale: read once.
	now = now.Add(time.Minute)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() { f() })
	}
	wg.Wait()
	if reads != 3 {
		t.Fatalf("reads = %d", reads)
	}
}
