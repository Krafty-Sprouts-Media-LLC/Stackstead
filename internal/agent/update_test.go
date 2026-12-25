// Tests for the helper updating itself: a download that does not match its
// checksum is refused, and a new version that cannot connect goes back.
package agent_test

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/agent"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func binaryServer(t *testing.T, body string) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(body)) }))
	t.Cleanup(srv.Close)
	return srv.URL
}

func sum(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func TestUpdate_ChecksumMismatchRefused(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "stackstead-agent")
	_ = os.WriteFile(bin, []byte("old helper"), 0o755)
	u := agent.Updater{BinPath: bin, HTTP: http.DefaultClient}
	err := u.Install(context.Background(), proto.Update{Version: "v0.2.0", URL: binaryServer(t, "tampered"), SHA256: sum("new helper")})
	if err == nil || !strings.Contains(err.Error(), "checksum") {
		t.Fatalf("Install = %v", err)
	}
	if b, _ := os.ReadFile(bin); string(b) != "old helper" {
		t.Fatalf("the helper was replaced: %q", b)
	}
	if _, err := os.Stat(bin + ".new"); !os.IsNotExist(err) {
		t.Fatal("the refused download was left behind")
	}
	if err := u.Install(context.Background(), proto.Update{Version: "v0.2.0", URL: binaryServer(t, "new helper"), SHA256: sum("new helper")}); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bin); string(b) != "new helper" {
		t.Fatalf("after a good update, helper = %q", b)
	}
	if b, _ := os.ReadFile(bin + ".previous"); string(b) != "old helper" {
		t.Fatalf("the previous helper was not kept: %q", b)
	}
}

func TestUpdate_GuardRestoresPrevious(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "stackstead-agent")
	_ = os.WriteFile(bin, []byte("new helper"), 0o755)
	_ = os.WriteFile(bin+".previous", []byte("old helper"), 0o755)
	u := agent.Updater{BinPath: bin}
	if !u.OnTrial() {
		t.Fatal("a helper with a previous version kept is not on trial")
	}
	// It never connected: back to the old one.
	if err := u.Restore(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bin); string(b) != "old helper" {
		t.Fatalf("after restoring, helper = %q", b)
	}
	if u.OnTrial() {
		t.Fatal("still on trial after restoring")
	}
	// A new version that connects keeps itself.
	_ = os.WriteFile(bin+".previous", []byte("older"), 0o755)
	u.Confirm()
	if _, err := os.Stat(bin + ".previous"); !os.IsNotExist(err) {
		t.Fatal("the previous version was kept after the new one connected")
	}
}

// TestUpdate_HeldKeepsTheVersion: while a move holds the server, neither an
// update nor a going back changes the helper (#1408 item 6).
func TestUpdate_HeldKeepsTheVersion(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "stackstead-agent")
	_ = os.WriteFile(bin, []byte("new helper"), 0o755)
	_ = os.WriteFile(bin+".previous", []byte("old helper"), 0o755)
	why := "A move holds this server."
	u := agent.Updater{BinPath: bin, HTTP: http.DefaultClient, Held: func() string { return why }}
	err := u.Install(context.Background(), proto.Update{Version: "v9", URL: binaryServer(t, "newer"), SHA256: sum("newer")})
	if err == nil || err.Error() != why {
		t.Fatalf("Install while held = %v", err)
	}
	if he := new(*agent.HeldError); !errors.As(err, he) {
		t.Fatalf("Install while held is not a HeldError: %T", err)
	}
	if err := u.Restore(); err == nil || err.Error() != why {
		t.Fatalf("Restore while held = %v", err)
	}
	if b, _ := os.ReadFile(bin); string(b) != "new helper" {
		t.Fatalf("the helper changed while held: %q", b)
	}
	if !u.OnTrial() {
		t.Fatal("the previous version was dropped while held")
	}
	why = ""
	if err := u.Restore(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(bin); string(b) != "old helper" {
		t.Fatalf("after the hold, helper = %q", b)
	}
}

// A running backup holds a new version, never a going back (#2234).
func TestUpdate_BusyWaitsButGoesBack(t *testing.T) {
	bin := filepath.Join(t.TempDir(), "stackstead-agent")
	_ = os.WriteFile(bin, []byte("new helper"), 0o755)
	_ = os.WriteFile(bin+".previous", []byte("old helper"), 0o755)
	u := agent.Updater{BinPath: bin, HTTP: http.DefaultClient, Busy: func() string { return "A backup runs." }}
	err := u.Install(context.Background(), proto.Update{Version: "v9", URL: binaryServer(t, "newer"), SHA256: sum("newer")})
	if he := new(*agent.HeldError); !errors.As(err, he) {
		t.Fatalf("Install while busy = %v", err)
	}
	if err := u.Restore(); err != nil {
		t.Fatalf("Restore while busy = %v", err)
	}
}

// TestUpdate_HoldDuringDownload: a move that begins while the new version
// downloads still keeps the helper as it is (review of #1598).
func TestUpdate_HoldDuringDownload(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "stackstead-agent")
	_ = os.WriteFile(bin, []byte("old helper"), 0o755)
	calls := 0
	u := agent.Updater{BinPath: bin, HTTP: http.DefaultClient, Held: func() string {
		calls++
		if calls > 1 {
			return "A move holds this server."
		}
		return ""
	}}
	err := u.Install(context.Background(), proto.Update{Version: "v9", URL: binaryServer(t, "newer"), SHA256: sum("newer")})
	if err == nil {
		t.Fatal("installed although a move began during the download")
	}
	if b, _ := os.ReadFile(bin); string(b) != "old helper" {
		t.Fatalf("helper = %q", b)
	}
	if _, err := os.Stat(bin + ".new"); !os.IsNotExist(err) {
		t.Fatal("the download was left behind")
	}
	if u.OnTrial() {
		t.Fatal("a previous version was kept for an update that did not happen")
	}
}
