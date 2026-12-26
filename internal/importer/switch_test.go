// Tests for switching a service, starting it on Dokploy again, the DNS
// records, and finishing a move (design section 7): the switch's order,
// writes up to the stop arriving, a check that blocks the start when the
// sides differ, the estimate, records Stackstead may change, and finish.
package importer_test

import (
	"context"
	"errors"
	"net"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/integrations"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// switchWorld records every step of a switch, in order, in one log. rows
// stands for the Dokploy data: it gains a last write when Dokploy is told
// to stop, as a write that arrives just before the stop.
type switchWorld struct {
	mu         sync.Mutex
	log        []string
	rows       int64
	copied     int64
	forgetFail bool
	lastCopy   []proto.ImportItem
	stopped    []uuid.UUID
	started    []uuid.UUID
	stopErr    error
	failCheck  func(proto.ImportItem) bool
}

func (s *switchWorld) add(line string) {
	s.mu.Lock()
	s.log = append(s.log, line)
	s.mu.Unlock()
}

func (s *switchWorld) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	res := proto.JobResult{ID: j.ID, OK: true, Import: &proto.ImportResult{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch j.Kind {
	case proto.JobImportCopy:
		s.log = append(s.log, "copy "+j.Import.Items[0].Kind)
		s.copied, s.lastCopy = s.rows, j.Import.Items
	case proto.JobImportCheck:
		s.log = append(s.log, "check "+j.Import.Items[0].Kind)
		here := s.copied
		if s.failCheck != nil && s.failCheck(j.Import.Items[0]) {
			here--
		}
		res.Import.Counts = []proto.ImportCount{{Item: j.Import.Items[0].ID, What: "shop.public.orders", There: s.rows, Here: here}}
	case proto.JobImportForget:
		if s.forgetFail {
			return proto.JobResult{}, errors.New("the Dokploy server did not answer")
		}
	case proto.JobImportSurvey:
		for _, it := range j.Import.Items {
			res.Import.Survey = append(res.Import.Survey, proto.SurveyItem{ID: it.ID, Container: it.Name + ".1"})
		}
	}
	return res, nil
}

func (s *switchWorld) Stop(_ context.Context, _ uuid.UUID, svc uuid.UUID) error {
	if s.stopErr != nil {
		return s.stopErr
	}
	s.add("stop-new")
	s.mu.Lock()
	s.stopped = append(s.stopped, svc)
	s.mu.Unlock()
	return nil
}

func (s *switchWorld) Start(_ context.Context, _ uuid.UUID, svcs []uuid.UUID, _ map[uuid.UUID][]string) error {
	s.add("start")
	s.mu.Lock()
	s.started = append(s.started, svcs...)
	s.mu.Unlock()
	return nil
}

// switchReady builds and copies the fake Dokploy's Shop, then wires the
// switch world in.
func (w *world) switchReady(t *testing.T) (string, uuid.UUID, *switchWorld) {
	t.Helper()
	id, project, _, _, err := w.copied(t)
	if err != nil {
		t.Fatal(err)
	}
	s := &switchWorld{rows: 41}
	w.runner.Jobs, w.runner.Here = s, s
	dokployCalled = func(call string) {
		s.mu.Lock()
		if strings.Contains(call, ".stop") {
			s.rows++ // the last write, arriving just before the stop
		}
		s.log = append(s.log, "dokploy "+call)
		s.mu.Unlock()
	}
	t.Cleanup(func() { dokployCalled = func(string) {} })
	return id, project, s
}

func (w *world) itemID(t *testing.T, move, key string) string {
	t.Helper()
	var id string
	if err := w.pool.QueryRow(context.Background(), `select id from import_items where move_id = $1 and key = $2`, move, key).Scan(&id); err != nil {
		t.Fatalf("no item %s: %v", key, err)
	}
	return id
}

func (w *world) itemState(t *testing.T, id string) (string, string) {
	t.Helper()
	var state, detail string
	_ = w.pool.QueryRow(context.Background(), `select state, detail from import_items where id = $1`, id).Scan(&state, &detail)
	return state, detail
}

func TestSwitchOrder(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	if err := w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), w.webAndDB(t, id)); err != nil {
		t.Fatal(err)
	}
	// Both apps that write to the database stop, here and on Dokploy,
	// before its last copy.
	want := []string{"stop-new", "stop-new", "dokploy application.stop a1", "dokploy application.stop a2", "copy postgres", "check postgres", "stop-new", "copy redis", "check redis",
		"dokploy postgres.stop pg1", "dokploy redis.stop rd1", "copy volume", "check volume", "start"}
	if !slices.Equal(s.log, want) {
		t.Fatalf("switch = %v\nwant     %v", s.log, want)
	}
}

func TestWritesUpToStopArrive(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	db := w.itemID(t, id, "postgres:pg1")
	if err := w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), w.webAndDB(t, id)); err != nil {
		t.Fatal(err)
	}
	if state, detail := w.itemState(t, db); state != "switched" {
		t.Fatalf("database %s: %s (log %v)", state, detail, s.log)
	}
	stopApp := slices.Index(s.log, "dokploy application.stop a1")
	firstCopy := slices.Index(s.log, "copy postgres")
	stopDB := slices.Index(s.log, "dokploy postgres.stop pg1")
	if stopApp < 0 || firstCopy < stopApp || stopDB < firstCopy {
		t.Fatalf("the database was not dumped after its app stopped and before it stopped: %v", s.log)
	}
}

func TestTemporaryWritesDoNotSurvive(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	if err := w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), w.webAndDB(t, id)); err != nil {
		t.Fatal(err)
	}
	// The last copy sends the volume again (rsync --delete on the helper),
	// so what the temporary copy wrote is replaced by the Dokploy data.
	if len(s.lastCopy) != 1 || s.lastCopy[0].Kind != "volume" || s.lastCopy[0].Name != "web-uploads" {
		t.Fatalf("last copy = %+v", s.lastCopy)
	}
}

func TestMismatchBlocksStart(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	dokployCalled = func(call string) { s.add("dokploy " + call) } // the last write never arrives
	s.copied = 0
	w.runner.Jobs = &mismatchJobs{s}
	web := w.itemID(t, id, "application:a1")
	_ = w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), w.webAndDB(t, id))
	state, _ := w.itemState(t, web)
	dbState, dbDetail := w.itemState(t, w.itemID(t, id, "postgres:pg1"))
	if state != "failed" || dbState != "failed" || !strings.Contains(dbDetail, "orders") || slices.Contains(s.log, "start") {
		t.Fatalf("web %s, db %s (%q), log %v", state, dbState, dbDetail, s.log)
	}
	for _, l := range s.log {
		if strings.Contains(l, ".start") || strings.Contains(l, ".deploy") {
			t.Fatalf("Dokploy was started again: %v", s.log)
		}
	}
}

// mismatchJobs copies one row short.
type mismatchJobs struct{ *switchWorld }

func (m *mismatchJobs) RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error) {
	res, err := m.switchWorld.RunJob(ctx, server, j, logs)
	if j.Kind == proto.JobImportCopy {
		m.copied--
	}
	return res, err
}

func TestStartOnDokployStackUsesDeploy(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	var item uuid.UUID
	if err := w.pool.QueryRow(context.Background(), `insert into import_items (id, move_id, key, kind, name, dokploy_id, grade, becomes, state)
		values ($1, $2, 'compose:c9', 'compose', 'shop', 'c9', 'comes', '{"kind":"compose","composeType":"stack"}', 'failed') returning id`,
		uuid.Must(uuid.NewV7()), id).Scan(&item); err != nil {
		t.Fatal(err)
	}
	w.must(t, "import.start_on_dokploy", map[string]any{"id": id, "itemId": item})
	if !slices.Contains(s.log, "dokploy compose.deploy c9") {
		t.Fatalf("log = %v", s.log)
	}
}

func TestStartOnDokployApplicationUsesStart(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	w.setState(t, id, "application:a1", "failed") // only a failed switch is started on Dokploy again
	w.must(t, "import.start_on_dokploy", map[string]any{"id": id, "itemId": w.itemID(t, id, "application:a1")})
	if !slices.Contains(s.log, "dokploy application.start a1") {
		t.Fatalf("log = %v", s.log)
	}
}

func TestEstimateFromCopySpeed(t *testing.T) {
	got := importer.Estimate([]proto.CopyStat{{Bytes: 5 << 30, Seconds: 90}, {Bytes: 1 << 20, Seconds: 20}})
	if got != 3*time.Minute {
		t.Fatalf("estimate = %v, want 3m0s (the copies' 110 s plus 30 s a service, in whole minutes)", got)
	}
}

type fakeResolver map[string][]string

func (f fakeResolver) LookupHost(_ context.Context, host string) ([]string, error) {
	if a, ok := f[host]; ok {
		return a, nil
	}
	return nil, &net.DNSError{Err: "no such host", Name: host, IsNotFound: true}
}

func TestRecordsAndCheck(t *testing.T) {
	recs := importer.Records([]string{"shop.example", "www.shop.example"}, "198.51.100.20")
	if len(recs) != 2 || recs[0] != (importer.Record{Host: "shop.example", Type: "A", Value: "198.51.100.20"}) {
		t.Fatalf("records = %+v", recs)
	}
	states := importer.CheckRecords(context.Background(), fakeResolver{"shop.example": {"198.51.100.20"}, "www.shop.example": {"203.0.113.5"}}, recs)
	if !states[0].Done || states[1].Done || !slices.Equal(states[1].Seen, []string{"203.0.113.5"}) {
		t.Fatalf("states = %+v", states)
	}
}

// fakeMove moves only Stackstead's tracked records: www.shop.example was
// changed by hand, none.shop.example has none (#577, #1140).
func fakeMove(_ context.Context, _ uuid.UUID, host, _ string) (string, error) {
	switch host {
	case "www.shop.example":
		return "", integrations.ErrNotOurs
	case "none.shop.example":
		return "none", nil
	}
	return "updated", nil
}

func TestOnlyOurCloudflareRecordsChange(t *testing.T) {
	got := importer.MoveRecords(context.Background(), fakeMove, uuid.Nil, importer.Records([]string{"shop.example", "www.shop.example", "none.shop.example"}, "198.51.100.20"))
	if got["shop.example"] != "updated" || !strings.Contains(got["www.shop.example"], "change it") || !strings.Contains(got["none.shop.example"], "yourself") {
		t.Fatalf("result = %v", got)
	}
}

func (w *world) settle(t *testing.T, id string) {
	t.Helper()
	if _, err := w.pool.Exec(context.Background(), `update import_items set state = case when state = 'stays' then 'stays' else 'switched' end where move_id = $1`, id); err != nil {
		t.Fatal(err)
	}
}

func TestFinishForgetsKeysEvenAfterFailure(t *testing.T) {
	w := newWorld(t)
	id, _, s := w.switchReady(t)
	s.forgetFail = true
	w.settle(t, id)
	out := w.must(t, "import.finish", map[string]any{"id": id})
	var api, priv []byte
	var state string
	_ = w.pool.QueryRow(context.Background(), `select api_key_sealed, ssh_private_sealed, state from import_moves where id = $1`, id).Scan(&api, &priv, &state)
	if api != nil || priv != nil || state != "finished" {
		t.Fatalf("after finish: state %s, keys kept %v %v", state, api != nil, priv != nil)
	}
	left, _ := out["hosts"].([]any)
	if len(left) != 2 || !strings.Contains(left[0].(map[string]any)["removeLine"].(string), "stackstead-move-"+id) {
		t.Fatalf("hosts left with the line = %v", out["hosts"])
	}
}

func TestFinishNeedsEveryItemSettled(t *testing.T) {
	w := newWorld(t)
	id, _, _ := w.switchReady(t)
	if _, err := w.exec(owner, "import.finish", map[string]any{"id": id}); err == nil || !strings.Contains(err.Error(), "switch") {
		t.Fatalf("finish with items not switched = %v", err)
	}
}

func TestDNSPassStoresRecordStates(t *testing.T) {
	w := newWorld(t)
	id, _, _ := w.switchReady(t)
	web := w.itemID(t, id, "application:a1")
	if _, err := w.pool.Exec(context.Background(), `update import_items set state = 'switched' where id = $1`, web); err != nil {
		t.Fatal(err)
	}
	w.runner.CheckDNS(context.Background(), fakeResolver{"shop.example": {"203.0.113.5"}})
	var raw string
	_ = w.pool.QueryRow(context.Background(), `select coalesce(dns::text, '') from import_items where id = $1`, web).Scan(&raw)
	if !strings.Contains(raw, `"host": "shop.example"`) || !strings.Contains(raw, `"value": "198.51.100.20"`) || !strings.Contains(raw, `"done": false`) {
		t.Fatalf("dns = %s", raw)
	}
}

// keyJobs answers a host key read.
type keyJobs struct{ fp string }

func (k keyJobs) RunJob(_ context.Context, _ uuid.UUID, j proto.Job, _ func(proto.JobLog)) (proto.JobResult, error) {
	if j.Kind != proto.JobImportHostKey || j.Import.PrivateKey != nil {
		return proto.JobResult{}, errors.New("not a bare host key read")
	}
	return proto.JobResult{OK: true, Import: &proto.ImportResult{Fingerprint: k.fp}}, nil
}

func TestReadHostKeyStoresFingerprint(t *testing.T) {
	w := newWorld(t)
	id := w.connect(t)
	w.choose(t, id)
	w.runner.Jobs = keyJobs{fp: "SHA256:read"}
	fp, err := w.runner.ReadHostKey(context.Background(), w.ws, uuid.MustParse(id), "")
	if err != nil || fp != "SHA256:read" {
		t.Fatalf("read = %q %v", fp, err)
	}
	w.must(t, "import.confirm_host", map[string]any{"id": id, "dokployServerId": "", "fingerprint": "SHA256:read"})
	// A different key read later undoes the confirmation.
	w.runner.Jobs = keyJobs{fp: "SHA256:other"}
	_, _ = w.runner.ReadHostKey(context.Background(), w.ws, uuid.MustParse(id), "")
	var confirmed bool
	_ = w.pool.QueryRow(context.Background(), `select confirmed_at is not null from import_hosts where move_id = $1 and dokploy_server_id = ''`, id).Scan(&confirmed)
	if confirmed {
		t.Fatal("a changed host key stayed confirmed")
	}
}

// webAndDB is web with its environment's databases, which switch with it.
func (w *world) webAndDB(t *testing.T, id string) []uuid.UUID {
	t.Helper()
	// api (a2) writes to the same database, so it switches with it (#574).
	return []uuid.UUID{uuid.MustParse(w.itemID(t, id, "application:a1")), uuid.MustParse(w.itemID(t, id, "application:a2")),
		uuid.MustParse(w.itemID(t, id, "postgres:pg1")), uuid.MustParse(w.itemID(t, id, "redis:rd1"))}
}

// #2276: a schedule of an app runs inside that app, so once the app switches
// it is no writer of its own, and it switches with it.
func TestAScheduleDoesNotHoldBackItsAppsDatabase(t *testing.T) {
	w := newWorld(t)
	id, project, s := w.switchReady(t)
	ctx := context.Background()
	var env uuid.UUID
	if err := w.pool.QueryRow(ctx, `select environment_id from services where id = $1`, w.service(t, project, "web")).Scan(&env); err != nil {
		t.Fatal(err)
	}
	svc, item := uuid.Must(uuid.NewV7()), uuid.Must(uuid.NewV7())
	if _, err := w.pool.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings)
		values ($1, $2, $3, 'app', 'nightly', 'org/web', 'v1', '{"schedule":"0 3 * * *"}')`, svc, w.ws, env); err != nil {
		t.Fatal(err)
	}
	if _, err := w.pool.Exec(ctx, `insert into import_items (id, move_id, key, kind, name, dokploy_id, grade, becomes, state, service_id)
		values ($1, $2, 'schedule:s1', 'schedule', 'nightly', 's1', 'comes', '{"kind":"scheduled","of":"a1"}', 'planned', $3)`, item, id, svc); err != nil {
		t.Fatal(err)
	}
	if err := w.runner.Switch(ctx, w.ws, uuid.MustParse(id), w.webAndDB(t, id)); err != nil {
		t.Fatal(err)
	}
	if state, detail := w.itemState(t, item.String()); state != "switched" {
		t.Fatalf("the schedule is %s %s", state, detail)
	}
	if !slices.Contains(s.started, svc) {
		t.Fatal("the schedule was not started")
	}
}

// Its app left behind still writes: the database waits for it, as before.
func TestAScheduleOfAnAppLeftBehindIsNotForgotten(t *testing.T) {
	w := newWorld(t)
	id, _, _ := w.switchReady(t)
	picked := w.webAndDB(t, id)
	_ = w.runner.Switch(context.Background(), w.ws, uuid.MustParse(id), []uuid.UUID{picked[0], picked[2], picked[3]}) // api (a2) is not picked
	if state, detail := w.itemState(t, picked[2].String()); state != "failed" || !strings.Contains(detail, "apps that use it") {
		t.Fatalf("the database: %s %s", state, detail)
	}
}

// #2275: files go into the volume the part mounts, whatever its name.
func TestFilesGoIntoTheVolumeThePartMounts(t *testing.T) {
	adopted := strings.Repeat("3f2a9c0d", 8)
	for name, vol := range map[string]string{
		"an underscore": `{"name":"web_uploads","path":"/u"}`, "a dot": `{"name":"web.data","path":"/u"}`, "a digit": `{"name":"1data","path":"/u"}`,
		"adopted": `{"name":"` + adopted + `","path":"/u","adopted":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			id, project, s := w.switchReady(t)
			ctx := context.Background()
			web := w.service(t, project, "web")
			if _, err := w.pool.Exec(ctx, `update services set settings = jsonb_set(settings, '{volumes}', jsonb_build_array($2::jsonb)) where id = $1`, web, vol); err != nil {
				t.Fatal(err)
			}
			if err := w.runner.Switch(ctx, w.ws, uuid.MustParse(id), w.webAndDB(t, id)); err != nil {
				t.Fatal(err)
			}
			var env uuid.UUID
			var v services.Volume
			if err := w.pool.QueryRow(ctx, `select environment_id, settings->'volumes'->0 from services where id = $1`, web).Scan(&env, &v); err != nil {
				t.Fatal(err)
			}
			if want := deploys.PartVolume(env, v); len(s.lastCopy) != 1 || s.lastCopy[0].Into != want {
				t.Fatalf("copied into %+v, the part mounts %s", s.lastCopy, want)
			}
		})
	}
}
