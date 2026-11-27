// #576: a temporary copy is never started against the live Dokploy data.
package importer_test

import (
	"slices"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
)

func TestLiveRefs(t *testing.T) {
	vars := map[string]string{
		"DATABASE_URL": "postgres://app:pw@203.0.113.10:5432/app",
		"API_BASE":     "https://dokploy.example.com/api",
		"REDIS_URL":    "redis://biribo-redis:6379",
		"OTHER_IP":     "203.0.113.100",
		"PORT":         "3000",
	}
	got := importer.LiveRefs(vars, []string{"203.0.113.10", "dokploy.example.com"})
	if !slices.Equal(got, []string{"API_BASE", "DATABASE_URL"}) {
		t.Fatalf("LiveRefs = %v", got)
	}
}

func TestSideEffects(t *testing.T) {
	got := importer.SideEffects(map[string]string{"SMTP_HOST": "smtp.zeptomail.com", "STRIPE_SECRET_KEY": "sk_live", "MAIL_FROM": "", "PORT": "3000"})
	if !slices.Equal(got, []string{"SMTP_HOST", "STRIPE_SECRET_KEY"}) {
		t.Fatalf("SideEffects = %v", got)
	}
}
