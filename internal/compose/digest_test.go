package compose

import "testing"

// #744: an image pinned by its digest keeps the digest on its tag.
func TestSplitImageKeepsADigest(t *testing.T) {
	for ref, want := range map[string][2]string{
		"ghcr.io/org/app:1.7.0@sha256:abc": {"ghcr.io/org/app", "1.7.0@sha256:abc"},
		"ghcr.io/org/app@sha256:abc":       {"ghcr.io/org/app", "latest@sha256:abc"},
		"localhost:5000/app:2":             {"localhost:5000/app", "2"},
		"nginx":                            {"nginx", "latest"},
	} {
		if img, tag := splitImage(ref); img != want[0] || tag != want[1] {
			t.Fatalf("%s = %s %s, want %v", ref, img, tag, want)
		}
	}
}
