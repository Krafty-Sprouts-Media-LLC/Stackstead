// Tests for a service's extra network names: an imported service keeps
// answering to the name it had in Dokploy.
package services_test

import (
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// An alias with underscores, as a Compose service's old name has, passes Check (#1919).
func TestCheckAcceptsAnAliasWithUnderscores(t *testing.T) {
	st := services.Defaults()
	st.Aliases = []string{"a_b"}
	if err := st.Check(); err != nil {
		t.Fatalf("Check refused a_b: %v", err)
	}
}

func TestAliasRules(t *testing.T) {
	if _, err := services.ParseSettings([]byte(`{"aliases":["shop-db-z9abcd","web-x1"]}`)); err != nil {
		t.Fatalf("good aliases refused: %v", err)
	}
	for raw, want := range map[string]string{
		`{"aliases":["Shop DB"]}`:                         "network name",
		`{"aliases":["shop;rm"]}`:                         "network name",
		`{"aliases":["ss-0f9c2b7e"]}`:                     "network name",
		`{"aliases":["_web"]}`:                            "network name",
		`{"aliases":["web_"]}`:                            "network name",
		`{"aliases":["a","b","c","d","e","f"]}`:           "at most 5",
		`{"aliases":["` + strings.Repeat("a", 64) + `"]}`: "network name",
	} {
		if _, err := services.ParseSettings([]byte(raw)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s = %v, want %q", raw, err, want)
		}
	}
}

// #374: no two services of an environment answer to one name, by their
// names or their extra names.
func TestAliasCannotTakeAnotherServicesName(t *testing.T) {
	f := setup(t)
	owner := as(tenancy.RoleOwner)
	if _, err := f.create(owner, "meilisearch", map[string]any{"port": 7700}); err != nil {
		t.Fatal(err)
	}
	// An extra name that is another service's name.
	if _, err := f.create(owner, "search-two", map[string]any{"port": 7700, "aliases": []string{"meilisearch"}}); err == nil || !strings.Contains(err.Error(), "already answers to meilisearch") {
		t.Fatalf("alias = another's name: %v", err)
	}
	web, err := f.create(owner, "web", map[string]any{"port": 80, "aliases": []string{"shop-web-old"}})
	if err != nil {
		t.Fatal(err)
	}
	// A new service named after an existing extra name.
	if _, err := f.create(owner, "shop-web-old", map[string]any{"port": 80}); err == nil || !strings.Contains(err.Error(), "already answers to shop-web-old") {
		t.Fatalf("name = another's alias: %v", err)
	}
	// Settings that add a clashing extra name.
	other, err := f.create(owner, "api", map[string]any{"port": 80})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.exec(owner, "service.update_settings", map[string]any{"serviceId": other["id"], "settings": map[string]any{"aliases": []string{"WEB"}}}); err == nil {
		t.Fatal("an alias equal to another service's name (in capitals) was saved")
	}
	// A service keeps its own extra names when its settings change.
	if _, err := f.exec(owner, "service.update_settings", map[string]any{"serviceId": web["id"], "settings": map[string]any{"replicas": 2}}); err != nil {
		t.Fatalf("its own alias counted as a clash: %v", err)
	}
}
