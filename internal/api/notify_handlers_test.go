// Tests for the channels API: admins save and list channels, the secret never
// comes back, and members below admin can't read who gets the messages.
package api_test

import (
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
