// Tests that session cookies follow the live Secure decision (issue 24).
package api_test

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
)

// TLS off behind an HTTPS proxy: the brain passes SecureFunc, which follows
// the live dashboard address, and the session cookie set at setup is Secure.
func TestSessionCookieSecureFollowsSecureFunc(t *testing.T) {
	e := newEnvWith(t, func(d *api.Deps) {
		d.Secure = false
		d.SecureFunc = func() bool { return true }
	})
	body := `{"token":"` + e.tok + `","email":"k@example.com","password":"a long password","workspaceName":"Harbour"}`
	req, _ := http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/setup", bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusOK && res.StatusCode != http.StatusCreated {
		t.Fatalf("setup = %d", res.StatusCode)
	}
	cookies := res.Cookies()
	if len(cookies) == 0 {
		t.Fatal("setup set no cookie")
	}
	for _, c := range cookies {
		if !c.Secure {
			t.Fatalf("cookie %s is not Secure: %v", c.Name, res.Header.Values("Set-Cookie"))
		}
	}

	// Signing out clears it with the same flag.
	req, _ = http.NewRequest(http.MethodPost, e.srv.URL+"/api/v1/auth/logout", nil)
	req.Header.Set("Content-Type", "application/json")
	req.AddCookie(&http.Cookie{Name: cookies[0].Name, Value: cookies[0].Value})
	res, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	for _, v := range res.Header.Values("Set-Cookie") {
		if !strings.Contains(v, "Secure") {
			t.Fatalf("sign-out cookie is not Secure: %s", v)
		}
	}
}
