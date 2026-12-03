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

// uiFile is what one source file shows people: its string literals and JSX text,
// never its identifiers, imports or comments.
type uiFile struct {
	name  string
	texts []string
}

var (
	blockComment = regexp.MustCompile(`(?s)/\*.*?\*/`)
	lineComment  = regexp.MustCompile(`(?m)(^|\s)//.*$`)
	// quoted covers 'a', "a" and `a` on one line; template holes stay as text.
	quoted = regexp.MustCompile("'([^'\\n]*)'|\"([^\"\\n]*)\"|`([^`]*)`")
	// jsxText is the text between a tag's end and the next tag or expression.
	jsxText = regexp.MustCompile(`>\s*([^<>{}]+?)\s*<|>\s*([^<>{}]+?)\s*\{|\}\s*([^<>{}]+?)\s*<|\}\s*([^<>{}]+?)\s*\{`)
)

// dashboardUI reads every non-test source file under web/src as the words it shows.
func dashboardUI(t *testing.T, root string) []uiFile {
	t.Helper()
	var files []uiFile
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
		code := lineComment.ReplaceAllString(blockComment.ReplaceAllString(string(raw), ""), "$1")
		f := uiFile{name: p}
		for _, m := range quoted.FindAllStringSubmatch(code, -1) {
			f.texts = append(f.texts, plainWords(m[1]+m[2]+m[3]))
		}
		for _, m := range jsxText.FindAllStringSubmatch(code, -1) {
			f.texts = append(f.texts, plainWords(m[1]+m[2]+m[3]+m[4]))
		}
		files = append(files, f)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return files
}

// shows reports whether the file shows the label in one of its texts.
func (f uiFile) shows(label string) bool {
	for _, x := range f.texts {
		if strings.Contains(x, label) {
			return true
		}
	}
	return false
}

// anywhere reports whether any file shows the label.
func anywhere(files []uiFile, label string) bool {
	for _, f := range files {
		if f.shows(label) {
			return true
		}
	}
	return false
}

// inside reports whether one file shows both words of a path: "Settings, General" is
// a page and a section of it, which the same screen's source holds together.
func inside(files []uiFile, outer, inner string) bool {
	for _, f := range files {
		if f.shows(outer) && f.shows(inner) {
			return true
		}
	}
	return false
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
	ui := dashboardUI(t, root)
	allowed := allowedLabels(t, root)
	used := map[string]bool{}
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
				var path []string
				for _, part := range strings.Split(m[2], ", ") {
					label := strings.TrimRight(strings.TrimSpace(part), ".:")
					if label == "" || strings.ContainsAny(label, "<>`") {
						path = nil
						break
					}
					path = append(path, label)
				}
				// "Settings, General" is a path: each part is a label, and the second is inside the first.
				for j, label := range path {
					key := plainWords(label)
					entry := plainWords(name + ": " + label)
					if allowed[entry] {
						used[entry] = true
						// From a word on another site's screen on, the rest of the path is that site's to word.
						break
					}
					if !anywhere(ui, key) {
						t.Errorf("%s:%d names %q, which the dashboard shows nowhere (strings and text in web/src). Fix the guide, or list it in docs/site/dashboard-labels.txt with a reason", name, i+1, label)
						continue
					}
					if j > 0 && !inside(ui, plainWords(path[j-1]), key) {
						t.Errorf("%s:%d says %q inside %q, but no screen in web/src shows both", name, i+1, label, path[j-1])
					}
				}
			}
		}
	}
	// An allow-list entry the dashboard now shows, or no guide uses, is a false reason waiting to hide a stale word.
	for entry := range allowed {
		_, label, _ := strings.Cut(entry, ": ")
		if anywhere(ui, label) {
			t.Errorf("dashboard-labels.txt lists %q, but the dashboard shows that word: remove the entry", entry)
		} else if !used[entry] {
			t.Errorf("dashboard-labels.txt lists %q, but no guide uses it: remove the entry", entry)
		}
	}
}
