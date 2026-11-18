package importer

// Variables (design section 6a): Dokploy's project and environment variables
// are used only through references such as ${{project.X}}. Each reference is
// resolved into the service's own variable; Stackstead's shared variables,
// which reach every service, are not used. A vault reference cannot be read
// from the API and stays behind, named.

import (
	"regexp"
	"strings"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// Var is one variable of a new service.
type Var struct {
	Name   string
	Value  string
	Secret bool
}

var reference = regexp.MustCompile(`\$\{\{\s*(project|environment|vault)\.([A-Za-z0-9_.-]+)\s*\}\}`)

// parseEnv reads Dokploy's env text: one NAME=value a line; blank lines and
// lines starting with # are skipped; quotes around a value are removed.
func parseEnv(text string) (names []string, values map[string]string) {
	values = map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		v = strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		if _, seen := values[k]; !seen {
			names = append(names, k)
		}
		values[k] = v
	}
	return names, values
}

// ResolveVariables turns a service's env text into its variables, resolving
// references to the project's and environment's variables. A variable that
// refers to the vault is returned in stays, by name.
func ResolveVariables(project, env, service string) (vars []Var, stays []string) {
	_, pv := parseEnv(project)
	_, ev := parseEnv(env)
	names, sv := parseEnv(service)
	for _, n := range names {
		v := sv[n]
		vault := false
		v = reference.ReplaceAllStringFunc(v, func(m string) string {
			parts := reference.FindStringSubmatch(m)
			switch parts[1] {
			case "project":
				return pv[parts[2]]
			case "environment":
				return ev[parts[2]]
			}
			vault = true
			return m
		})
		if vault {
			stays = append(stays, n)
			continue
		}
		vars = append(vars, Var{Name: n, Value: v, Secret: variables.LooksSecret(n)})
	}
	return vars, stays
}
