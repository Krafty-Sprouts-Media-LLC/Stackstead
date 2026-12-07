package databases_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
)

// #1453: the Debian release under a database, from its version(), names
// pgvector's image on the same one; others are refused.
func TestBaseOf(t *testing.T) {
	for v, want := range map[string]string{
		"PostgreSQL 18.1 (Debian 18.1-1.pgdg13+2) on x86_64-pc-linux-gnu":       "trixie",
		"PostgreSQL 17.6 (Debian 17.6-1.pgdg12+1) on aarch64-unknown-linux-gnu": "bookworm",
		"PostgreSQL 18.1 (Debian 18.1-1.pgdg14+1) on x86_64-pc-linux-gnu":       "",
		"PostgreSQL 18.1 on x86_64-pc-linux-musl, compiled by gcc":              "",
	} {
		got, err := databases.BaseOf(v)
		if got != want || (want == "") != (err != nil) {
			t.Errorf("BaseOf(%q) = %q, %v; want %q", v, got, err, want)
		}
	}
	// Its image and tag, on that release.
	d, image, tag := databases.WithPGVector(databases.Settings{Engine: databases.Postgres, Version: "17"}, "bookworm")
	if image != "pgvector/pgvector" || tag != "pg17-bookworm" || d.Base != "bookworm" || len(d.Extensions) != 1 {
		t.Fatalf("%s:%s %+v", image, tag, d)
	}
}
