package apps

import (
	"cmp"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// frameworks are the web frameworks Add an app names, by the dependency
// that says so, most specific first (#1005).
var frameworks = []struct{ dep, name string }{
	{"next", "Next.js"}, {"nuxt", "Nuxt"}, {"@remix-run/node", "Remix"}, {"@sveltejs/kit", "SvelteKit"},
	{"astro", "Astro"}, {"@nestjs/core", "NestJS"}, {"fastify", "Fastify"}, {"hono", "Hono"}, {"express", "Express"},
}

// pyFrameworks and others are read from the files their ecosystems keep.
var pyFrameworks = []struct {
	name string
	re   *regexp.Regexp
}{
	{"Django", pyDep("django")}, {"FastAPI", pyDep("fastapi")}, {"Flask", pyDep("flask")},
}

// pyDep matches a Python dependency named at a line's start or quoted.
func pyDep(dep string) *regexp.Regexp { return regexp.MustCompile(`(?m)(^|["'\s])` + dep + `\b`) }

var (
	majorRe   = regexp.MustCompile(`(\d+)`)
	railsRe   = regexp.MustCompile(`(?m)^\s*gem\s+["']rails["']`)
	runtimeRe = regexp.MustCompile(`^(?:[\w.:-]+/)*(node|python|ruby|php|golang|go)(?::(\d+(?:\.\d+)?)?[^/]*|@.*)?$`)
)

// frameworkOf says what a part built from context with a Dockerfile FROM
// base is: "Next.js 16 on Node 22", "Express on Node 20", "Django on
// Python 3.12", "Node 22", or "" when nothing says. readFile may be nil
// (only the base image is read) and gives nil for a file it cannot read.
func frameworkOf(base, context string, readFile func(string) []byte) string {
	at := func(name string) []byte {
		if readFile == nil {
			return nil
		}
		return readFile(path.Join(context, name))
	}
	fw := ""
	var pkg struct {
		Dependencies map[string]string `json:"dependencies"`
		Require      map[string]string `json:"require"`
	}
	if json.Unmarshal(at("package.json"), &pkg) == nil {
		for _, f := range frameworks {
			if v, ok := pkg.Dependencies[f.dep]; ok {
				fw = f.name
				if f.dep == "next" {
					if m := majorRe.FindString(v); m != "" {
						fw += " " + m
					}
				}
				break
			}
		}
	}
	if fw == "" {
		py := strings.ToLower(string(at("requirements.txt")) + "\n" + string(at("pyproject.toml")))
		for _, f := range pyFrameworks {
			if f.re.MatchString(py) {
				fw = f.name
				break
			}
		}
	}
	if fw == "" && railsRe.Match(at("Gemfile")) {
		fw = "Rails"
	}
	if fw == "" && json.Unmarshal(at("composer.json"), &pkg) == nil {
		if _, ok := pkg.Require["laravel/framework"]; ok {
			fw = "Laravel"
		}
	}
	m := runtimeRe.FindStringSubmatch(strings.ToLower(base))
	if m == nil {
		return fw
	}
	if m[1] == "go" || m[1] == "golang" {
		return cmp.Or(fw, "Go")
	}
	rt := map[string]string{"node": "Node", "python": "Python", "ruby": "Ruby", "php": "PHP"}[m[1]]
	switch {
	case m[2] == "" && fw != "":
		// node:lts says no version worth naming.
		return fw
	case m[2] == "":
		return rt
	case fw == "":
		return rt + " " + m[2]
	}
	return fw + " on " + rt + " " + m[2]
}

// builtLine is what a built part is, as the drawing says it: "Express on
// Node 20, built from `app/Dockerfile`", or "Built from `Dockerfile`".
// from is said as it is, backticks and all.
func builtLine(fw, from string) string {
	if fw == "" {
		return "Built from " + from
	}
	return fw + ", built from " + from
}

// answering is what Read just now says of the port: "Express on Node 20,
// answering on port 3000", or that the Dockerfile says so.
func answering(fw string, port int) string {
	if fw == "" {
		return fmt.Sprintf("Its Dockerfile has it answering on port %d", port)
	}
	return fmt.Sprintf("%s, answering on port %d", fw, port)
}
