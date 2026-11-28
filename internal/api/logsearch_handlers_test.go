// Tests for searching a service's kept output through the control server:
// developers and above only, a time range always, and the per-minute counts.
package api_test

import (
	"context"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/api"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// fakeLogJobs answers log jobs with page and records the last job.
type fakeLogJobs struct {
	mu   sync.Mutex
	last proto.Job
	page proto.LogPage
}

func (f *fakeLogJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last = j
	p := f.page
	return proto.JobResult{ID: j.ID, OK: true, Step: string(j.Kind), Logs: &p}, nil
}

func newLogSearchEnv(t *testing.T, jobs *fakeLogJobs) *env {
	t.Helper()
	return newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
}

func TestLogsRefusedForViewer(t *testing.T) {
	e := newLogSearchEnv(t, &fakeLogJobs{})
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	base := "/api/v1/workspaces/" + ws + "/services/" + svc + "/logs"
	from, to := url.QueryEscape(time.Now().Add(-time.Hour).Format(time.RFC3339)), url.QueryEscape(time.Now().Format(time.RFC3339))
	for _, path := range []string{base + "?from=" + from + "&to=" + to, base + "/around?cursor=2026-11-18.4", base + "/counts?range=1h"} {
		if code, out := e.do(viewer, "GET", path, nil); code != 403 {
			t.Fatalf("viewer %s = %d %v, want 403", path, code, out)
		}
	}
}

func TestLogSearchSendsRangeAndText(t *testing.T) {
	jobs := &fakeLogJobs{page: proto.LogPage{Lines: []proto.LogLine{{At: time.Now(), Text: "boom happened", Level: "error", Cursor: "2026-11-18.7"}}, Next: "2026-11-18.7"}}
	e := newLogSearchEnv(t, jobs)
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	base := "/api/v1/workspaces/" + ws + "/services/" + svc + "/logs"
	if code, out := e.do(c, "GET", base+"?q=boom", nil); code != 422 {
		t.Fatalf("no range = %d %v, want 422", code, out)
	}
	from, to := time.Date(2026, 11, 18, 9, 0, 0, 0, time.UTC), time.Date(2026, 11, 18, 10, 0, 0, 0, time.UTC)
	code, out := e.do(c, "GET", base+"?from="+url.QueryEscape(from.Format(time.RFC3339))+"&to="+url.QueryEscape(to.Format(time.RFC3339))+"&q="+url.QueryEscape("$(boom)")+"&level=error", nil)
	lines, _ := out["lines"].([]any)
	if code != 200 || len(lines) != 1 || out["next"] != "2026-11-18.7" {
		t.Fatalf("search = %d %v", code, out)
	}
	jobs.mu.Lock()
	j := jobs.last
	jobs.mu.Unlock()
	if j.Kind != proto.JobLogSearch || j.Logs == nil || j.Logs.ServiceID != svc || j.Logs.Text != "$(boom)" || j.Logs.Level != "error" ||
		!j.Logs.From.Equal(from) || !j.Logs.To.Equal(to) {
		t.Fatalf("job = %+v %+v", j, j.Logs)
	}
	// A minimum level reaches the helper; a level that does not exist is refused.
	rangeQ := "?from=" + url.QueryEscape(from.Format(time.RFC3339)) + "&to=" + url.QueryEscape(to.Format(time.RFC3339))
	if code, out := e.do(c, "GET", base+rangeQ+"&min=warn", nil); code != 200 {
		t.Fatalf("min=warn = %d %v", code, out)
	}
	jobs.mu.Lock()
	minSent := jobs.last.Logs.MinLevel
	jobs.mu.Unlock()
	if minSent != "warn" {
		t.Fatalf("min level sent = %q, want warn", minSent)
	}
	if code, _ := e.do(c, "GET", base+rangeQ+"&min=loud", nil); code != 422 {
		t.Fatalf("min=loud = %d, want 422", code)
	}
	if code, _ := e.do(c, "GET", base+rangeQ+"&level=info", nil); code != 200 {
		t.Fatalf("level=info = %d, want 200", code)
	}
	if code, _ := e.do(c, "GET", base+"/around?cursor=2026-11-18.7", nil); code != 200 {
		t.Fatalf("around = %d", code)
	}
	jobs.mu.Lock()
	j = jobs.last
	jobs.mu.Unlock()
	if j.Kind != proto.JobLogAround || j.Logs.Around != "2026-11-18.7" {
		t.Fatalf("around job = %+v", j.Logs)
	}
}

func TestViewerCannotSearchApp(t *testing.T) {
	e := newLogSearchEnv(t, &fakeLogJobs{})
	c, ws := e.admin()
	proj, _, _, _ := e.project(t, c, ws)
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	from, to := url.QueryEscape(time.Now().Add(-time.Hour).Format(time.RFC3339)), url.QueryEscape(time.Now().Format(time.RFC3339))
	path := "/api/v1/workspaces/" + ws + "/projects/" + proj + "/logs?from=" + from + "&to=" + to
	if code, _ := e.do(viewer, "GET", path, nil); code != 403 {
		t.Fatalf("viewer project logs = %d, want 403", code)
	}
}

func TestOtherWorkspaceCannotSearch(t *testing.T) {
	jobs := &fakeLogJobs{page: proto.LogPage{Lines: []proto.LogLine{{Text: "secret", At: time.Now()}}}}
	e := newLogSearchEnv(t, jobs)
	c, ws := e.admin()
	proj, _, _, _ := e.project(t, c, ws)
	other, err := tenancy.NewStore(e.deps.Pool).CreateWorkspace(context.Background(), e.deps.Pool, "Other")
	if err != nil {
		t.Fatal(err)
	}
	otherProj := uuid.Must(uuid.NewV7())
	if _, err := e.deps.Pool.Exec(context.Background(), `insert into projects (id, workspace_id, name) values ($1, $2, 'Foreign')`, otherProj, other.ID); err != nil {
		t.Fatal(err)
	}
	from, to := url.QueryEscape(time.Now().Add(-time.Hour).Format(time.RFC3339)), url.QueryEscape(time.Now().Format(time.RFC3339))
	// A project that lives in another workspace is not found in this one.
	path := "/api/v1/workspaces/" + ws + "/projects/" + otherProj.String() + "/logs?from=" + from + "&to=" + to
	if code, _ := e.do(c, "GET", path, nil); code != 404 {
		t.Fatalf("other workspace project logs = %d, want 404", code)
	}
	// Own workspace still works for a developer.
	path = "/api/v1/workspaces/" + ws + "/projects/" + proj + "/logs?from=" + from + "&to=" + to + "&q=secret"
	if code, out := e.do(c, "GET", path, nil); code != 200 || out["lines"] == nil {
		t.Fatalf("own project logs = %d %v", code, out)
	}
}

func TestLogCountsHistogram(t *testing.T) {
	e := newLogSearchEnv(t, &fakeLogJobs{})
	c, ws := e.admin()
	_, _, svc, _ := e.project(t, c, ws)
	minute := time.Now().UTC().Truncate(time.Minute).Add(-10 * time.Minute)
	if _, err := e.deps.Pool.Exec(context.Background(), `insert into log_counts (service_id, minute, errors, warns) values ($1, $2, 4, 1)`, svc, minute); err != nil {
		t.Fatal(err)
	}
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/services/"+svc+"/logs/counts?range=1h", nil)
	times, _ := out["times"].([]any)
	errs, _ := out["errors"].([]any)
	if code != 200 || len(times) != 60 || len(errs) != 60 {
		t.Fatalf("counts = %d %v", code, out)
	}
	total := 0.0
	for _, n := range errs {
		total += n.(float64)
	}
	if total != 4 {
		t.Fatalf("errors over the hour = %v, want 4", total)
	}
}

func TestWorkspaceLogsViewerForbidden(t *testing.T) {
	e := newLogSearchEnv(t, &fakeLogJobs{})
	c, ws := e.admin()
	viewer, _ := e.join(c, ws, "viewer@example.com", "viewer")
	if code, _ := e.do(viewer, "GET", "/api/v1/workspaces/"+ws+"/logs?q=timeout", nil); code != 403 {
		t.Fatalf("viewer workspace logs = %d, want 403", code)
	}
}

func TestWorkspaceLogsNeedsThreeCharacters(t *testing.T) {
	e := newLogSearchEnv(t, &fakeLogJobs{})
	c, ws := e.admin()
	if code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/logs?q=to", nil); code != 422 {
		t.Fatalf("short q = %d %v, want 422", code, out)
	}
}

func TestWorkspaceLogsHitsPerAppAndPart(t *testing.T) {
	newest := time.Now().UTC().Add(-3 * time.Minute).Truncate(time.Second)
	jobs := &countingLogJobs{byService: map[string]proto.LogPage{}}
	e := newServerEnvChange(t, nil, func(d *api.Deps) { d.LogJobs = jobs })
	c, ws := e.admin()
	proj, _, svc, _ := e.project(t, c, ws)
	jobs.byService[svc] = proto.LogPage{
		Counts: []proto.LogCountByPart{{ServiceID: svc, Matches: 14, NewestAt: newest}},
		Lines:  []proto.LogLine{{At: newest, Text: "timeout", ServiceID: svc}},
	}
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/logs?q=timeout", nil)
	if code != 200 {
		t.Fatalf("workspace logs = %d %v", code, out)
	}
	hits, _ := out["hits"].([]any)
	if len(hits) != 1 {
		t.Fatalf("hits = %v", out["hits"])
	}
	h := hits[0].(map[string]any)
	if h["appId"] != proj || h["part"] != svc || h["partName"] != "web" || h["matches"] != float64(14) {
		t.Fatalf("hit = %v", h)
	}
	if got, _ := h["newestAt"].(string); !strings.HasPrefix(got, newest.Format(time.RFC3339)[:19]) {
		t.Fatalf("newestAt = %v, want ~%s", h["newestAt"], newest.Format(time.RFC3339))
	}
	if jobs.lastBuckets != 0 {
		t.Fatalf("Buckets = %d, want 0 (counts only)", jobs.lastBuckets)
	}
}

// countingLogJobs returns a canned page per service and records Buckets.
type countingLogJobs struct {
	fakeLogJobs
	byService   map[string]proto.LogPage
	lastBuckets int
}

func (f *countingLogJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last = j
	if j.Logs != nil {
		f.lastBuckets = j.Logs.Buckets
	}
	p := f.page
	if j.Logs != nil {
		if got, ok := f.byService[j.Logs.ServiceID]; ok {
			p = got
		}
	}
	return proto.JobResult{ID: j.ID, OK: true, Step: string(j.Kind), Logs: &p}, nil
}

// An app whose search finds nothing sends empty lists, never null: the
// dashboard reads each as a list (#868).
func TestAppLogSearchWithNothingSendsEmptyLists(t *testing.T) {
	e := newLogSearchEnv(t, &fakeLogJobs{})
	c, ws := e.admin()
	proj, _, _, _ := e.project(t, c, ws)
	from, to := url.QueryEscape(time.Now().Add(-time.Hour).Format(time.RFC3339)), url.QueryEscape(time.Now().Format(time.RFC3339))
	code, out := e.do(c, "GET", "/api/v1/workspaces/"+ws+"/projects/"+proj+"/logs?from="+from+"&to="+to, nil)
	if code != 200 {
		t.Fatalf("search = %d %v", code, out)
	}
	for _, k := range []string{"lines", "buckets", "counts", "missing"} {
		if _, ok := out[k].([]any); !ok {
			t.Fatalf("%s = %#v, want a list", k, out[k])
		}
	}
}
