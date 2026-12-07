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

// parseEnv reads Dokploy's env text as dotenv does (Dokploy parses it with
// dotenv), so no value is corrupted on the way (#575): NAME=value lines,
// export allowed; a value in double quotes may span lines and turns \n, \r,
// \t, \" and \\ into what they stand for; one in single quotes or backticks
// is kept as written, across lines too; an unquoted value ends at the line
// or at " #", a comment. Blank lines and # lines are skipped.
//
// A line of a PEM, a JSON or other text pasted without quotes can look like
// NAME=value, and its "name" can be most of a secret, so only what is surely
// a name is kept (isName); any other line is skipped, only counted in
// skipped, and never kept as a name or shown.
func parseEnv(text string) (names []string, values map[string]string, skipped int) {
	values = map[string]string{}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	// A PEM block pasted without quotes (a key or a certificate) is never
	// read for names: every line from its BEGIN to its END is only counted.
	// Its last body line can end in "=" and look like an empty variable
	// (#1480, #1498).
	inPEM := false
	for len(text) > 0 {
		line, rest, _ := strings.Cut(text, "\n")
		trimmed := strings.TrimSpace(line)
		if inPEM || strings.HasPrefix(trimmed, "-----BEGIN ") {
			if inPEM {
				inPEM = !strings.HasPrefix(trimmed, "-----END ")
			} else {
				// A whole key on one line opens no block.
				inPEM = !strings.Contains(trimmed, "-----END ")
			}
			text = rest
			skipped++
			continue
		}
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			text = rest
			continue
		}
		k, v, ok := strings.Cut(trimmed, "=")
		if !ok {
			text = rest
			skipped++
			continue
		}
		k = strings.TrimSpace(strings.TrimPrefix(k, "export "))
		if !isName(k, v) {
			text = rest
			skipped++
			continue
		}
		v = strings.TrimLeft(v, " \t")
		var value string
		if q := firstByte(v); q == '"' || q == '\'' || q == '`' {
			// The value runs to its closing quote, maybe lines later.
			body := v[1:] + "\n" + rest
			end := closing(body, q)
			if end < 0 {
				value, text = strings.TrimSuffix(body, "\n"), "" // unclosed: the rest is the value
			} else {
				value = body[:end]
				after := body[end+1:]
				_, text, _ = strings.Cut(after, "\n") // anything after the quote on its line is a comment
				if !strings.Contains(after, "\n") {
					text = ""
				}
			}
			if q == '"' {
				value = unescape(value)
			}
		} else {
			if i := strings.Index(v, " #"); i >= 0 {
				v = v[:i]
			}
			value, text = strings.TrimSpace(v), rest
			// NAME=-----BEGIN …: the key's body follows on the next lines,
			// unquoted; they are its, not names.
			inPEM = strings.HasPrefix(value, "-----BEGIN ") && !strings.Contains(value, "-----END ")
		}
		if _, seen := values[k]; !seen {
			names = append(names, k)
		}
		values[k] = value
	}
	return names, values, skipped
}

// envName is a variable name as dotenv reads one.
var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// isName reports whether k, before "=" with v after it, is surely a
// variable's name and not a line of pasted text:
//   - what dotenv reads as a name (envName), at most 64 characters (a PEM's
//     body lines are 64);
//   - not base64 padding: "NAME==" has a value of only "=";
//   - with an empty value, single-case (APP_DEBUG=, database_url=): a
//     base64 line ending in one "=" (mixed case) reads as an empty variable.
func isName(k, v string) bool {
	if len(k) > 64 || !envName.MatchString(k) {
		return false
	}
	val := strings.TrimSpace(v)
	if val != "" && strings.Trim(val, "=") == "" {
		return false
	}
	if val == "" || strings.HasPrefix(val, "#") {
		return k == strings.ToUpper(k) || k == strings.ToLower(k)
	}
	return true
}

// UnreadLines counts the lines of env text that are not a variable: no
// "=", or text before it that is no name. Only the count is ever said.
func UnreadLines(text string) int {
	_, _, n := parseEnv(text)
	return n
}

func firstByte(s string) byte {
	if s == "" {
		return 0
	}
	return s[0]
}

// closing is where quote q closes in s (a double quote escaped with \ does
// not), or -1.
func closing(s string, q byte) int {
	for i := 0; i < len(s); i++ {
		if q == '"' && s[i] == '\\' {
			i++
			continue
		}
		if s[i] == q {
			return i
		}
	}
	return -1
}

// unescape turns dotenv's escapes in a double-quoted value into characters.
func unescape(s string) string {
	r := strings.NewReplacer(`\n`, "\n", `\r`, "\r", `\t`, "\t", `\"`, `"`, `\\`, `\`)
	return r.Replace(s)
}

// ResolveVariables turns a service's env text into its variables, resolving
// references to the project's and environment's variables. A variable that
// refers to the vault is returned in stays, by name.
func ResolveVariables(project, env, service string) (vars []Var, stays []string) {
	_, pv, _ := parseEnv(project)
	_, ev, _ := parseEnv(env)
	names, sv, _ := parseEnv(service)
	for _, n := range names {
		v := sv[n]
		vault := false
		v = reference.ReplaceAllStringFunc(v, func(m string) string {
			parts := reference.FindStringSubmatch(m)
			switch parts[1] {
			case "project":
				if x, ok := pv[parts[2]]; ok {
					return x
				}
			case "environment":
				if x, ok := ev[parts[2]]; ok {
					return x
				}
			}
			// A vault reference, or one to a variable that isn't there: it
			// stays behind, named, never an empty value (#575).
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
