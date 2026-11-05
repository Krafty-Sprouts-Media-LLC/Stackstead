// Tests for master-key sealing.
package secrets

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func newBox(t *testing.T) (*Box, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "sub", "master.key")
	b, err := LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	return b, path
}

func TestBox_RoundTrip(t *testing.T) {
	b, _ := newBox(t)
	sealed, err := b.Seal([]byte("hunter2"), "totp:1")
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(sealed, []byte("hunter2")) {
		t.Fatal("sealed output contains the plaintext")
	}
	got, err := b.Open(sealed, "totp:1")
	if err != nil || string(got) != "hunter2" {
		t.Fatalf("Open = %q, %v", got, err)
	}
}

func TestBox_WrongAADFails(t *testing.T) {
	b, _ := newBox(t)
	sealed, _ := b.Seal([]byte("x"), "a")
	if _, err := b.Open(sealed, "b"); !errors.Is(err, ErrTampered) {
		t.Fatalf("err = %v, want ErrTampered", err)
	}
}

func TestBox_FlippedByteFails(t *testing.T) {
	b, _ := newBox(t)
	sealed, _ := b.Seal([]byte("x"), "a")
	sealed[len(sealed)-1] ^= 0x01
	if _, err := b.Open(sealed, "a"); !errors.Is(err, ErrTampered) {
		t.Fatalf("err = %v, want ErrTampered", err)
	}
}

func TestBox_TooShortFails(t *testing.T) {
	b, _ := newBox(t)
	if _, err := b.Open([]byte{1, 2, 3}, "a"); !errors.Is(err, ErrTampered) {
		t.Fatalf("err = %v, want ErrTampered", err)
	}
}

func TestLoadOrCreateKey_CreatesFile0600AndReuses(t *testing.T) {
	b1, path := newBox(t)
	raw, err := os.ReadFile(path)
	if err != nil || len(raw) != 32 {
		t.Fatalf("key file len = %d, err = %v", len(raw), err)
	}
	if runtime.GOOS != "windows" {
		fi, _ := os.Stat(path)
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %v, want 0600", fi.Mode().Perm())
		}
	}
	sealed, _ := b1.Seal([]byte("same key"), "k")
	b2, err := LoadOrCreateKey(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := b2.Open(sealed, "k"); err != nil || string(got) != "same key" {
		t.Fatalf("second box Open = %q, %v", got, err)
	}
}

func TestLoadOrCreateKey_RejectsWrongSizeFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "master.key")
	if err := os.WriteFile(path, []byte("short"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadOrCreateKey(path); err == nil {
		t.Fatal("want error for a key file that is not 32 bytes")
	}
}
