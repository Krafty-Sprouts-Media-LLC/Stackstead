// Tests that the guides only send a reader to dashboard words that exist (#1230).
// A guide says "choose **New project**" or "open **Settings, Domains**" in bold;
// when the dashboard drops that word the guide keeps giving steps nobody can
// follow. This reads every bold word that follows a verb such as choose, open,
// pick or under, and fails when it appears nowhere in the dashboard's own
// source (web/src, tests left out). A word the dashboard does not hold on
// purpose (GitHub's own screens, the installer's first page) is listed with its
// reason in docs/site/dashboard-labels.txt; a word the dashboard retired is
// listed here so it cannot come back.
package main

import (
	"bufio"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// retiredWords are labels and phrases the dashboard no longer has; no guide may use them.
var retiredWords = []string{
	"new project",
	"projects page",
	"project page",
	"settings, domains",
	"network & ports",
}

// labelAfterVerb finds bold words a guide tells the reader to act on or look under.
var labelAfterVerb = regexp.MustCompile(`(?i)\b(choose|open|pick|tick|press|select|click|turn on|turn off|under|in|on)\s+(?:the\s+)?\*\*([^*\n]+?)\*\*`)

// plainWords makes a label comparable with source text: lower case, straight quotes, one space.
func plainWords(s string) string {
	r := strings.NewReplacer("’", "'", "‘", "'", "“", `"`, "”", `"`, "…", "...", " ", " ")
	return strings.Join(strings.Fields(strings.ToLower(r.Replace(s))), " ")
}

// dashboardText is everything the dashboard's source says, apart from its tests.
func dashboardText(t *testing.T, root string) string {
	t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(filepath.Join(root, "web", "src"), func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		n := d.Name()
		if d.IsDir() || (!strings.HasSuffix(n, ".ts") && !strings.HasSuffix(n, ".tsx")) || strings.Contains(n, ".test.") {
			return nil
		}
		raw, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		b.WriteString(plainWords(string(raw)))
		b.WriteByte('\n')
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return b.String()
}

// allowedLabels reads docs/site/dashboard-labels.txt: "guide.md: label  # why" per line.
func allowedLabels(t *testing.T, root string) map[string]bool {
	t.Helper()
	f, err := os.Open(filepath.Join(root, "docs", "site", "dashboard-labels.txt"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	allowed := map[string]bool{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		entry, why, ok := strings.Cut(line, "#")
		if !ok || strings.TrimSpace(why) == "" {
			t.Fatalf("dashboard-labels.txt: %q has no reason after #", line)
		}
		allowed[plainWords(entry)] = true
	}
	return allowed
}

func TestGuidesNameOnlyDashboardLabels(t *testing.T) {
	root := filepath.Join("..", "..")
	src := dashboardText(t, root)
	allowed := allowedLabels(t, root)
	guides, err := filepath.Glob(filepath.Join(root, "docs", "site", "src", "content", "docs", "*.md"))
	if err != nil || len(guides) == 0 {
		t.Fatalf("no guides found: %v", err)
	}
	for _, g := range guides {
		raw, err := os.ReadFile(g)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(g)
		for i, line := range strings.Split(string(raw), "\n") {
			low := plainWords(line)
			for _, w := range retiredWords {
				if strings.Contains(low, w) {
					t.Errorf("%s:%d says %q, which the dashboard no longer has", name, i+1, w)
				}
			}
			for _, m := range labelAfterVerb.FindAllStringSubmatch(line, -1) {
				// "Settings, Health & restarts" is a path: each part is a label of its own.
				for _, part := range strings.Split(m[2], ", ") {
					label := strings.TrimRight(strings.TrimSpace(part), ".:")
					if label == "" || strings.ContainsAny(label, "<>`") {
						continue
					}
					key := plainWords(label)
					if strings.Contains(src, key) || allowed[plainWords(name+": "+label)] {
						continue
					}
					t.Errorf("%s:%d names %q, which appears nowhere in web/src. Fix the guide, or list it in docs/site/dashboard-labels.txt with a reason", name, i+1, label)
				}
			}
		}
	}
}
