package services

import "strings"

// RegistryHost splits an image into its registry host ("" for Docker Hub
// by default) and the rest: a first segment with a dot or a colon, or
// localhost, is a host.
func RegistryHost(image string) (string, string) {
	first, rest, ok := strings.Cut(strings.ToLower(image), "/")
	// A registry given by a variable (${REGISTRY:-ghcr.io}) is a host too.
	if ok && (strings.ContainsAny(first, ".:") || first == "localhost" || strings.HasPrefix(first, "${")) {
		return first, rest
	}
	return "", strings.ToLower(image)
}

// publicRegistries are hosts many owners share: their name says nothing of
// whose an image is.
var publicRegistries = map[string]bool{
	"docker.io": true, "index.docker.io": true, "registry-1.docker.io": true, "ghcr.io": true, "quay.io": true,
	"gcr.io": true, "mcr.microsoft.com": true, "public.ecr.aws": true, "cgr.dev": true, "registry.gitlab.com": true,
	"registry.k8s.io": true, "docker.elastic.co": true, "nvcr.io": true, "lscr.io": true,
}

// tenantRegistries are registry services that give each customer a host of
// its own, named first (acme.azurecr.io): only there does a host name say
// whose an image is.
var tenantRegistries = map[string]bool{"azurecr.io": true, "jfrog.io": true}

// OwnImage says an image is the repository owner's: its namespace is the
// owner (ghcr.io/acme/web or acme/web for acme/shop), or its registry is
// the owner's own host at a registry service (acme.azurecr.io/web). Not its name,
// and not a registry many share (docker.io for the owner docker).
func OwnImage(image, repo string) bool {
	owner, _, _ := strings.Cut(strings.ToLower(repo), "/")
	if owner == "" {
		return false
	}
	host, rest := RegistryHost(image)
	if label, rest, _ := strings.Cut(host, "."); label == owner && tenantRegistries[rest] && !publicRegistries[host] {
		return true
	}
	// The first namespace is whose it is; a later one (ghcr.io/someone/
	// acme/web) is the other owner's folder (#1294 low items).
	segs := strings.Split(rest, "/")
	return len(segs) > 1 && segs[0] == owner
}

// SameOwner says two images are kept in the same place: the same registry
// and the same first namespace in it (ghcr.io/acme/web and
// ghcr.io/acme/jobs), or, with no namespace, the same private registry.
func SameOwner(a, b string) bool {
	return imageOwner(a) == imageOwner(b)
}

func imageOwner(image string) string {
	host, rest := RegistryHost(image)
	switch host {
	case "", "index.docker.io", "registry-1.docker.io":
		host = "docker.io"
	}
	ns, _, ok := strings.Cut(rest, "/")
	if !ok {
		ns = ""
	}
	if host == "docker.io" && ns == "" {
		ns = "library"
	}
	return host + "/" + ns
}
