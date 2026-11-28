// Typed Compose fields written with variables ("${HOST_PORT:-5432}:5432").
// The planner keeps ${VAR} references as written (so they can be found), but
// a port, number or switch has to be read as one, and one that cannot be
// read must never make the whole file fail (#894). This file settles those
// fields before the file is loaded.
package compose

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v3"
)

// varRef is one ${NAME}, ${NAME:-x}, ${NAME-x}, ${NAME:?m} or bare $NAME.
var varRef = regexp.MustCompile(`\$\{([A-Za-z_][A-Za-z0-9_]*)(?:(:?[-?+])([^}]*))?\}|\$([A-Za-z_][A-Za-z0-9_]*)`)

// resolveTyped replaces each reference in s with its default. missing is
// true when one had none (it became empty), so the value cannot be trusted.
func resolveTyped(s string) (out string, missing bool) {
	out = varRef.ReplaceAllStringFunc(s, func(m string) string {
		g := varRef.FindStringSubmatch(m)
		if g[4] == "" && (g[2] == "-" || g[2] == ":-") {
			if g[3] != "" {
				return g[3]
			}
		}
		missing = true
		return ""
	})
	return out, missing
}

var (
	portTail = regexp.MustCompile(`^\d+(-\d+)?(/(tcp|udp|sctp))?$`)
	portHead = regexp.MustCompile(`^(\d+(-\d+)?|[0-9a-fA-F.\[\]]+)?$`)
)

// readablePort turns a short-form port string into one the planner can load:
// the host side is dropped when it cannot be known, and "" is returned when
// the container side cannot be read at all.
func readablePort(s string) (string, bool) {
	r, missing := resolveTyped(strings.TrimSpace(s))
	parts := strings.Split(r, ":")
	last := strings.TrimSpace(parts[len(parts)-1])
	if !portTail.MatchString(last) {
		return "", false
	}
	if missing || len(parts) > 3 {
		return last, true
	}
	for _, h := range parts[:len(parts)-1] {
		if !portHead.MatchString(h) {
			return last, true
		}
	}
	return strings.Join(parts, ":"), true
}

// typedKeys are service settings that must be a switch or a number.
var typedKeys = []string{"read_only", "privileged", "init", "tty", "stdin_open", "cpus", "cpu_shares", "pids_limit", "scale"}

// settleTyped rewrites the fields above in a Compose file so it loads, and
// says what it changed.
func settleTyped(file []byte) ([]byte, []ReportLine, error) {
	if !strings.Contains(string(file), "$") {
		return file, nil, nil
	}
	var doc map[string]any
	if err := yaml.Unmarshal(file, &doc); err != nil {
		return nil, nil, fmt.Errorf("this is not a Compose file: %w", err)
	}
	svcs, _ := doc["services"].(map[string]any)
	var notes []ReportLine
	changed := false
	say := func(format string, a ...any) {
		notes = append(notes, ReportLine{Level: Info, Text: fmt.Sprintf(format, a...)})
	}
	for _, n := range sortedKeys(svcs) {
		svc, ok := svcs[n].(map[string]any)
		if !ok {
			continue
		}
		if ports, ok := svc["ports"].([]any); ok {
			var kept []any
			for _, e := range ports {
				switch v := e.(type) {
				case string:
					if !strings.Contains(v, "$") {
						kept = append(kept, e)
						continue
					}
					changed = true
					if r, ok := readablePort(v); ok {
						kept = append(kept, r)
						if r != v {
							say("%s: port %q was read as %q (its host port is Stackstead's to publish).", n, v, r)
						}
					} else {
						say("%s: port %q could not be read and was left out; the web address needs its app port set in Settings.", n, v)
					}
				case map[string]any:
					if tgt, ok := v["target"].(string); ok && strings.Contains(tgt, "$") {
						changed = true
						r, miss := resolveTyped(tgt)
						var num int
						if _, err := fmt.Sscan(r, &num); err != nil || miss || num <= 0 {
							say("%s: a port whose number is %q could not be read and was left out.", n, tgt)
							continue
						}
						v["target"] = num
					}
					if pub, ok := v["published"].(string); ok && strings.Contains(pub, "$") {
						changed = true
						r, miss := resolveTyped(pub)
						if miss || r == "" {
							delete(v, "published")
						} else {
							v["published"] = r
						}
					}
					kept = append(kept, v)
				default:
					kept = append(kept, e)
				}
			}
			svc["ports"] = kept
		}
		if ex, ok := svc["expose"].([]any); ok {
			var kept []any
			for _, e := range ex {
				s, isStr := e.(string)
				if !isStr || !strings.Contains(s, "$") {
					kept = append(kept, e)
					continue
				}
				changed = true
				if r, miss := resolveTyped(s); !miss && portTail.MatchString(r) {
					kept = append(kept, r)
				} else {
					say("%s: expose %q could not be read and was left out.", n, s)
				}
			}
			svc["expose"] = kept
		}
		for _, k := range typedKeys {
			s, ok := svc[k].(string)
			if !ok || !strings.Contains(s, "$") {
				continue
			}
			changed = true
			if r, miss := resolveTyped(s); !miss && r != "" {
				svc[k] = scalar(r)
			} else {
				delete(svc, k)
				say("%s: %s is set by a variable with no default; it was left at its normal value.", n, k)
			}
		}
		if d, ok := svc["deploy"].(map[string]any); ok {
			if s, ok := d["replicas"].(string); ok && strings.Contains(s, "$") {
				changed = true
				if r, miss := resolveTyped(s); !miss && r != "" {
					d["replicas"] = scalar(r)
				} else {
					delete(d, "replicas")
				}
			}
		}
		if h, ok := svc["healthcheck"].(map[string]any); ok {
			if s, ok := h["retries"].(string); ok && strings.Contains(s, "$") {
				changed = true
				if r, miss := resolveTyped(s); !miss && r != "" {
					h["retries"] = scalar(r)
				} else {
					delete(h, "retries")
				}
			}
		}
	}
	if !changed {
		return file, nil, nil
	}
	out, err := yaml.Marshal(doc)
	return out, notes, err
}

// scalar reads a resolved text as a number or a switch, as YAML would.
func scalar(s string) any {
	var v any
	if err := yaml.Unmarshal([]byte(s), &v); err != nil {
		return s
	}
	return v
}
