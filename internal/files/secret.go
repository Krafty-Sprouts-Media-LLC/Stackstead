// Secret-looking file names (issue #815): the names whose contents only admins
// and owners may open, change or delete in the Files tab.
package files

import (
	"path"
	"strings"
)

// secretNames are file names that often hold passwords or keys. Everyone who
// sees the app lists their names and sizes; only admins and owners open,
// change or delete them (the owner's rule for the Files tab, 2026-11-28).
var secretNames = []string{".env", "wp-config.php"}

// secretSuffixes are name endings that mark key or certificate files.
var secretSuffixes = []string{".key", ".pem"}

// IsSecret reports whether any component of the path looks like a secret
// file: ".env", ".env.production", "wp-config.php", "server.key", "tls.pem".
// Checking every component means a secret folder is covered too.
func IsSecret(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == "" {
			continue
		}
		name := strings.ToLower(path.Base(part))
		if name == "" || name == "." {
			continue
		}
		if strings.HasPrefix(name, ".env.") {
			return true
		}
		for _, s := range secretNames {
			if name == s {
				return true
			}
		}
		for _, s := range secretSuffixes {
			if strings.HasSuffix(name, s) {
				return true
			}
		}
	}
	return false
}
