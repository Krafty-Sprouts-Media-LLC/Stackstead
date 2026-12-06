package proto

import "testing"

// #1453: pgvector's image is known by its name, with any tag, digest or
// registry; other images are not.
func TestPGVectorImage(t *testing.T) {
	yes := []string{"pgvector/pgvector", "pgvector/pgvector:pg18-trixie@sha256:ab", "docker.io/pgvector/pgvector:pg17", "registry.example.com:5000/pgvector/pgvector"}
	no := []string{"postgres:18", "ghcr.io/acme/pgvector", "pgvector/pgvector-fork:pg18", "evil/pgvector/pgvector.bak:1"}
	for _, image := range yes {
		if !PGVectorImage(image) {
			t.Errorf("%q is not pgvector's image", image)
		}
	}
	for _, image := range no {
		if PGVectorImage(image) {
			t.Errorf("%q is pgvector's image", image)
		}
	}
}
