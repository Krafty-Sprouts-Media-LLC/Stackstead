package proto

import "testing"

// #1494: marking a database part as Stackstead's own changes no version, so
// no database restarts when the control server starts sending the mark.
func TestManagedDatabaseChangesNoVersion(t *testing.T) {
	s := DesiredService{ID: "a1b2c3d4-0000-0000-0000-000000000001", Name: "db", Image: "pgvector/pgvector:pg18"}
	before := SpecHash(s)
	s.ManagedDatabase = true
	if got := SpecHash(s); got != before {
		t.Fatalf("hash %s, want %s", got, before)
	}
}
