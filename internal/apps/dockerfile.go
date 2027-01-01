package apps

import (
	"bufio"
	"bytes"
	"encoding/json"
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
	port, health, base, _, _ = parseStage(b, "")
	return port, health, base
}

// parseStage is parseDockerfile for the stage named target (FROM x AS
// target, compared as BuildKit does, ignoring case), or the last stage when
// target is "". A stage built FROM an earlier one starts with what that one
// said, as Docker passes it down. ok is false when the Dockerfile has no
// such stage; what the last stage says is given then. last says the target
// is the last stage, which a build without a target builds too (#1296).
func parseStage(b []byte, target string) (port int, health *services.Health, base string, ok, last bool) {
	type stage struct {
		name   string
		port   int
		health *services.Health
		base   string
	}
	var all []stage
	byName := map[string]stage{}
	cur := -1
	for _, l := range dockerLines(b) {
		f := strings.Fields(l)
		if len(f) < 2 {
			continue
		}
		switch strings.ToUpper(f[0]) {
		case "FROM":
			if cur >= 0 && all[cur].name != "" {
				byName[all[cur].name] = all[cur]
			}
			from := f[1:]
			if strings.HasPrefix(from[0], "--platform") && len(from) > 1 {
				from = from[1:]
			}
			st := stage{base: from[0]}
			if parent, found := byName[strings.ToLower(from[0])]; found {
				st.port, st.health, st.base = parent.port, parent.health, parent.base
			}
			if len(from) >= 3 && strings.EqualFold(from[1], "AS") {
				st.name = strings.ToLower(from[2])
			}
			all = append(all, st)
			cur = len(all) - 1
		case "EXPOSE":
			if cur >= 0 && all[cur].port == 0 {
				p, _, _ := strings.Cut(f[1], "/")
				all[cur].port, _ = strconv.Atoi(p)
			}
		case "HEALTHCHECK":
			if cur >= 0 {
				all[cur].health = healthOf(f[1:])
			}
		}
	}
	if len(all) == 0 {
		return 0, nil, "", target == "", target == ""
	}
	pick := len(all) - 1
	ok = target == ""
	if target != "" {
		for i, st := range all {
			if st.name == strings.ToLower(target) {
				pick, ok = i, true
			}
		}
	}
	st := all[pick]
	return st.port, st.health, st.base, ok, ok && pick == len(all)-1
}

// dockerLines are a Dockerfile's instructions, continuations joined and
// comments left out.
func dockerLines(b []byte) []string {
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
	return lines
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
	cmd := strings.TrimSpace(strings.Join(words, " "))
	// The JSON form is the program and its words; the other is a shell's
	// line, run by one when it needs it (#2286).
	var argv []string
	if strings.HasPrefix(cmd, "[") && json.Unmarshal([]byte(cmd), &argv) != nil {
		argv = nil
	}
	if argv != nil {
		cmd = strings.Join(argv, " ")
	}
	line := cmd
	cmd, _, _ = strings.Cut(cmd, "||")
	cmd = strings.Trim(cmd, `"' `)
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
	switch {
	case len(argv) > 0:
		return &services.Health{Kind: "exec", Command: argv}
	case line == "":
		return nil
	}
	// "|| exit 1" says only what a failed check is anyway.
	if plain := strings.TrimSpace(exitOne.ReplaceAllString(line, "")); !strings.ContainsAny(plain, shellMeta) {
		return &services.Health{Kind: "exec", Command: strings.Fields(plain)}
	}
	return &services.Health{Kind: "exec", Command: []string{"sh", "-c", line}}
}

// shellMeta are the characters only a shell understands, and exitOne the
// usual end of a health check.
const shellMeta = "|&;<>()$`\\\"'*?[]{}~#=!"

var exitOne = regexp.MustCompile(`\|\|\s*exit\s+1\s*$`)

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

// installWords start a package install a build reruns in full when it runs again.
var installWords = []string{"npm ci", "npm install", "pnpm install", "yarn install", "yarn --frozen", "bun install",
	"pip install", "poetry install", "uv sync", "bundle install", "composer install", "go mod download"}

// installsAfterWholeCopy says whether a stage copies the whole build folder
// (COPY . or ADD .) and then installs packages with no cache mount: any
// change to the code then installs every package again (#1975).
func installsAfterWholeCopy(b []byte) bool {
	copied := false
	for _, l := range dockerLines(b) {
		f := strings.Fields(l)
		if len(f) == 0 {
			continue
		}
		switch strings.ToUpper(f[0]) {
		case "FROM":
			copied = false
		case "COPY", "ADD":
			args := f[1:]
			for len(args) > 0 && strings.HasPrefix(args[0], "--") {
				args = args[1:]
			}
			if len(args) >= 2 && (args[0] == "." || args[0] == "./") {
				copied = true
			}
		case "RUN":
			if !copied || strings.Contains(l, "--mount=type=cache") {
				continue
			}
			for _, w := range installWords {
				if strings.Contains(l, w) {
					return true
				}
			}
		}
	}
	return false
}

// installHint is the proposal's line for installsAfterWholeCopy.
const installHint = "Its Dockerfile copies everything before it installs packages, so any change installs its packages again. Copy the package list and its lock file first, install, then copy the rest: installs are then reused between builds."
