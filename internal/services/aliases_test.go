// Tests for a service's extra network names: an imported service keeps
// answering to the name it had in Dokploy.
package services_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

func TestAliasRules(t *testing.T) {
	if _, err := services.ParseSettings([]byte(`{"aliases":["shop-db-z9abcd","web-x1"]}`)); err != nil {
		t.Fatalf("good aliases refused: %v", err)
	}
	for raw, want := range map[string]string{
		`{"aliases":["Shop DB"]}`:                         "network name",
		`{"aliases":["shop;rm"]}`:                         "network name",
		`{"aliases":["ss-0f9c2b7e"]}`:                     "network name",
		`{"aliases":["a","b","c","d","e","f"]}`:           "at most 5",
		`{"aliases":["` + strings.Repeat("a", 64) + `"]}`: "network name",
	} {
		if _, err := services.ParseSettings([]byte(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, want %q", raw, err, want)
		}
	}
}
