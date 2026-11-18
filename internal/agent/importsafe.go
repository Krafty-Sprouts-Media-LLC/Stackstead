package agent

// The only way a value read from Dokploy (a volume name, a folder, an
// appName) enters a command run on the Dokploy server: names and paths are
// checked first, and every value is quoted.

import (
	"errors"
	"path"
	"regexp"
	"strings"
)

var safeImportName = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,254}$`)

// SafeName refuses a container or volume name that is not plain letters,
// digits, _ . and -, starting with a letter or digit.
func SafeName(s string) error {
	if !safeImportName.MatchString(s) || strings.Contains(s, "..") {
		return errors.New("the name " + ShellQuote(s) + " has characters Stackstead does not use in commands")
	}
	return nil
}

// SafePath refuses a path that is not absolute and clean, holds a control
// character, or is not under root (root itself is refused unless it is /).
func SafePath(p, root string) error {
	bad := errors.New("the path " + ShellQuote(p) + " is not one Stackstead copies from")
	if !strings.HasPrefix(p, "/") || path.Clean(p) != p || p == "/" {
		return bad
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return bad
		}
	}
	if root != "/" && !strings.HasPrefix(p, strings.TrimSuffix(root, "/")+"/") {
		return bad
	}
	return nil
}

// ShellQuote quotes s for a POSIX shell.
func ShellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}
