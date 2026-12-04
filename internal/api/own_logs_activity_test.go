// Activity records who read or downloaded Stackstead's own logs, and when
// (#880 follow-up): the control server's log at the installation's level, a
// helper's in its workspace. Live asks every few seconds, so a read is
// recorded once an hour for each person and log; every download is.
package api_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/logkeep"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// logActivity is each Activity row of action, oldest first, as "summary|workspace or -|actor".
func logActivity(t *testing.T, e *env, action string) []string {
	t.Helper()
	rows, err := e.deps.Pool.Query(context.Background(), `select summary, coalesce(workspace_id::text, '-'), actor_label
		from activity where action = $1 order by id`, action)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s, ws, who string
		if err := rows.Scan(&s, &ws, &who); err != nil {
			t.Fatal(err)
		}
		out = append(out, s+"|"+ws+"|"+who)
	}
	return out
}

func TestControlLog_ActivityRecordsReadsAndDownloads(t *testing.T) {
	own := logkeep.NewOwn(t.TempDir(), logkeep.ControlServer)
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.OwnLog = own })
	c, ws := e.admin()
	_, _ = own.Write([]byte("Stackstead control server starting\n"))
	_ = own.Store.Flush()

	for range 3 { // Live asking again and again
		if code, out := e.do(c, "GET", "/api/v1/admin/control/logs"+ownRange(), nil); code != 200 {
			t.Fatalf("read = %d %v", code, out)
		}
	}
	reads := logActivity(t, e, "log.control.read")
	if len(reads) != 1 || !strings.HasPrefix(reads[0], "Read the control server's log|-|") {
		t.Fatalf("reads = %q, want one at the installation's level", reads)
	}

	code, out := e.do(c, "POST", "/api/v1/admin/control/logs/downloaded",
		map[string]any{"format": "csv", "lines": 120, "from": time.Now().Add(-time.Hour).Format(time.RFC3339), "to": time.Now().Format(time.RFC3339)})
	if code != 200 {
		t.Fatalf("downloaded = %d %v", code, out)
	}
	downs := logActivity(t, e, "log.control.download")
	if len(downs) != 1 || !strings.HasPrefix(downs[0], "Downloaded 120 lines of the control server's log as .csv|-|") {
		t.Fatalf("downloads = %q", downs)
	}
	for _, bad := range []map[string]any{{"format": "exe", "lines": 1}, {"format": "log", "lines": -1}, {"format": "log", "lines": 0}, {"format": "csv", "lines": 100_001}} {
		if code, _ := e.do(c, "POST", "/api/v1/admin/control/logs/downloaded", bad); code != 422 {
			t.Fatalf("%v = %d, want 422", bad, code)
		}
	}

	// Someone who may not read it records nothing.
	owner, _ := e.join(c, ws, "owner2@example.com", "owner")
	if code, _ := e.do(owner, "POST", "/api/v1/admin/control/logs/downloaded", map[string]any{"format": "log", "lines": 1}); code != 403 {
		t.Fatalf("workspace owner = %d", code)
	}
	if n := len(logActivity(t, e, "log.control.download")); n != 1 {
		t.Fatalf("downloads after a refusal = %d", n)
	}
}

func TestHelperLog_ActivityRecordsReadsAndDownloads(t *testing.T) {
	jobs := &fakeLogJobs{page: proto.LogPage{Writer: "helper", Lines: []proto.LogLine{{At: time.Now(), Text: "helper started", Cursor: "2026-12-03.1"}}}}
	e := newLogSearchEnv(t, jobs)
	c, ws := e.admin()
	_, envID, _, _ := e.project(t, c, ws)
	var server, name string
	if err := e.deps.Pool.QueryRow(context.Background(), `select s.id::text, s.name from environments v join servers s on s.id = v.server_id where v.id = $1`, envID).Scan(&server, &name); err != nil {
		t.Fatal(err)
	}
	base := "/api/v1/workspaces/" + ws + "/servers/" + server + "/logs"
	for range 2 {
		if code, out := e.do(c, "GET", base+ownRange(), nil); code != 200 {
			t.Fatalf("read = %d %v", code, out)
		}
	}
	if code, _ := e.do(c, "GET", base+"/around?cursor=2026-12-03.1", nil); code != 200 {
		t.Fatal("around")
	}
	reads := logActivity(t, e, "log.helper.read")
	if len(reads) != 1 || !strings.HasPrefix(reads[0], "Read "+name+"'s helper log|"+ws+"|") {
		t.Fatalf("reads = %q, want one in the workspace", reads)
	}
	if code, out := e.do(c, "POST", base+"/downloaded", map[string]any{"format": "log", "lines": 1}); code != 200 {
		t.Fatalf("downloaded = %d %v", code, out)
	}
	downs := logActivity(t, e, "log.helper.download")
	if len(downs) != 1 || !strings.HasPrefix(downs[0], "Downloaded 1 line of "+name+"'s helper log as .log|"+ws+"|") {
		t.Fatalf("downloads = %q", downs)
	}
	// A refused read records nothing; nor does a developer's download.
	dev, _ := e.join(c, ws, "dev@example.com", "developer")
	_, _ = e.do(dev, "GET", base+ownRange(), nil)
	if code, _ := e.do(dev, "POST", base+"/downloaded", map[string]any{"format": "log", "lines": 1}); code != 403 {
		t.Fatalf("developer download = %d", code)
	}
	if len(logActivity(t, e, "log.helper.read")) != 1 || len(logActivity(t, e, "log.helper.download")) != 1 {
		t.Fatal("a refused request was recorded")
	}
}
