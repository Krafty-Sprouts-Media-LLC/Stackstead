// Tests for the channels API: admins save and list channels, the secret never
// comes back, and members below admin can't read who gets the messages.
package api_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/notify"
)

func TestNotifyChannelsAPI(t *testing.T) {
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{}, Logf: t.Logf}
	})
	c, ws := e.admin()
	code, out := e.do(c, "POST", "/api/v1/workspaces/"+ws+"/notifications/channels", map[string]any{"kind": "telegram", "name": "Ops",
		"chatId": "-100123", "secret": "123:SECRET-TOKEN"})
	if code != 200 || out["id"] == nil {
		t.Fatalf("save = %d %v", code, out)
	}
	raw := e.raw(c, "/api/v1/workspaces/"+ws+"/notifications/channels")
	if strings.Contains(raw, "SECRET-TOKEN") || !strings.Contains(raw, `"status":"off"`) || !strings.Contains(raw, `"hasSecret":true`) {
		t.Fatalf("list = %s", raw)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "GET", "/api/v1/workspaces/"+ws+"/notifications/channels", nil); code != 403 {
		t.Fatalf("developer list = %d, want 403", code)
	}
	if code, _ := e.do(c, "GET", "/api/v1/instance/notifications/channels", nil); code != 200 {
		t.Fatalf("instance list for the instance admin = %d", code)
	}
}

func TestNotificationSettingsAPI(t *testing.T) {
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{}, Logf: t.Logf}
	})
	c, ws := e.admin()
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/notifications", nil)
	outage, _ := out["outage"].(map[string]any)
	if code != 200 || outage["nobody"] != true {
		t.Fatalf("settings = %d %v", code, out)
	}
	if code, out := e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/notifications/quiet", map[string]any{"on": true, "from": "23:00", "until": "07:00", "zone": "Europe/London"}); code != 200 {
		t.Fatalf("quiet = %d %v", code, out)
	}
	_, out = e.do(c, "POST", "/api/v1/workspaces/"+ws+"/notifications/channels", map[string]any{"kind": "telegram", "name": "Ops", "chatId": "-1", "secret": "1:T"})
	ch, _ := out["id"].(string)
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "PUT", "/api/v1/workspaces/"+ws+"/notifications/channels/"+ch+"/levels", map[string]any{"levels": []string{"wake"}}); code != 403 {
		t.Fatalf("a viewer set levels: %d, want 403", code)
	}
	if code, out := e.do(c, "PUT", "/api/v1/workspaces/"+ws+"/notifications/channels/"+ch+"/levels", map[string]any{"levels": []string{}}); code != 422 ||
		!strings.Contains(fmt.Sprint(out["error"]), "at least one level") {
		t.Fatalf("no levels: %d %v", code, out)
	}
	// Below admin: only where an outage goes and the quiet hours.
	code, out = e.do(viewer, "GET", "/api/v1/workspaces/"+ws+"/notifications", nil)
	if code != 200 || out["channels"] != nil || out["quiet"] == nil {
		t.Fatalf("viewer settings = %d %v", code, out)
	}
	// Each person sets their own choice, and only their own.
	if code, out := e.do(dev, "PUT", "/api/v1/workspaces/"+ws+"/notifications/me", map[string]any{"choice": "wake"}); code != 200 {
		t.Fatalf("own choice = %d %v", code, out)
	}
	code, out = e.do(dev, "GET", "/api/v1/me/notifications", nil)
	list, _ := out["workspaces"].([]any)
	if code != 200 || len(list) != 1 || list[0].(map[string]any)["choice"] != "wake" || list[0].(map[string]any)["default"] != "mine" {
		t.Fatalf("my choices = %d %v", code, out)
	}
	_, out = e.do(c, "POST", "/api/v1/workspaces/"+ws+"/projects", map[string]any{"name": "Shop"})
	project, _ := out["id"].(string)
	if project == "" {
		t.Fatalf("project = %v", out)
	}
	if code, out := e.do(dev, "PUT", "/api/v1/workspaces/"+ws+"/projects/"+project+"/notifications", map[string]any{"mattersLess": true}); code != 200 {
		t.Fatalf("developer sets matters less = %d %v", code, out)
	}
	if code, _ := e.do(viewer, "PUT", "/api/v1/workspaces/"+ws+"/projects/"+project+"/notifications", map[string]any{"mattersLess": false}); code != 403 {
		t.Fatalf("viewer sets matters less = %d, want 403", code)
	}
	code, out = e.do(viewer, "GET", "/api/v1/workspaces/"+ws+"/projects/"+project+"/notifications", nil)
	if code != 200 || out["mattersLess"] != true || !strings.Contains(out["outageSentence"].(string), "matters less") {
		t.Fatalf("app notifications = %d %v", code, out)
	}
}

// The Mail section: its provider, the apps' key (never its password) and the
// records, through the routes the dashboard uses.
func TestMailSectionAPI(t *testing.T) {
	e := newEnvWith(t, func(d *api.Deps) {
		d.Notify = &notify.Deps{Pool: d.Pool, Box: d.Box, Senders: map[string]notify.Sender{}, Logf: t.Logf}
	})
	c, ws := e.admin()
	base := "/api/v1/workspaces/" + ws + "/notifications"
	if code, out := e.do(c, "PUT", base+"/mail", map[string]any{"host": "smtp.zeptomail.com", "port": "587", "tls": "starttls",
		"username": "emailapikey", "secret": "own-password", "from": "Shop <alerts@example.com>"}); code != 200 {
		t.Fatalf("mail = %d %v", code, out)
	}
	if code, out := e.do(c, "PUT", base+"/mail/apps", map[string]any{"username": "apps-key", "secret": "apps-password"}); code != 200 {
		t.Fatalf("apps key = %d %v", code, out)
	}
	if code, out := e.do(c, "PUT", base+"/mail/records", map[string]any{"returnPath": "bounce.example.com", "selector": "zmail"}); code != 200 {
		t.Fatalf("records = %d %v", code, out)
	}
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	if code, _ := e.do(dev, "PUT", base+"/mail/apps", map[string]any{"username": "x", "secret": "y"}); code != 403 {
		t.Fatalf("a developer set the apps' key: %d", code)
	}
	code, out := e.do(c, "GET", base, nil)
	m, _ := out["mail"].(map[string]any)
	apps, _ := m["apps"].(map[string]any)
	rec, _ := m["records"].(map[string]any)
	if code != 200 || m["provider"] != "ZeptoMail" || apps["configured"] != true || apps["username"] != "apps-key" ||
		rec["returnPath"] != "bounce.example.com" || rec["selector"] != "zmail" || rec["dkim"] != "not-checked" {
		t.Fatalf("mail section = %d %v", code, m)
	}
	if s := fmt.Sprint(out); strings.Contains(s, "apps-password") || strings.Contains(s, "own-password") {
		t.Fatalf("a password in %s", s)
	}
}
