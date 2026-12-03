package apps

import (
	"strings"
	"testing"
)

// #1005: Add an app says what a built part is, as the drawing does:
// "Next.js 16", "Express on Node 20".
func TestFrameworkOf(t *testing.T) {
	files := func(m map[string]string) func(string) []byte {
		return func(p string) []byte { return []byte(m[p]) }
	}
	for _, c := range []struct {
		name  string
		base  string
		files map[string]string
		ctx   string
		want  string
	}{
		{"next", "node:22-alpine", map[string]string{"package.json": `{"dependencies":{"next":"^16.0.3","react":"19"}}`}, ".", "Next.js 16 on Node 22"},
		{"express in app/", "node:20", map[string]string{"app/package.json": `{"dependencies":{"express":"~4.21.0","sharp":"0.33"}}`}, "app", "Express on Node 20"},
		{"nest", "node:lts", map[string]string{"package.json": `{"dependencies":{"@nestjs/core":"10.0.0"}}`}, ".", "NestJS"},
		{"django", "python:3.12-slim", map[string]string{"requirements.txt": "Django==5.1\ngunicorn\n"}, ".", "Django on Python 3.12"},
		{"fastapi", "python:3.13", map[string]string{"pyproject.toml": "[project]\ndependencies = [\"fastapi>=0.115\"]\n"}, ".", "FastAPI on Python 3.13"},
		{"rails", "ruby:3.3", map[string]string{"Gemfile": "source 'https://rubygems.org'\ngem \"rails\", \"~> 7.2\"\n"}, ".", "Rails on Ruby 3.3"},
		{"laravel", "php:8.3-fpm", map[string]string{"composer.json": `{"require":{"laravel/framework":"^11.0"}}`}, ".", "Laravel on PHP 8.3"},
		{"go", "golang:1.24 ", map[string]string{"go.mod": "module x\n\ngo 1.24\n"}, ".", "Go"},
		{"plain node", "node:22", map[string]string{"package.json": `{"dependencies":{"lodash":"4"}}`}, ".", "Node 22"},
		{"nothing", "alpine", map[string]string{}, ".", ""},
		// Only the runtime's own image names it (#1005 review).
		{"phpmyadmin", "phpmyadmin:5", map[string]string{}, ".", ""},
		{"gotenberg", "gotenberg/gotenberg:8", map[string]string{}, ".", ""},
		{"node-red", "nodered/node-red:4", map[string]string{}, ".", ""},
		{"registry port", "localhost:5000/node:20", map[string]string{}, ".", "Node 20"},
	} {
		if got := frameworkOf(strings.TrimSpace(c.base), c.ctx, files(c.files)); got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
}

// The part says it first, and Read just now says what it found.
func TestReadSaysTheFramework(t *testing.T) {
	p := readRepo(t, repoOf(t, map[string]string{
		"compose.yaml":     "services:\n  app:\n    build: ./app\n    ports: ['3000:3000']\n",
		"app/Dockerfile":   "FROM node:20\nEXPOSE 3000\n",
		"app/package.json": `{"dependencies":{"express":"4"}}`,
	}))
	if app := part(t, p, "app"); !strings.HasPrefix(app.What, "Express on Node 20, built from `app/Dockerfile`") {
		t.Fatalf("what = %q", app.What)
	}
	if f := strings.Join(p.Found, "\n"); !strings.Contains(f, "Express on Node 20, answering on port 3000") {
		t.Fatalf("found = %q", f)
	}
}
