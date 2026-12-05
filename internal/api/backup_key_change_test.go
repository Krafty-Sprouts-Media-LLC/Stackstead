package api_test

import (
	"strings"
	"testing"
)

// Starting a backup key change asks for the password again (#251): a wrong
// one is refused before anything runs; the right one reaches the action,
// which then says what it needs.
func TestBackupKeyChangeAsksForThePassword(t *testing.T) {
	e := newBackupEnv(t)
	c, ws := e.admin()
	path := "/api/v1/workspaces/" + ws + "/backups/key/change"
	if code, out := e.do(c, "POST", path, map[string]any{"publicKey": "x"}); code != 422 || !strings.Contains(errMessage(out), "password") {
		t.Fatalf("no password = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", path, map[string]any{"password": "wrong password", "publicKey": "x"}); code != 422 || !strings.Contains(errMessage(out), "not right") {
		t.Fatalf("wrong password = %d %v", code, out)
	}
	if code, out := e.do(c, "POST", path, map[string]any{"password": "a long password", "publicKey": "x"}); code != 422 || !strings.Contains(errMessage(out), "one-time key") {
		t.Fatalf("right password = %d %v", code, out)
	}
	if code, out := e.do(c, "GET", path, nil); code != 200 || out["change"] != nil {
		t.Fatalf("status = %d %v", code, out)
	}
}
