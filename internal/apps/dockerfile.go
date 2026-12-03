package apps

import (
	"bufio"
	"bytes"
	"net/url"
	"regexp"
	"strconv"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

var (
	urlRe     = regexp.MustCompile(`https?://[^\s'"]+`)
	envLineRe = regexp.MustCompile(`^\s*(?:export\s+)?([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*)$`)
)

// parseDockerfile reads what a Dockerfile says about running it: the port
// its final stage exposes (the first, when several), its health check, and
// its final base image. Line continuations are joined; nothing is run.
func parseDockerfile(b []byte) (port int, health *services.Health, base string) {
	port, health, base, _ = parseStage(b, "")
	return port, health, base
}

// parseStage is parseDockerfile for the stage named target (FROM x AS
// target, compared as BuildKit does, ignoring case), or the last stage when
// target is "". ok is false when the Dockerfile has no such stage; what the
// last stage says is given then (#1296).
func parseStage(b []byte, target string) (port int, health *services.Health, base string, ok bool) {
	var lines []string
	var cur strings.Builder
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(l, "#") {
			continue
		}
		if strings.HasSuffix(l, "\\") {
			cur.WriteString(strings.TrimSuffix(l, "\\") + " ")
			continue
		}
		cur.WriteString(l)
		lines = append(lines, cur.String())
		cur.Reset()
	}
	inTarget := false
	for _, l := range lines {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch strings.ToUpper(f[0]) {
		case "FROM":
			if inTarget {
				// The stage asked for has ended.
				return port, health, base, true
			}
			// A new stage: what an earlier one said no longer counts.
			port, health = 0, nil
			from := f[1:]
			if strings.HasPrefix(from[0], "--platform") && len(from) > 1 {
				from = from[1:]
			}
			base = from[0]
			if target != "" && len(from) >= 3 && strings.EqualFold(from[1], "AS") && strings.EqualFold(from[2], target) {
				inTarget = true
			}
		case "EXPOSE":
			if port == 0 {
				p, _, _ := strings.Cut(f[1], "/")
				port, _ = strconv.Atoi(p)
			}
		case "HEALTHCHECK":
			health = healthOf(f[1:])
		}
	}
	return port, health, base, target == "" || inTarget
}

// healthOf turns a HEALTHCHECK's words into a check: an address it asks
// becomes an HTTP check on that path and port; any other command is run.
func healthOf(words []string) *services.Health {
	for len(words) > 0 && strings.HasPrefix(words[0], "--") {
		words = words[1:]
	}
	if len(words) == 0 || strings.EqualFold(words[0], "NONE") {
		return nil
	}
	if strings.EqualFold(words[0], "CMD") || strings.EqualFold(words[0], "CMD-SHELL") {
		words = words[1:]
	}
	cmd := strings.Join(words, " ")
	if strings.HasPrefix(cmd, "[") {
		cmd = strings.NewReplacer(`[`, "", `]`, "", `"`, "", ",", " ").Replace(cmd)
	}
	cmd, _, _ = strings.Cut(cmd, "||")
	cmd = strings.TrimSpace(cmd)
	if m := urlRe.FindString(cmd); m != "" {
		if u, err := url.Parse(m); err == nil {
			h := &services.Health{Kind: "http", Path: u.Path}
			if h.Path == "" {
				h.Path = "/"
			}
			h.Port, _ = strconv.Atoi(u.Port())
			return h
		}
	}
	return &services.Health{Kind: "exec", Command: strings.Fields(cmd)}
}

// envLine is one variable in an example file.
type envLine struct {
	Name, Value string
	// A Compose setting reads it (#1238); state and note, when set, are
	// how it is offered.
	typed       bool
	state, note string
}

// parseEnvExample reads an .env.example: each name once, in order, with its
// example value unquoted. Comments and other lines are skipped.
func parseEnvExample(b []byte) []envLine {
	var out []envLine
	seen := map[string]bool{}
	sc := bufio.NewScanner(bytes.NewReader(b))
	for sc.Scan() {
		l := strings.TrimSpace(sc.Text())
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		m := envLineRe.FindStringSubmatch(l)
		if m == nil || seen[m[1]] {
			continue
		}
		seen[m[1]] = true
		v := strings.TrimSpace(m[2])
		if len(v) >= 2 && (v[0] == '"' || v[0] == '\'') && v[len(v)-1] == v[0] {
			v = v[1 : len(v)-1]
		} else if i := strings.Index(v, " #"); i >= 0 {
			v = strings.TrimSpace(v[:i])
		}
		out = append(out, envLine{Name: m[1], Value: v})
	}
	return out
}
