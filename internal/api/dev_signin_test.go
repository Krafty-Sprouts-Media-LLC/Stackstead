// Tests for the local-dev sign-in: off unless the control server was started
// with it, and then it signs in the first instance admin, from this machine only.
package api_test

import (
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
)

func TestDevSignIn_OffByDefault(t *testing.T) {
	e := newEnv(t)
	e.admin()
	_, status := e.do(e.client(), "GET", "/api/v1/setup/status", nil)
	if _, ok := status["devSignIn"]; ok {
		t.Fatalf("status offers a dev sign-in: %v", status)
	}
	if code, _ := e.do(e.client(), "POST", "/api/v1/auth/dev-signin", nil); code != 404 {
		t.Fatalf("dev sign-in when off = %d, want 404", code)
	}
}

func TestDevSignIn_SignsInTheFirstInstanceAdmin(t *testing.T) {
	e := newEnvWith(t, func(d *api.Deps) { d.DevSignIn = true })
	e.admin()
	c := e.client()
	_, status := e.do(c, "GET", "/api/v1/setup/status", nil)
	if status["devSignIn"] != "k@example.com" {
		t.Fatalf("status = %v, want devSignIn k@example.com", status)
	}
	if code, out := e.do(c, "POST", "/api/v1/auth/dev-signin", nil); code != 200 {
		t.Fatalf("dev sign-in = %d %v", code, out)
	}
	code, me := e.do(c, "GET", "/api/v1/me", nil)
	if code != 200 || me["user"].(map[string]any)["email"] != "k@example.com" {
		t.Fatalf("me after dev sign-in = %d %v", code, me)
	}
}
