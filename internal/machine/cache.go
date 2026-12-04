package machine

import (
	"sync"
	"time"
)

// CachedFacts returns read, kept for ttl: reading the facts touches the disk
// and the host's files, and every page that shows the machine asks for them.
// now is the clock (time.Now outside tests).
func CachedFacts(read func() Facts, ttl time.Duration, now func() time.Time) func() Facts {
	var (
		mu   sync.Mutex
		at   time.Time
		kept Facts
	)
	return func() Facts {
		mu.Lock()
		defer mu.Unlock()
		if t := now(); at.IsZero() || t.Sub(at) >= ttl {
			kept, at = read(), t
		}
		return kept
	}
}
