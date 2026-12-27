package services

import (
	"slices"
	"strings"
)

// Images and part names that tell what a plain part does, by role.
var roleNames = map[string][]string{
	"proxy":    {"nginx", "caddy", "traefik", "haproxy", "envoy", "openresty"},
	"cache":    {"redis", "valkey", "memcached", "keydb", "dragonfly"},
	"files":    {"minio", "rustfs", "seaweedfs", "garage"},
	"search":   {"meilisearch", "typesense", "elasticsearch", "opensearch", "manticore"},
	"database": {"postgres", "postgresql", "mysql", "mariadb", "mongo", "mongodb", "clickhouse"},
}

// imageBase is an image's own name: "docker.io/library/nginx:1.27" -> "nginx".
func imageBase(image string) string {
	image = image[strings.LastIndex(image, "/")+1:]
	if i := strings.IndexAny(image, ":@"); i >= 0 {
		image = image[:i]
	}
	return strings.ToLower(image)
}

// Role is what a part does. A database Stackstead runs is a database,
// or a cache when its engine is Redis or Valkey. A part with a schedule is a job.
// Otherwise its image (or its name, for a part built from the repository,
// such as an app's own nginx) can say it is a proxy, cache, file store,
// search engine or database. Failing that, a part that listens on a port is
// web, and one that does not is a worker. The map draws each role with its
// own icon and layer.
func Role(kind string, port int, schedule, image, engine, name string) string {
	switch {
	case kind == KindDatabase && (engine == "redis" || engine == "valkey"):
		return "cache"
	case kind == KindDatabase:
		return "database"
	case schedule != "":
		return "job"
	}
	for _, n := range []string{imageBase(image), strings.ToLower(name)} {
		for _, role := range []string{"proxy", "cache", "files", "search", "database"} {
			if slices.Contains(roleNames[role], n) {
				return role
			}
		}
	}
	if port > 0 {
		return "web"
	}
	return "worker"
}

// IsData says whether a role keeps data for the app rather than being the
// app: deploying one alone is not a new version of the app.
func IsData(role string) bool {
	return slices.Contains([]string{"database", "cache", "search", "files"}, role)
}

// Lead is the place in parts of the one that names their app's version: the
// first web part, else the first that runs the app's own code, else its
// proxy. A database, cache, search engine or file store never does (#902,
// #2451), unless there is nothing else.
func Lead(parts []Service) int {
	best, rank := 0, -1
	for i, s := range parts {
		r := 1
		switch Role(s.Kind, s.Settings.Port, s.Settings.Schedule, s.Image, "", s.Name) {
		case "web":
			r = 5
		case "worker", "job":
			r = 4
		case "proxy":
			r = 3
		default:
			if s.Kind != KindDatabase {
				r = 2
			}
		}
		if r > rank {
			best, rank = i, r
		}
	}
	return best
}
