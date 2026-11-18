// Tests that a service's extra network names reach what its helper runs.
package deploys

import (
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

func TestExtraAliasesInDesired(t *testing.T) {
	s := services.Service{ID: uuid.New(), EnvironmentID: uuid.New(), WorkspaceID: uuid.New(), Name: "shop-db", Kind: services.KindApp}
	st := services.Defaults()
	st.Aliases = []string{"shop-db-z9"}
	d := toDesired(s, "postgres:16", st, variables.Resolved{}, nil)
	if !slices.Equal(d.Aliases, []string{"shop-db", "shop-db-z9"}) {
		t.Fatalf("aliases = %v", d.Aliases)
	}
}

func TestPausedServiceNotWanted(t *testing.T) {
	st := services.Defaults()
	s := services.Service{Name: "web", Kind: services.KindApp, LiveSettings: &st}
	if !wanted(s) {
		t.Fatal("a running service is not wanted")
	}
	st.Paused = true
	if wanted(s) {
		t.Fatal("a paused service is still wanted, so its containers keep running")
	}
	db := services.Service{Name: "db", Kind: services.KindDatabase, LiveSettings: &st}
	if wanted(db) {
		t.Fatal("a paused database is still wanted")
	}
}
