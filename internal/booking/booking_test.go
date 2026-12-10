// Tests for the rule for what one part books (#1619).
package booking

import (
	"testing"
	"time"
)

func TestBook(t *testing.T) {
	const mib = int64(1 << 20)
	const gib = int64(1 << 30)
	day := 24 * time.Hour
	cases := []struct {
		name     string
		ceiling  int64
		h        *History
		estimate int64
		want     int64
		why      string
	}{
		{"a week's peak plus a quarter, up to 64 MB", gib, &History{PeakBytes: 336 * mib, Span: 7 * day}, 0, 448 * mib, "measured"},
		{"never above the ceiling", 384 * mib, &History{PeakBytes: 380 * mib, Span: 3 * day}, 0, 384 * mib, "measured"},
		{"never under 64 MB", 512 * mib, &History{PeakBytes: mib, Span: 3 * day}, 0, 64 * mib, "measured"},
		{"under a day: its kind's figure", gib, &History{PeakBytes: 100 * mib, Span: 2 * time.Hour}, 300 * mib, 300 * mib, "kind"},
		{"no history: half its ceiling", gib, nil, 0, 512 * mib, "half"},
		{"half, at least 128 MB, at most the ceiling", 128 * mib, nil, 0, 128 * mib, "half"},
		{"no ceiling, no history", 0, nil, 0, 256 * mib, "no-ceiling"},
		{"no ceiling: no cap", 0, &History{PeakBytes: 900 * mib, Span: 7 * day}, 0, 1152 * mib, "measured"},
		{"a kind's figure is never above the ceiling", 256 * mib, nil, 300 * mib, 256 * mib, "kind"},
		{"a lowered ceiling books the ceiling, not the old peak", 256 * mib, &History{PeakBytes: 900 * mib, Span: 7 * day}, 0, 256 * mib, "measured"},
	}
	for _, c := range cases {
		got, why := Book(c.ceiling, c.h, c.estimate)
		if got != c.want || why != c.why {
			t.Errorf("%s: Book = %d MiB %q, want %d MiB %q", c.name, got/mib, why, c.want/mib, c.why)
		}
	}
}

func TestMargin(t *testing.T) {
	for _, c := range []struct{ total, want int64 }{
		{4 << 30, 1 << 30},
		{12240000000, 1224000000},
		{32 << 30, 32 << 30 / 10},
		{0, 1 << 30},
	} {
		if got := Margin(c.total); got != c.want {
			t.Errorf("Margin(%d) = %d, want %d", c.total, got, c.want)
		}
	}
}

func TestEstimate(t *testing.T) {
	if Estimate("wordpress:6-php8.3-apache", "") <= 0 {
		t.Error("WordPress has a measured figure")
	}
	if Estimate("docker.io/library/wordpress@sha256:abc", "") != Estimate("wordpress", "") {
		t.Error("a registry, a path and a digest are not part of the kind")
	}
	if Estimate("", "postgres") <= 0 {
		t.Error("PostgreSQL has a measured figure")
	}
	if Estimate("ghcr.io/x/y", "") != 0 {
		t.Error("an unknown image has no figure")
	}
	if Estimate("registry.local:5000/team/app:1", "") != 0 {
		t.Error("a registry's port is not a tag")
	}
}
