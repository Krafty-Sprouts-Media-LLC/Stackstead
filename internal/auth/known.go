// Known addresses: where each account has signed in successfully before. The
// per-account sign-in cap does not apply on those addresses, so someone
// guessing from elsewhere cannot lock the owner out of their own network.
// Those addresses still get the stricter per-address limit.
package auth

import (
	"sync"
	"time"
)

// KnownAddresses remembers recent successful sign-in addresses per account.
// It lives in memory: a restart forgets it, which only means the per-account
// cap applies everywhere until the next successful sign-in.
type KnownAddresses struct {
	mu   sync.Mutex
	ttl  time.Duration
	max  int
	now  func() time.Time
	seen map[string]map[string]time.Time
}

// NewKnownAddresses keeps up to max addresses per account, each for ttl after
// its last successful sign-in.
func NewKnownAddresses(ttl time.Duration, max int, now func() time.Time) *KnownAddresses {
	return &KnownAddresses{ttl: ttl, max: max, now: now, seen: map[string]map[string]time.Time{}}
}

// Remember records a successful sign-in for account from addr.
func (k *KnownAddresses) Remember(account, addr string) {
	k.mu.Lock()
	defer k.mu.Unlock()
	m := k.prune(account)
	if m == nil {
		m = map[string]time.Time{}
		k.seen[account] = m
	}
	m[addr] = k.now()
	for len(m) > k.max { // drop the oldest
		var oldest string
		for a, t := range m {
			if oldest == "" || t.Before(m[oldest]) {
				oldest = a
			}
		}
		delete(m, oldest)
	}
}

// Known reports whether account signed in successfully from addr recently.
func (k *KnownAddresses) Known(account, addr string) bool {
	k.mu.Lock()
	defer k.mu.Unlock()
	_, ok := k.prune(account)[addr]
	return ok
}

func (k *KnownAddresses) prune(account string) map[string]time.Time {
	m := k.seen[account]
	cut := k.now().Add(-k.ttl)
	for a, t := range m {
		if !t.After(cut) {
			delete(m, a)
		}
	}
	if len(m) == 0 {
		delete(k.seen, account)
		return nil
	}
	return m
}
