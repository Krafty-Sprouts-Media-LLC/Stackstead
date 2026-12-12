// Tests for putting a changed address into what a deploy planned (#1873).
package variables_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestResolvedSwappedChangesOnlyTheAddress(t *testing.T) {
	r := variables.Resolved{
		Env:   map[string]string{"DATABASE_URL": "postgresql://app:pw@db/x", "COPY": "postgresql://app:pw@db/x?ssl=off", "MODE": "fast"},
		Files: []proto.File{{Path: "/etc/db", Content: []byte("url=postgresql://app:pw@db/x\n")}},
	}
	got := r.Swapped("postgresql://app:pw@db/x", "postgresql://shop:pw2@db/x")
	if got.Env["DATABASE_URL"] != "postgresql://shop:pw2@db/x" || got.Env["COPY"] != "postgresql://shop:pw2@db/x?ssl=off" || got.Env["MODE"] != "fast" {
		t.Fatalf("env = %v", got.Env)
	}
	if string(got.Files[0].Content) != "url=postgresql://shop:pw2@db/x\n" {
		t.Fatalf("file = %q", got.Files[0].Content)
	}
	if r.Env["DATABASE_URL"] != "postgresql://app:pw@db/x" || string(r.Files[0].Content) != "url=postgresql://app:pw@db/x\n" {
		t.Fatal("the original was changed")
	}
}
