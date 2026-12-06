package proto_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Backup key generations in WAL prefixes (#251): generation 1 is today's
// prefix with nothing added, so nothing written before moves; a later one
// adds /g<n>, and the prefix alone says which key reads it.
func TestWALPrefixKeyGenerations(t *testing.T) {
	if got := proto.WALPrefixKey("db1", "0a1b", 1); got != "stackstead/wal/db1/0a1b" || got != proto.WALPrefix("db1", "0a1b") {
		t.Fatalf("generation 1 = %q", got)
	}
	g3 := proto.WALPrefixKey("db1", "0a1b", 3)
	if g3 != "stackstead/wal/db1/0a1b/g3" || proto.KeyGenOf(g3) != 3 || proto.KeyGenOf("stackstead/wal/db1/0a1b") != 1 {
		t.Fatalf("generation 3 = %q (%d)", g3, proto.KeyGenOf(g3))
	}
	for p, ok := range map[string]bool{
		"stackstead/wal/db1/0a1b":     true,
		"stackstead/wal/db1/0a1b/g2":  true,
		"stackstead/wal/db1/0a1b/g1":  false,
		"stackstead/wal/db1/0a1b/g02": false,
		"stackstead/wal/db1/0a1b/gx":  false,
		"stackstead/wal/db2/0a1b/g2":  false,
		"stackstead/wal/db1/0a1b/g2/": false,
	} {
		if proto.ValidWALPrefix(p, "db1") != ok {
			t.Errorf("ValidWALPrefix(%q) = %v", p, !ok)
		}
	}
}
