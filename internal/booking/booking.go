// Package booking decides how much of a server's memory each part books
// (#1619): what it really uses at its busiest, not its memory ceiling. Add
// app, moves and previews count a server's room by it alike.
package booking

import "time"

// The rule's values (docs/superpowers/specs/2026-12-10-memory-booking-design.md).
const (
	// MinBytes is the least a part with history books.
	MinBytes = 64 << 20
	// NewMinBytes is the least a new part books from half its ceiling.
	NewMinBytes = 128 << 20
	// NoCeilingBytes is what a new part with no ceiling books.
	NoCeilingBytes = 256 << 20
	// Headroom is added to a part's busiest moment: a quarter more.
	Headroom = 1.25
	// Window is how far back a part's busiest moment is looked for.
	Window = 7 * 24 * time.Hour
	// Learning is how long a part runs before its own use is booked.
	Learning = 24 * time.Hour
	// Stale is how old a part's newest hourly row may be before its
	// samples count as stopped: the hour's row is written after the hour
	// ends, so a live part's newest is under two hours old. A part whose
	// samples stopped keeps its booking and may only rise.
	Stale = 3 * time.Hour
	// LiveWindow is how recent a memory sample must be to raise a booking at
	// once (#2034): a helper reports each few seconds.
	LiveWindow = 5 * time.Minute
	// TogetherPct is the share added on top of a server's own busiest
	// moment, when its parts count together (#2039).
	TogetherPct = 15
)

// History is what a part used over the last Window.
type History struct {
	// PeakBytes is one copy's highest memory in the window.
	PeakBytes int64
	// Span is how long the part was sampled in the window (#1723).
	Span time.Duration
}

// Book is what a part with this ceiling (0 for none) books, and why:
// "measured" from its history, once it has a day of it; else "kind" from the
// figure measured for its kind (estimate, 0 when none), "half" its ceiling,
// or "no-ceiling". It is never above the ceiling.
func Book(ceiling int64, h *History, estimate int64) (bytes int64, why string) {
	capped := func(b int64) int64 {
		if ceiling > 0 {
			return min(b, ceiling)
		}
		return b
	}
	switch {
	case h != nil && h.Span >= Learning:
		// peak × 1.25, rounded up to the next 64 MB.
		b := (h.PeakBytes*5 + 3) / 4
		b = (b + MinBytes - 1) / MinBytes * MinBytes
		return capped(max(b, MinBytes)), "measured"
	case estimate > 0:
		return capped(estimate), "kind"
	case ceiling > 0:
		return capped(max(ceiling/2, NewMinBytes)), "half"
	default:
		return NoCeilingBytes, "no-ceiling"
	}
}

// Margin is the memory a server keeps unbooked, for the system, the helper
// and builds: 1 GB or a tenth of its memory, whichever is larger.
func Margin(totalBytes int64) int64 {
	return max(1<<30, totalBytes/10)
}
