package proto_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// A helper runs WAL-G only on a generation's own place under its database.
func TestValidWALPrefix(t *testing.T) {
	db := "01a21991-82f5-7eb7-9a68-2b5c6a9e96c8"
	gen := "01a21991-8302-7eea-a3bc-16fd793a1484"
	if p := proto.WALPrefix(db, gen); p != "stackstead/wal/"+db+"/"+gen || !proto.ValidWALPrefix(p, db) {
		t.Fatalf("prefix %s", p)
	}
	for _, bad := range []struct{ prefix, db string }{
		{"stackstead/wal/" + db + "/" + gen, "01a21991-0000-7eb7-9a68-2b5c6a9e96c8"},
		{"stackstead/wal/" + db, db},
		{"stackstead/wal/" + db + "/", db},
		{"stackstead/wal/" + db + "/" + gen + "/x", db},
		{"stackstead/wal/" + db + "/../" + gen, db},
		{"other/wal/" + db + "/" + gen, db},
		{"stackstead/wal/../x/" + gen, "../x"},
	} {
		if proto.ValidWALPrefix(bad.prefix, bad.db) {
			t.Errorf("%q for %q passed", bad.prefix, bad.db)
		}
	}
}

// The last file a restore replays is a WAL segment: a backup label names
// its segment; a history file or a partial segment names none.
func TestWALSegmentOf(t *testing.T) {
	for f, want := range map[string]string{
		"000000010000000000000009":                 "000000010000000000000009",
		"000000010000000000000002.00000028.backup": "000000010000000000000002",
		"00000002.history":                         "",
		"000000010000000000000003.partial":         "",
		"00000001000000000000000g":                 "",
		"../000000010000000000000009":              "",
	} {
		if got := proto.WALSegmentOf(f); got != want {
			t.Errorf("WALSegmentOf(%q) = %q, want %q", f, got, want)
		}
	}
	if proto.ValidWALSegment("000000010000000000000009\n") {
		t.Error("a name with a line break was taken")
	}
}
