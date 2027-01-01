package apps

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// #2286: a check in shell form is a shell's line: its pipes, quotes and
// variables need one. The JSON form is the program's own words.
func TestDockerfileHealthcheckForms(t *testing.T) {
	for line, want := range map[string][]string{
		`CMD pg_isready`:                                {"pg_isready"},
		`CMD pg_isready -q || exit 1`:                   {"pg_isready", "-q"},
		`CMD redis-cli ping | grep PONG`:                {"sh", "-c", "redis-cli ping | grep PONG"},
		`CMD pg_isready -U "$POSTGRES_USER" || exit 1`:  {"sh", "-c", `pg_isready -U "$POSTGRES_USER" || exit 1`},
		`CMD ["sh","-c","test -f /a && test -f /b"]`:    {"sh", "-c", "test -f /a && test -f /b"},
		`--interval=5s CMD ["pg_isready", "-U", "a b"]`: {"pg_isready", "-U", "a b"},
	} {
		_, h, _ := parseDockerfile([]byte("FROM x\nHEALTHCHECK " + line + "\n"))
		if h == nil || h.Kind != "exec" || !slices.Equal(h.Command, want) {
			t.Errorf("%s: %+v, want %q", line, h, want)
		}
	}
	for _, line := range []string{`CMD curl -f http://localhost:3000/up || exit 1`, `CMD ["curl", "-f", "http://localhost:3000/up"]`} {
		_, h, _ := parseDockerfile([]byte("FROM x\nHEALTHCHECK " + line + "\n"))
		if h == nil || h.Kind != "http" || h.Port != 3000 || h.Path != "/up" {
			t.Errorf("%s: %+v", line, h)
		}
	}
}

// reuseScript is the workflow's step that reuses a part's last image.
func reuseScript(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("testdata/workflow/biobele.yml")
	if err != nil {
		t.Fatal(err)
	}
	_, rest, ok := strings.Cut(string(b), "        id: reuse\n")
	_, rest, ok2 := strings.Cut(rest, "        run: |\n")
	if !ok || !ok2 {
		t.Fatal("no reuse step")
	}
	var out []string
	for _, l := range strings.Split(rest, "\n") {
		if !strings.HasPrefix(l, "          ") {
			break
		}
		out = append(out, strings.TrimPrefix(l, "          "))
	}
	return strings.Join(out, "\n")
}

// #2285: run for real over a small repository: an accented name and a file
// moved out of the part's folder are changes of the part.
func TestReusedImageNeverHidesAChange(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	script := reuseScript(t)
	for name, c := range map[string]struct {
		change string
		reused bool
	}{
		"nothing of it":              {"echo x > docs/b.md", true},
		"a file of it":               {"echo x > web/app.js", false},
		"a name with an accent":      {"mkdir -p web/public && echo x > web/public/café.png", false},
		"a name with a space":        {"echo x > 'web/my file.png'", false},
		"a quote, outside of it":     {`echo x > 'docs/a"b.md'`, false}, // cannot be told, so it builds
		"a file moved out of it":     {"git mv web/app.js docs/app.js", false},
		"a file moved into it":       {"git mv docs/a.md web/a.md", false},
		"another with its name in":   {"mkdir website && echo x > website/a", true},
		"a star in a name elsewhere": {"echo x > 'docs/*'", true},
	} {
		t.Run(name, func(t *testing.T) {
			dir, bin := t.TempDir(), t.TempDir()
			sh := func(cmd string, env ...string) string {
				t.Helper()
				x := exec.Command("bash", "-e", "-c", cmd)
				x.Dir = dir
				x.Env = append(os.Environ(), append([]string{"PATH=" + bin + ":" + os.Getenv("PATH"), "GIT_CONFIG_GLOBAL=/dev/null",
					"GIT_AUTHOR_NAME=a", "GIT_AUTHOR_EMAIL=a@example.com", "GIT_COMMITTER_NAME=a", "GIT_COMMITTER_EMAIL=a@example.com"}, env...)...)
				out, err := x.CombinedOutput()
				if err != nil {
					t.Fatalf("%s: %v\n%s", cmd, err, out)
				}
				return strings.TrimSpace(string(out))
			}
			if err := os.WriteFile(filepath.Join(bin, "docker"), []byte("#!/bin/sh\necho '\"sha256:abc\"'\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			sh("git init -q && git remote add origin . && mkdir web docs && echo 'a long enough file to be seen as moved' > web/app.js && cp web/app.js docs/a.md && echo more >> docs/a.md && git add -A && git commit -qm one")
			before := sh("git rev-parse HEAD")
			sh(c.change + " && git add -A && git commit -qm two")
			out := filepath.Join(bin, "out")
			sh(script, "BEFORE="+before, "GITHUB_SHA="+sh("git rev-parse HEAD"), "EVENT=push", "CONTEXT=web", "FILE=web/Dockerfile", "IMAGE=x", "GITHUB_OUTPUT="+out)
			b, _ := os.ReadFile(out)
			if got := strings.Contains(string(b), "digest=sha256:abc"); got != c.reused {
				t.Fatalf("reused %v, want %v", got, c.reused)
			}
		})
	}
}
