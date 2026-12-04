// Tests for what fills a server's disk (#845): every member sees the groups,
// only admins and owners see what Clear would remove and clear it, an older
// helper says it needs updating, and a server away says so.
package api_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// diskJobs answers disk reports with rep, or with a helper's refusal.
type diskJobs struct {
	rep     proto.DiskReport
	refusal string
	away    bool
}

func (f *diskJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	switch {
	case f.away:
		return proto.JobResult{}, errors.New("not connected")
	case j.Kind != proto.JobDiskReport:
		return proto.JobResult{ID: j.ID, Message: "wrong step"}, nil
	case f.refusal != "":
		return proto.JobResult{ID: j.ID, Message: f.refusal}, nil
	}
	rep := f.rep
	return proto.JobResult{ID: j.ID, OK: true, Disk: &rep}, nil
}

const imgID = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func TestServerDisk(t *testing.T) {
	jobs := &diskJobs{rep: proto.DiskReport{AppsData: 5 << 30, Unused: 3 << 30, Other: 2 << 30, OtherName: "Dokploy", Nameless: 1 << 30,
		Clearable: []proto.DiskItem{{ID: imgID, Name: "ghcr.io/acme/web:v0", Bytes: 3 << 30}}}}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	id := e.addServer(t, ws, "apps-01", nil)
	base := "/api/v1/workspaces/" + ws + "/servers/" + id.String() + "/disk"

	code, out := e.do(c, "GET", base, nil)
	items, _ := out["clearable"].([]any)
	if code != 200 || out["appsData"] != float64(5<<30) || out["otherName"] != "Dokploy" || len(items) != 1 || out["canClear"] != true || out["nameless"] != float64(1<<30) {
		t.Fatalf("admin report = %d %v", code, out)
	}
	// A viewer sees the groups but not the list, and cannot clear.
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	code, out = e.do(viewer, "GET", base, nil)
	if code != 200 || out["unused"] != float64(3<<30) || out["clearable"] != nil || out["canClear"] != false {
		t.Fatalf("viewer report = %d %v", code, out)
	}
	if code, out := e.do(viewer, "POST", base+"/clear", map[string]any{"images": []string{imgID}}); code != 403 {
		t.Fatalf("viewer clear = %d %v, want 403", code, out)
	}
	if code, out := e.do(c, "POST", base+"/clear", map[string]any{"images": []string{"ss-acme-db"}}); code != 422 {
		t.Fatalf("a volume's name = %d %v, want 422", code, out)
	}
	if code, out := e.do(c, "POST", base+"/clear", map[string]any{"images": []string{imgID}}); code != 202 || out["clearing"] != true {
		t.Fatalf("clear = %d %v, want 202", code, out)
	}
	// Another workspace's server is not found.
	_, inv := e.do(c, "POST", "/api/v1/admin/workspaces", map[string]any{"name": "Okafor Bakeries", "ownerEmail": "chidi@okafor.example"})
	other := e.client()
	_, acc := e.do(other, "POST", "/api/v1/invites/accept", map[string]any{"token": inviteToken(inv), "password": "chidi long password"})
	ws2 := acc["workspace"].(map[string]any)["id"].(string)
	if code, _ := e.do(other, "GET", "/api/v1/workspaces/"+ws2+"/servers/"+id.String()+"/disk", nil); code != 404 {
		t.Fatalf("another workspace = %d, want 404", code)
	}

	jobs.refusal = `This helper does not know the step "diskReport". Update the helper.`
	if code, out := e.do(c, "GET", base, nil); code != 422 || errMessage(out) != "This server's helper is older than Stackstead 1.6.1, so it cannot say what fills the disk. Update the helper on the server's Settings, Updates." {
		t.Fatalf("old helper = %d %v", code, out)
	}
	jobs.refusal, jobs.away = "", true
	if code, out := e.do(c, "GET", base, nil); code != 503 {
		t.Fatalf("server away = %d %v, want 503", code, out)
	}
}
