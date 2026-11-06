// Tests for helper updates: instance admins see how the rollout is going and
// can pause and resume it; nobody else can.
package api_test

import (
	"net/http/httptest"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/fleet"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestHelperUpdates_AdminSeesPausesAndResumes(t *testing.T) {
	e := newEnv(t)
	e.srv.Close()
	r := &fleet.Rollout{
		Target:  func() (string, map[string]string) { return "0.2.0", map[string]string{"amd64": "x"} },
		URL:     func(string) string { return "" },
		Helpers: func() []fleet.HelperInfo { return []fleet.HelperInfo{{ID: uuid.New(), Version: "0.2.0"}, {ID: uuid.New(), Version: "0.1.0"}} },
		Send:    func(uuid.UUID, proto.Update) error { return nil },
	}
	e.deps.Actions = actions.NewRegistry(e.deps.Pool)
	fleet.RegisterRolloutActions(e.deps.Actions, r)
	e.deps.HelperUpdates = r
	e.srv = httptest.NewServer(api.NewRouter(e.deps))
	t.Cleanup(e.srv.Close)

	admin, ws := e.admin()
	code, out := e.do(admin, "GET", "/api/v1/admin/helper-updates", nil)
	if code != 200 || out["target"] != "0.2.0" || out["updated"] != float64(1) || out["total"] != float64(2) || out["paused"] != false {
		t.Fatalf("status = %d %v", code, out)
	}
	if code, out := e.do(admin, "POST", "/api/v1/admin/helper-updates/pause", nil); code != 200 {
		t.Fatalf("pause = %d %v", code, out)
	}
	if _, out := e.do(admin, "GET", "/api/v1/admin/helper-updates", nil); out["paused"] != true {
		t.Fatalf("after pause = %v", out)
	}
	if code, _ := e.do(admin, "POST", "/api/v1/admin/helper-updates/resume", nil); code != 200 {
		t.Fatal("resume failed")
	}
	dev, _ := e.join(admin, ws, "dev@example.com", "admin")
	if code, _ := e.do(dev, "GET", "/api/v1/admin/helper-updates", nil); code != 403 {
		t.Fatalf("workspace admin reading helper updates = %d, want 403", code)
	}
}
