package services_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// #2451: an app's version is its own part's, never its search engine's.
func TestLead(t *testing.T) {
	part := func(name, kind, image string, port int) services.Service {
		return services.Service{Name: name, Kind: kind, Image: image, Settings: services.Settings{Port: port}}
	}
	search := part("meilisearch", "app", "getmeili/meilisearch", 7700)
	store := part("files", "app", "rustfs/rustfs", 9000)
	cache := part("cache", "app", "redis", 6379)
	nginx := part("nginx", "app", "nginx", 80)
	web := part("web", "app", "ghcr.io/org/app", 3000)
	worker := part("worker", "app", "ghcr.io/org/app", 0)
	db := part("db", "database", "postgres", 5432)
	for name, c := range map[string]struct {
		parts []services.Service
		want  string
	}{
		"web after search, store and cache": {[]services.Service{cache, store, search, web, worker}, "web"},
		"a worker before a proxy":           {[]services.Service{nginx, search, worker}, "worker"},
		"a proxy before a store":            {[]services.Service{store, nginx}, "nginx"},
		"only a search engine":              {[]services.Service{search}, "meilisearch"},
		"a search engine and its database":  {[]services.Service{db, search}, "meilisearch"},
		"only a database":                   {[]services.Service{db}, "db"},
	} {
		if got := c.parts[services.Lead(c.parts)].Name; got != c.want {
			t.Errorf("%s: %s, want %s", name, got, c.want)
		}
	}
}
