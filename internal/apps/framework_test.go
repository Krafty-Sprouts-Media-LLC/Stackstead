// Tests for what Add an app says a built part is (#1005).
package apps

import (
	"context"
	"errors"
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

// failOn is a repository whose named files GitHub fails to give, and which
// counts every file asked for.
type failOn struct {
	Reader
	fail  map[string]bool
	asked map[string]int
}

func (r failOn) File(ctx context.Context, inst int64, repo, ref, path string) ([]byte, error) {
	r.asked[path]++
	if r.fail[path] {
		return nil, errors.New("GitHub is busy")
	}
	return r.Reader.File(ctx, inst, repo, ref, path)
}

// What a part is, is only a label: a file it would be read from that fails
// does not fail the proposal, and files the tree does not hold are never
// asked for (#1005 review).
func TestFrameworkReadsNeverFailTheProposal(t *testing.T) {
	r := failOn{Reader: repoOf(t, map[string]string{
		"requirements.txt": "django\n",
		"Dockerfile":       "FROM python:3.12\nEXPOSE 3000\n",
	}), fail: map[string]bool{"requirements.txt": true}, asked: map[string]int{}}
	p, err := Read(context.Background(), r, Repo{FullName: "acme/shop", DefaultBranch: "main"})
	if err != nil {
		t.Fatalf("the proposal failed on a label: %v", err)
	}
	if len(p.Parts) != 1 || p.Parts[0].Port != 3000 {
		t.Fatalf("parts %+v", p.Parts)
	}
	for _, absent := range []string{"pyproject.toml", "Gemfile", "composer.json"} {
		if r.asked[absent] > 0 {
			t.Errorf("asked GitHub for %s, which the tree does not hold", absent)
		}
	}
}
