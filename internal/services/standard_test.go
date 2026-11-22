// Tests for the variables every app part gets under the app standard
// (docs/superpowers/specs/2026-11-22-app-standard-design.md, section 5).
package services_test

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestStandardVariables(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	out, err := f.create(as(tenancy.RoleDeveloper), "booking-api", map[string]any{"port": 3000})
	if err != nil {
		t.Fatal(err)
	}
	s, err := services.Get(ctx, f.pool, actions.Actor{Kind: actions.ActorSystem}, f.ws, out["id"].(uuid.UUID))
	if err != nil {
		t.Fatal(err)
	}
	got, err := services.StandardVariables(ctx, f.pool, s)
	if err != nil {
		t.Fatal(err)
	}
	for k, want := range map[string]string{"PORT": "3000", "STACKSTEAD_APP": "Booking", "STACKSTEAD_PART": "booking-api", "STACKSTEAD_ENVIRONMENT": "production"} {
		if got[k].Value != want || got[k].Secret {
			t.Errorf("%s = %+v, want %q", k, got[k], want)
		}
	}
	// A worker with no port gets no PORT.
	w, _ := f.create(as(tenancy.RoleDeveloper), "worker", map[string]any{})
	ws, _ := services.Get(ctx, f.pool, actions.Actor{Kind: actions.ActorSystem}, f.ws, w["id"].(uuid.UUID))
	if got, _ := services.StandardVariables(ctx, f.pool, ws); got["PORT"].Value != "" || got["STACKSTEAD_PART"].Value != "worker" {
		t.Fatalf("worker %+v", got)
	}
}
