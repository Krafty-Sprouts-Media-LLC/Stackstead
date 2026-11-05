// Attempt limiter: caps sign-in and two-step attempts per key within a window.
// Each attempt is reserved atomically before the check runs, so simultaneous
// requests cannot slip past the limit; a success clears the key.
package auth

import (
	"sync"
	"time"
)

// Limiter counts attempts per key within a sliding window.
type Limiter struct {
	mu       sync.Mutex
	max      int
	window   time.Duration
	now      func() time.Time
	attempts map[string][]time.Time
}

// NewLimiter allows at most max attempts per key within window.
func NewLimiter(max int, window time.Duration, now func() time.Time) *Limiter {
	return &Limiter{max: max, window: window, now: now, attempts: map[string][]time.Time{}}
}

func (l *Limiter) recent(key string) []time.Time {
	cut := l.now().Add(-l.window)
	kept := l.attempts[key][:0]
	for _, t := range l.attempts[key] {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	if len(kept) == 0 {
		delete(l.attempts, key)
		return nil
	}
	l.attempts[key] = kept
	return kept
}

// Attempt reserves one attempt for key and reports whether it is allowed.
func (l *Limiter) Attempt(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.recent(key)
	if len(r) >= l.max {
		return false
	}
	l.attempts[key] = append(r, l.now())
	return true
}

// Reset clears key after a successful attempt.
func (l *Limiter) Reset(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	delete(l.attempts, key)
}
