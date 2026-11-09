// Tests for the builder's own settings file: the clean-up rules BuildKit
// follows come from the server's build limits, and BuildKit can read them.
package agent

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestBuilderConfig_GCFromLimits(t *testing.T) {
	const gib = int64(1) << 30
	text := builderConfig(proto.BuildLimits{CPU: 8, MemoryBytes: 12 * gib, CacheBytes: 32 * gib, Slots: 3})

	// The whole file, as BuildKit reads it: clean-up on, then two rules in
	// order. The first removes what nothing used for 14 days, the second
	// removes the oldest until the cache fits its cap and a fifth of the disk
	// is free. (The Docker test starts a real BuildKit with this file.)
	want := `# Written by the Stackstead helper. Changes here are overwritten.
[worker.oci]
  gc = true

  [[worker.oci.gcpolicy]]
    all = true
    keepDuration = "336h"

  [[worker.oci.gcpolicy]]
    all = true
    maxUsedSpace = "34359738368"
    minFreeSpace = "20%"
`
	if text != want {
		t.Fatalf("settings:\n%s\nwant:\n%s", text, want)
	}

	// Another cache size gives other settings, so the builder is recreated.
	other := builderConfig(proto.BuildLimits{CPU: 8, MemoryBytes: 12 * gib, CacheBytes: 20 * gib, Slots: 3})
	if other == text || !strings.Contains(other, `maxUsedSpace = "21474836480"`) {
		t.Fatalf("20 GiB of cache gives:\n%s", other)
	}
	// Memory, CPUs and slots are not BuildKit settings.
	same := builderConfig(proto.BuildLimits{CPU: 2, MemoryBytes: 4 * gib, CacheBytes: 32 * gib, Slots: 1})
	if same != text {
		t.Fatalf("the settings changed with a limit BuildKit does not read:\n%s", same)
	}
}

func TestBuilder_SizeWords(t *testing.T) {
	const gib = int64(1) << 30
	for bytes, want := range map[int64]string{12 * gib: "12 GB", 14 * gib / 10: "1.4 GB", gib / 2: "0.5 GB", 31 * gib: "31 GB", 0: "0 GB"} {
		if got := sizeWords(bytes); got != want {
			t.Errorf("sizeWords(%d) = %q, want %q", bytes, got, want)
		}
	}
}
