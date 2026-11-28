// Tests for path cleaning and the rights table (issue #815).
package files

import (
	"errors"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

func TestCleanAccepts(t *testing.T) {
	for in, want := range map[string]string{
		"":         "",
		"a/b/":     "a/b",
		"a/../b":   "b",
		"./a":      "a",
		"a//b/./c": "a/b/c",
	} {
		got, err := Clean(in)
		if err != nil {
			t.Fatalf("Clean(%q): %v", in, err)
		}
		if got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCleanRefuses(t *testing.T) {
	for _, in := range []string{
		"../x",
		"a/../../x",
		"..",
		"/etc/passwd",
		"\\windows",
		"a\x00b",
		"../../../../etc/shadow",
	} {
		if _, err := Clean(in); !errors.Is(err, ErrBadPath) {
			t.Errorf("Clean(%q) err = %v, want ErrBadPath", in, err)
		}
	}
}

func TestCleanRefusesTooLong(t *testing.T) {
	long := make([]byte, MaxPathLen+1)
	for i := range long {
		long[i] = 'a'
	}
	if _, err := Clean(string(long)); !errors.Is(err, ErrBadPath) {
		t.Errorf("err = %v, want ErrBadPath", err)
	}
}

func TestIsSecret(t *testing.T) {
	secret := []string{".env", ".env.production", "app/.env", "wp-config.php", "certs/server.key", "tls.PEM", "keys/id.pem"}
	plain := []string{"index.html", "env.txt", "config/app.yml", "environment", "key.txt", "wp-config.php.bak"}
	for _, p := range secret {
		if !IsSecret(p) {
			t.Errorf("IsSecret(%q) = false, want true", p)
		}
	}
	for _, p := range plain {
		if IsSecret(p) {
			t.Errorf("IsSecret(%q) = true, want false", p)
		}
	}
}

func TestAllowed(t *testing.T) {
	cases := []struct {
		role tenancy.Role
		op   Op
		path string
		want bool
	}{
		{tenancy.RoleViewer, OpList, ".env", true},
		{tenancy.RoleViewer, OpRead, "index.html", false},
		{tenancy.RoleViewer, OpDownload, "a.zip", false},
		{tenancy.RoleDeveloper, OpRead, "index.html", true},
		{tenancy.RoleDeveloper, OpWrite, "index.html", true},
		{tenancy.RoleDeveloper, OpRead, ".env", false},
		{tenancy.RoleDeveloper, OpDownload, "certs/server.key", false},
		{tenancy.RoleDeveloper, OpList, ".env", true},
		{tenancy.RoleAdmin, OpRead, ".env", true},
		{tenancy.RoleAdmin, OpDelete, "tls.pem", true},
		{tenancy.RoleOwner, OpWrite, "wp-config.php", true},
	}
	for _, c := range cases {
		if got := Allowed(c.role, c.op, c.path); got != c.want {
			t.Errorf("Allowed(%s, %d, %q) = %v, want %v", c.role, c.op, c.path, got, c.want)
		}
	}
}

func TestWritable(t *testing.T) {
	if Writable(OpRead) || Writable(OpList) || Writable(OpDownload) {
		t.Error("reads must not count as writes")
	}
	for _, op := range []Op{OpWrite, OpUpload, OpMkdir, OpRename, OpDelete} {
		if !Writable(op) {
			t.Errorf("Writable(%d) = false, want true", op)
		}
	}
}
