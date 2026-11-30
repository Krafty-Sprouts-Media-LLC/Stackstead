// Tests for people and roles: member roles, removal and leaving with the
// last-owner rule, invites, and the instance admin's people tools (reset 2FA,
// password link, instance admin flag) under the privacy rule.
package api_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/pquerna/otp/totp"
)

// join invites email into ws with role (by inviter) and returns the new
// member's signed-in client and user id.
func (e *env) join(inviter *http.Client, ws, email, role string) (*http.Client, string) {
	e.t.Helper()
	code, out := e.do(inviter, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": email, "role": role})
	if code != 200 {
		e.t.Fatalf("invite %s as %s = %d %v", email, role, code, out)
	}
	link := out["inviteUrl"].(string)
	c := e.client()
	if code, out := e.do(c, "POST", "/api/v1/invites/accept", map[string]any{"token": link[strings.LastIndex(link, "/")+1:], "password": email + " long password"}); code != 200 {
		e.t.Fatalf("accept = %d %v", code, out)
	}
	_, me := e.do(c, "GET", "/api/v1/me", nil)
	return c, me["user"].(map[string]any)["id"].(string)
}

func (e *env) myID(c *http.Client) string {
	e.t.Helper()
	_, me := e.do(c, "GET", "/api/v1/me", nil)
	return me["user"].(map[string]any)["id"].(string)
}

func TestMembers_ListShowsRolesAnd2FA(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	e.join(owner, ws, "ada@example.com", "developer")
	code, out := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/members", nil)
	members, _ := out["members"].([]any)
	if code != 200 || len(members) != 2 {
		t.Fatalf("members = %d %v", code, out)
	}
	roles := map[string]string{}
	for _, m := range members {
		mm := m.(map[string]any)
		roles[mm["email"].(string)] = mm["role"].(string)
		if _, ok := mm["totpEnabled"]; !ok {
			t.Fatalf("member lacks totpEnabled: %v", mm)
		}
	}
	if roles["k@example.com"] != "owner" || roles["ada@example.com"] != "developer" {
		t.Fatalf("roles = %v", roles)
	}
}

func TestDeveloperCannotListMembers403(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	dev, _ := e.join(owner, ws, "ada@example.com", "developer")
	if code, _ := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/members", nil); code != 403 {
		t.Fatalf("developer list = %d", code)
	}
	if code, _ := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/invites", nil); code != 403 {
		t.Fatalf("developer invites = %d", code)
	}
}

func TestSetRole_AdminCannotGrantOwner(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	admin, _ := e.join(owner, ws, "ada@example.com", "admin")
	_, devID := e.join(owner, ws, "dev@example.com", "developer")
	if code, _ := e.do(admin, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+devID, map[string]any{"role": "owner"}); code != 403 {
		t.Fatalf("admin grants owner = %d", code)
	}
	// An admin may change non-owners, and cannot touch an owner.
	if code, out := e.do(admin, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+devID, map[string]any{"role": "viewer"}); code != 200 {
		t.Fatalf("admin sets viewer = %d %v", code, out)
	}
	if code, _ := e.do(admin, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+e.myID(owner), map[string]any{"role": "admin"}); code != 403 {
		t.Fatalf("admin demotes owner = %d", code)
	}
}

func TestSetRole_LastOwnerCannotBeDemoted(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	code, out := e.do(owner, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+e.myID(owner), map[string]any{"role": "admin"})
	if code != 422 || errMessage(out) != "A workspace needs at least one owner. Make someone else owner first." {
		t.Fatalf("demote last owner = %d %v", code, out)
	}
	// With a second owner, the first may step down.
	_, ada := e.join(owner, ws, "ada@example.com", "admin")
	if code, _ := e.do(owner, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+ada, map[string]any{"role": "owner"}); code != 200 {
		t.Fatal("owner could not make another owner")
	}
	if code, out := e.do(owner, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+e.myID(owner), map[string]any{"role": "admin"}); code != 200 {
		t.Fatalf("step down with another owner = %d %v", code, out)
	}
}

func TestRemove_LastOwnerRejected(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	code, out := e.do(owner, "DELETE", "/api/v1/workspaces/"+ws+"/members/"+e.myID(owner), nil)
	if code != 422 || !strings.Contains(errMessage(out), "at least one owner") {
		t.Fatalf("remove last owner = %d %v", code, out)
	}
}

func TestRemove_AdminCannotRemoveOwner(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	admin, _ := e.join(owner, ws, "ada@example.com", "admin")
	if code, _ := e.do(admin, "DELETE", "/api/v1/workspaces/"+ws+"/members/"+e.myID(owner), nil); code != 403 {
		t.Fatalf("admin removes owner = %d", code)
	}
}

func TestRemove_RemovedMemberGets404NextRequest(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	dev, devID := e.join(owner, ws, "ada@example.com", "developer")
	if code, _ := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/activity", nil); code != 200 {
		t.Fatal("member could not read activity before removal")
	}
	if code, out := e.do(owner, "DELETE", "/api/v1/workspaces/"+ws+"/members/"+devID, nil); code != 200 {
		t.Fatalf("remove = %d %v", code, out)
	}
	if code, _ := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/activity", nil); code != 404 {
		t.Fatalf("removed member's next request = %d, want 404", code)
	}
}

func TestLeave_LastOwnerRejected(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	code, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/leave", nil)
	if code != 422 || !strings.Contains(errMessage(out), "at least one owner") {
		t.Fatalf("last owner leaves = %d %v", code, out)
	}
	viewer, _ := e.join(owner, ws, "ada@example.com", "viewer")
	if code, out := e.do(viewer, "POST", "/api/v1/workspaces/"+ws+"/leave", nil); code != 200 {
		t.Fatalf("viewer leaves = %d %v", code, out)
	}
	if code, _ := e.do(viewer, "GET", "/api/v1/workspaces/"+ws+"/activity", nil); code != 404 {
		t.Fatalf("after leaving = %d, want 404", code)
	}
}

func TestInvites_PendingListAndRevoke(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	_, out := e.do(owner, "POST", "/api/v1/workspaces/"+ws+"/invites", map[string]any{"email": "ada@example.com", "role": "viewer"})
	link := out["inviteUrl"].(string)
	code, out := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/invites", nil)
	invites, _ := out["invites"].([]any)
	if code != 200 || len(invites) != 1 {
		t.Fatalf("pending = %d %v", code, out)
	}
	inv := invites[0].(map[string]any)
	if inv["email"] != "ada@example.com" || inv["role"] != "viewer" || strings.Contains(inv["id"].(string), link[strings.LastIndex(link, "/")+1:]) {
		t.Fatalf("invite = %v (the id must not be the token)", inv)
	}
	if code, out := e.do(owner, "DELETE", "/api/v1/workspaces/"+ws+"/invites/"+inv["id"].(string), nil); code != 200 {
		t.Fatalf("revoke = %d %v", code, out)
	}
	c := e.client()
	if code, _ := e.do(c, "POST", "/api/v1/invites/accept", map[string]any{"token": link[strings.LastIndex(link, "/")+1:], "password": "ada long password"}); code == 200 {
		t.Fatal("a revoked invite was accepted")
	}
}

func TestLogin_SetsLastLogin(t *testing.T) {
	e := newEnv(t)
	owner, ws := e.admin()
	e.do(e.client(), "POST", "/api/v1/auth/login", map[string]any{"email": "k@example.com", "password": "a long password"})
	_, out := e.do(owner, "GET", "/api/v1/workspaces/"+ws+"/members", nil)
	m := out["members"].([]any)[0].(map[string]any)
	if m["lastLoginAt"] == nil {
		t.Fatalf("lastLoginAt not set: %v", m)
	}
}

func TestReset2FA_DeletesSessionsAndClearsSecret(t *testing.T) {
	e := newEnv(t)
	admin, ws := e.admin()
	ada, adaID := e.join(admin, ws, "ada@example.com", "developer")
	_, begin := e.do(ada, "POST", "/api/v1/me/2fa/begin", nil)
	secret := begin["otpauthUrl"].(string)
	secret = secret[strings.Index(secret, "secret=")+7:]
	secret = secret[:strings.IndexAny(secret+"&", "&")]
	code, _ := totp.GenerateCode(secret, time.Now().Add(-30*time.Second))
	if c, out := e.do(ada, "POST", "/api/v1/me/2fa/confirm", map[string]any{"code": code}); c != 200 {
		t.Fatalf("enrol = %d %v", c, out)
	}

	if c, out := e.do(admin, "POST", "/api/v1/admin/users/"+adaID+"/reset-2fa", nil); c != 200 {
		t.Fatalf("reset = %d %v", c, out)
	}
	if c, _ := e.do(ada, "GET", "/api/v1/me", nil); c != 401 {
		t.Fatalf("old session after reset = %d, want 401", c)
	}
	fresh := e.client()
	if c, out := e.do(fresh, "POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": "ada@example.com long password"}); c != 200 || out["mfa_required"] != false {
		t.Fatalf("login after reset = %d %v", c, out)
	}
}

func TestPasswordLink_SingleUseAndExpires(t *testing.T) {
	e := newEnv(t)
	admin, ws := e.admin()
	ada, adaID := e.join(admin, ws, "ada@example.com", "developer")
	code, out := e.do(admin, "POST", "/api/v1/admin/users/"+adaID+"/password-link", nil)
	link, _ := out["link"].(string)
	if code != 200 || !strings.HasPrefix(link, "https://control.example.com/reset/") {
		t.Fatalf("link = %d %v", code, out)
	}
	token := link[strings.LastIndex(link, "/")+1:]
	if c, out := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": token, "password": "short"}); c != 422 {
		t.Fatalf("short password = %d %v", c, out)
	}
	if c, out := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": token, "password": "a brand new password"}); c != 200 {
		t.Fatalf("reset = %d %v", c, out)
	}
	if c, _ := e.do(ada, "GET", "/api/v1/me", nil); c != 401 {
		t.Fatalf("old session after password reset = %d, want 401", c)
	}
	if c, _ := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": token, "password": "another new password"}); c != 422 {
		t.Fatalf("second use = %d, want 422", c)
	}
	if c, _ := e.do(e.client(), "POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": "a brand new password"}); c != 200 {
		t.Fatalf("login with new password = %d", c)
	}

	// An expired link does nothing.
	_, out = e.do(admin, "POST", "/api/v1/admin/users/"+adaID+"/password-link", nil)
	old := out["link"].(string)
	if _, err := e.deps.Pool.Exec(context.Background(), `update password_resets set expires_at = now() - interval '1 minute' where used_at is null`); err != nil {
		t.Fatal(err)
	}
	if c, out := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": old[strings.LastIndex(old, "/")+1:], "password": "expired link password"}); c != 422 || !strings.Contains(errMessage(out), "expired") {
		t.Fatalf("expired = %d %v", c, out)
	}
}

func TestLastInstanceAdminProtected(t *testing.T) {
	e := newEnv(t)
	admin, ws := e.admin()
	me := e.myID(admin)
	code, out := e.do(admin, "PATCH", "/api/v1/admin/users/"+me, map[string]any{"instanceAdmin": false})
	if code != 422 || errMessage(out) != "This installation needs at least one instance admin." {
		t.Fatalf("remove last admin = %d %v", code, out)
	}
	_, adaID := e.join(admin, ws, "ada@example.com", "developer")
	if c, out := e.do(admin, "PATCH", "/api/v1/admin/users/"+adaID, map[string]any{"instanceAdmin": true}); c != 200 {
		t.Fatalf("make admin = %d %v", c, out)
	}
	if c, out := e.do(admin, "PATCH", "/api/v1/admin/users/"+me, map[string]any{"instanceAdmin": false}); c != 200 {
		t.Fatalf("step down with another admin = %d %v", c, out)
	}
}

func TestAdminUsers_ShowsCountsNotWorkspaceNames(t *testing.T) {
	e := newEnv(t)
	admin, ws := e.admin()
	e.join(admin, ws, "ada@example.com", "viewer")
	code, out := e.do(admin, "GET", "/api/v1/admin/users", nil)
	users, _ := out["users"].([]any)
	if code != 200 || len(users) != 2 {
		t.Fatalf("users = %d %v", code, out)
	}
	for _, u := range users {
		um := u.(map[string]any)
		if um["workspaces"] != float64(1) {
			t.Fatalf("workspaces count = %v", um)
		}
		for k := range um {
			if strings.Contains(strings.ToLower(k), "workspacename") || k == "workspaceNames" {
				t.Fatalf("user row reveals workspace names: %v", um)
			}
		}
	}
	if strings.Contains(e.raw(admin, "/api/v1/admin/users"), "Harbour & Pine Studio") {
		t.Fatal("the people list names a workspace")
	}
}

// raw returns the response body of a GET as text.
func (e *env) raw(c *http.Client, path string) string {
	e.t.Helper()
	res, err := c.Get(e.srv.URL + path)
	if err != nil {
		e.t.Fatal(err)
	}
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	return string(b)
}

// Two owners stepping down at the same moment: the owner rows are locked, so
// one waits for the other and sees it would be the last owner.
func TestSetRole_SimultaneousStepDownKeepsAnOwner(t *testing.T) {
	e := newEnv(t)
	first, ws := e.admin()
	second, secondID := e.join(first, ws, "ada@example.com", "admin")
	e.do(first, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+secondID, map[string]any{"role": "owner"})
	firstID := e.myID(first)
	for round := 0; round < 5; round++ {
		codes := make(chan int, 2)
		for _, p := range []struct {
			c  *http.Client
			id string
		}{{first, firstID}, {second, secondID}} {
			go func() {
				code, _ := e.do(p.c, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+p.id, map[string]any{"role": "admin"})
				codes <- code
			}()
		}
		a, b := <-codes, <-codes
		if (a == 200) == (b == 200) || a+b != 200+422 {
			t.Fatalf("round %d: codes %d and %d, want one 200 and one 422", round, a, b)
		}
		// Restore two owners for the next round.
		_, out := e.do(first, "GET", "/api/v1/workspaces/"+ws+"/members", nil)
		var ownerClient *http.Client
		for _, m := range out["members"].([]any) {
			if m.(map[string]any)["role"] == "owner" {
				if m.(map[string]any)["userId"] == firstID {
					ownerClient = first
				} else {
					ownerClient = second
				}
			}
		}
		for _, id := range []string{firstID, secondID} {
			e.do(ownerClient, "PATCH", "/api/v1/workspaces/"+ws+"/members/"+id, map[string]any{"role": "owner"})
		}
	}
}

// #89: resetting a person's password or two-step sign-in ends their personal
// tokens too: a reset usually means the account may be known to someone else.
func TestResets_EndPersonalTokens(t *testing.T) {
	e := newEnv(t)
	admin, ws := e.admin()
	ada, adaID := e.join(admin, ws, "ada@example.com", "developer")
	token := func() string {
		_, out := e.do(ada, "POST", "/api/v1/workspaces/"+ws+"/tokens", map[string]any{"name": "cli", "scope": "personal"})
		tok, _ := out["token"].(string)
		if tok == "" {
			t.Fatalf("no token: %v", out)
		}
		return tok
	}
	path := "/api/v1/workspaces/" + ws + "/projects"

	first := token()
	if c := e.bearer(first, "GET", path, ""); c != 200 {
		t.Fatalf("token before the reset = %d, want 200", c)
	}
	if c, out := e.do(admin, "POST", "/api/v1/admin/users/"+adaID+"/reset-2fa", nil); c != 200 {
		t.Fatalf("reset 2fa = %d %v", c, out)
	}
	if c := e.bearer(first, "GET", path, ""); c != 401 {
		t.Fatalf("a personal token after a two-step reset = %d, want 401", c)
	}

	ada = e.client()
	if c, out := e.do(ada, "POST", "/api/v1/auth/login", map[string]any{"email": "ada@example.com", "password": "ada@example.com long password"}); c != 200 {
		t.Fatalf("login = %d %v", c, out)
	}
	second := token()
	_, out := e.do(admin, "POST", "/api/v1/admin/users/"+adaID+"/password-link", nil)
	link := out["link"].(string)
	if c, out := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": link[strings.LastIndex(link, "/")+1:], "password": "a brand new password"}); c != 200 {
		t.Fatalf("password reset = %d %v", c, out)
	}
	if c := e.bearer(second, "GET", path, ""); c != 401 {
		t.Fatalf("a personal token after a password reset = %d, want 401", c)
	}
}

// #1072 review: a reset also ends the person's other unused password links,
// so one made before it cannot set a password after it.
func TestReset_EndsOtherPasswordLinks(t *testing.T) {
	e := newEnv(t)
	admin, ws := e.admin()
	_, adaID := e.join(admin, ws, "ada@example.com", "developer")
	link := func() string {
		_, out := e.do(admin, "POST", "/api/v1/admin/users/"+adaID+"/password-link", nil)
		l := out["link"].(string)
		return l[strings.LastIndex(l, "/")+1:]
	}
	first, second := link(), link()
	if c, out := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": second, "password": "a brand new password"}); c != 200 {
		t.Fatalf("reset = %d %v", c, out)
	}
	if c, _ := e.do(e.client(), "POST", "/api/v1/auth/reset", map[string]any{"token": first, "password": "an older link's password"}); c != 422 {
		t.Fatalf("an older, unused link after the reset = %d, want 422", c)
	}
}
