package apps

// The app standard (docs/superpowers/specs/2026-11-22-app-standard-design.md,
// section 6): a proxy in front of the app is left out, built from the
// repository or not. Its configuration is read, never run, to say what it
// did and where each thing goes now: Stackstead's proxy, the app's address,
// or the app's own To do.

import (
	"fmt"
	"path"
	"regexp"
	"strconv"
	"strings"
)

var (
	bodySizeRe = regexp.MustCompile(`(?m)^\s*client_max_body_size\s+(\d+)([kKmMgG]?)\s*;`)
	staticRe   = regexp.MustCompile(`(?m)^\s*(root|alias)\s+\S+\s*;`)
	rewriteRe  = regexp.MustCompile(`(?m)^\s*(rewrite\s|return\s+30[1278])`)
)

// isProxyBase reports whether a Dockerfile's base image is a proxy's
// (nginx, Caddy, Traefik, HAProxy), whatever its registry and tag.
func isProxyBase(base string) bool {
	name, _, _ := strings.Cut(path.Base(base), ":")
	name, _, _ = strings.Cut(name, "@")
	return proxies[name]
}

// proxyFiles are the configuration files of a proxy built from context.
func proxyFiles(f files, context string) []string {
	var out []string
	prefix := strings.TrimPrefix(path.Clean(context)+"/", "./")
	for p := range f.all {
		if prefix != "" && !strings.HasPrefix(p, prefix) {
			continue
		}
		base := path.Base(p)
		if strings.HasSuffix(base, ".conf") || strings.HasSuffix(base, ".conf.template") || base == "Caddyfile" || strings.HasSuffix(base, ".caddy") {
			out = append(out, p)
		}
	}
	return out
}

// proxyDid reads a proxy's configuration and says what it did, and what of
// that only the app can do (its To do). Each thing it did is one line,
// "what it did: where it goes now"; one that leaves a To do ends in that To
// do, so the page shows one row for it and not two (#803).
func proxyDid(conf string) (did, todo []string) {
	lower := strings.ToLower(conf)
	// left says a thing the proxy did that only the app can do now.
	left := func(job, item string) {
		did = append(did, job+": To do: "+item)
		todo = append(todo, item)
	}
	if strings.Contains(lower, "gzip on") || strings.Contains(lower, "encode ") || strings.Contains(lower, "brotli on") {
		did = append(did, "It compressed what it sent: Stackstead's proxy does this.")
	}
	for _, h := range []string{"x-frame-options", "x-content-type-options", "referrer-policy", "strict-transport-security", "x-xss-protection"} {
		if strings.Contains(lower, h) {
			did = append(did, "It added security headers: Stackstead's proxy adds the standard ones.")
			break
		}
	}
	if m := bodySizeRe.FindStringSubmatch(conf); m != nil {
		n, _ := strconv.Atoi(m[1])
		mb := n
		switch strings.ToLower(m[2]) {
		case "k":
			mb = max(n/1024, 1)
		case "g":
			mb = n * 1024
		case "":
			mb = max(n/(1<<20), 1)
		}
		if mb <= 100 {
			did = append(did, fmt.Sprintf("It allowed uploads up to %d MB: Stackstead allows 100 MB.", mb))
		} else {
			left(fmt.Sprintf("It allowed uploads up to %d MB", mb),
				fmt.Sprintf("Uploads over 100 MB (its proxy allowed %d MB) need a higher limit on the app's address, once Stackstead offers one, or uploads sent in parts.", mb))
		}
	}
	if strings.Contains(lower, "expires ") || strings.Contains(lower, "cache-control") {
		left("It set cache headers for some files", "Set cache headers (Cache-Control) for static files in the app itself; its proxy did this.")
	}
	if strings.Contains(lower, `location ~ /\.`) || strings.Contains(lower, "location ~ /.") {
		left("It blocked hidden files (.env and the like)", "Make sure the app never serves hidden files such as .env; its proxy blocked them.")
	}
	if staticRe.MatchString(conf) {
		left("It served some files straight from disk", "Serve those static files from the app itself; its proxy served them from disk.")
	}
	if rewriteRe.MatchString(conf) {
		left("It rewrote or redirected some addresses", "Do its rewrites and redirects in the app; its proxy did them.")
	}
	if strings.Contains(lower, "healthz") {
		did = append(did, "It answered /healthz itself: the app answers its own health check.")
	}
	return did, todo
}
