// Tests for the helper's backup key pair: made once, kept in a 0600 file,
// separate from the TLS key.
package agent_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
)

func TestBackupKeyMadeOnceWith0600(t *testing.T) {
	dir := t.TempDir()
	a, err := agent.LoadOrCreateBackupKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	b, err := agent.LoadOrCreateBackupKey(dir)
	if err != nil {
		t.Fatal(err)
	}
	if !a.Equal(b) {
		t.Fatal("a second call made a new key")
	}
	if len(a.PublicKey().Bytes()) != 65 {
		t.Fatalf("public key is %d bytes, want 65", len(a.PublicKey().Bytes()))
	}
	fi, err := os.Stat(filepath.Join(dir, "backup.key"))
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v, want 0600", fi.Mode().Perm())
	}
}
