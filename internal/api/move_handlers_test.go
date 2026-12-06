// #546: the check before a move, through the server: owners only, and the
// report with the refusals.
package api_test

import (
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/movecheck"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

func TestMoveCheckThroughTheServer(t *testing.T) {
	e := newServerEnvChange(t, nil, func(d *api.Deps) {
		d.Moves = &movecheck.Checker{Pool: d.Pool, Hello: func(uuid.UUID) (proto.Hello, bool) { return proto.Hello{}, false }}
	})
	c, ws := e.admin()
	_, env, _, _ := e.project(t, c, ws)
	other := e.addServer(t, ws, "apps-02", nil)
	base := "/api/v1/workspaces/" + ws + "/environments/" + env + "/move-check"
	if code, out := e.do(c, "GET", base, nil); code != 422 {
		t.Fatalf("no server named = %d %v", code, out)
	}
	if code, out := e.do(c, "GET", base+"?to="+uuid.NewString(), nil); code != 404 {
		t.Fatalf("an unknown server = %d %v", code, out)
	}
	code, out := e.do(c, "GET", base+"?to="+other.String(), nil)
	refusals, _ := out["refusals"].([]any)
	var all []string
	for _, r := range refusals {
		all = append(all, r.(string))
	}
	if code != 200 || !strings.Contains(strings.Join(all, " | "), "apps-02 is not connected.") || !strings.Contains(strings.Join(all, " | "), "Connect backup storage first") {
		t.Fatalf("check = %d %v", code, out)
	}
}
