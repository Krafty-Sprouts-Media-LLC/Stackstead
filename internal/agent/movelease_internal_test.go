// A move's quiet time held as a lease (#546), against a fake Docker and a
// fake Redis: it ends by itself when not renewed, never once disarmed,
// never undoes after a commit, catches a lapsed pause, and survives a
// helper restart.
package agent

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// leaseDocker is a fake Docker and a fake Redis that answers CLIENT PAUSE,
// CLIENT UNPAUSE and INFO server.
type leaseDocker struct {
	mu      sync.Mutex
	cs      map[string]*proto.ContainerState // by name
	runID   string
	paused  bool
	pauses  []string
	unpause int
	failSQL bool
	sql     []string
	// listGate, when set, holds the next List of every container until a
	// copy stops or 300 ms pass; listed says that List began.
	listGate chan struct{}
	listed   chan struct{}
}

func newLeaseDocker() *leaseDocker {
	return &leaseDocker{cs: map[string]*proto.ContainerState{}, runID: "run-1"}
}

func (d *leaseDocker) Pull(context.Context, string, *proto.RegistryAuth) error        { return nil }
func (d *leaseDocker) EnsureNetwork(context.Context, string, map[string]string) error { return nil }
func (d *leaseDocker) EnsureVolume(context.Context, string, map[string]string) error  { return nil }
func (d *leaseDocker) Start(_ context.Context, s proto.DesiredService, name string) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.cs[name] = &proto.ContainerState{Name: name, ServiceID: s.ID, State: "running"}
	return name, nil
}
func (d *leaseDocker) Stop(_ context.Context, name string, _ time.Duration) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	if c, ok := d.cs[name]; ok {
		c.State = "exited"
	}
	if d.listGate != nil {
		close(d.listGate)
		d.listGate = nil
	}
	return nil
}
func (d *leaseDocker) Restart(context.Context, string, time.Duration) error { return nil }
func (d *leaseDocker) Remove(_ context.Context, name string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.cs, name)
	return nil
}
func (d *leaseDocker) List(_ context.Context, id string) ([]proto.ContainerState, error) {
	d.mu.Lock()
	if gate := d.listGate; gate != nil && id == "" {
		close(d.listed)
		d.mu.Unlock()
		select {
		case <-gate:
		case <-time.After(300 * time.Millisecond):
		}
		d.mu.Lock()
		d.listGate = nil
	}
	defer d.mu.Unlock()
	var out []proto.ContainerState
	for _, c := range d.cs {
		if id == "" || id == c.ServiceID {
			out = append(out, *c)
		}
	}
	return out, nil
}
func (d *leaseDocker) Exec(context.Context, string, proto.DesiredService, []string, time.Duration) (string, int, error) {
	return "", 0, nil
}
func (d *leaseDocker) RemoveImage(context.Context, string) error { return nil }
func (d *leaseDocker) Usage(context.Context, string) (float64, int64, error) {
	return 0, 0, nil
}
func (d *leaseDocker) Stats(context.Context, string) (proto.ContainerStats, error) {
	return proto.ContainerStats{}, nil
}
func (d *leaseDocker) Health(context.Context, string, proto.HealthCheck, time.Duration) error {
	return nil
}
func (d *leaseDocker) Listening(context.Context, string) ([]int, error) { return nil, nil }
func (d *leaseDocker) Address(context.Context, string) (string, error)  { return "", nil }
func (d *leaseDocker) Logs(context.Context, string, time.Time, bool) (<-chan proto.LogLine, error) {
	ch := make(chan proto.LogLine)
	close(ch)
	return ch, nil
}

func (d *leaseDocker) ExecIn(_ context.Context, _ string, cmd []string, stdin io.Reader, stdout io.Writer) (string, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	line := strings.Join(cmd, " ")
	switch {
	case strings.Contains(line, "CLIENT PAUSE"):
		d.paused = true
		d.pauses = append(d.pauses, line[strings.Index(line, "CLIENT PAUSE"):])
		_, _ = io.WriteString(stdout, "OK\n")
	case strings.Contains(line, "CLIENT UNPAUSE"):
		d.paused = false
		d.unpause++
		_, _ = io.WriteString(stdout, "OK\n")
	case strings.Contains(line, "INFO server"):
		_, _ = io.WriteString(stdout, "# Server\r\nredis_version:8.0.0\r\nrun_id:"+d.runID+"\r\n")
	case cmd[0] == "psql":
		if stdin != nil {
			b, _ := io.ReadAll(stdin)
			d.sql = append(d.sql, string(b))
		}
		if d.failSQL {
			return "ERROR:  no", errors.New("exit 3")
		}
	}
	return "", nil
}

func (d *leaseDocker) running(id string) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, c := range d.cs {
		if c.ServiceID == id && c.State == "running" {
			return true
		}
	}
	return false
}

type leaseWorld struct {
	t     *testing.T
	d     *leaseDocker
	r     *Reconciler
	now   time.Time
	dir   string
	tgURL string
	tg    []proto.MoveTelegram
}

func newLeaseWorld(t *testing.T) *leaseWorld {
	t.Helper()
	// A short folder: the "move end" socket lives in it.
	dir, err := os.MkdirTemp("", "ssl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	w := &leaseWorld{t: t, d: newLeaseDocker(), now: time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC), dir: dir}
	w.restart()
	des := proto.Desired{Revision: 1, Services: []proto.DesiredService{
		{ID: "cache", Name: "cache", Image: "redis:8", Replicas: 1},
		{ID: "files", Name: "files", Image: "app", Replicas: 1},
		{ID: "web", Name: "web", Image: "app", Replicas: 1},
	}}
	w.r.mu.Lock()
	w.r.desired = des
	w.r.mu.Unlock()
	if err := saveJSON(w.dir, desiredFile, des); err != nil {
		t.Fatal(err)
	}
	for _, sv := range des.Services {
		_, _ = w.d.Start(context.Background(), sv, proto.ContainerName(sv, 1))
	}
	return w
}

// restart is a helper that starts again on the same state folder.
func (w *leaseWorld) restart() {
	w.t.Helper()
	r, err := NewReconciler(w.d, w.dir)
	if err != nil {
		w.t.Fatal(err)
	}
	r.Now = func() time.Time { return w.now }
	r.MotdPath = filepath.Join(w.dir, "motd.d", "stackstead-move")
	r.TelegramURL = w.tgURL
	w.r = r
}

func (w *leaseWorld) job(op string, q proto.MoveQuietJob) proto.JobResult {
	w.t.Helper()
	q.MoveID, q.Op = "m1", op
	return w.r.RunJob(context.Background(), proto.Job{ID: "j", Kind: proto.JobMoveQuiet, MoveQuiet: &q})
}

func (w *leaseWorld) arm() {
	w.t.Helper()
	res := w.job(proto.MoveQuietArm, proto.MoveQuietJob{App: "Shop", To: "B", From: "A", Telegram: w.tg, ForMs: (10 * time.Minute).Milliseconds(),
		Redis: []proto.DBRef{{ServiceID: "cache", Engine: "redis"}}, Stop: []string{"files"}, Services: []string{"cache", "files", "web"}})
	if !res.OK || !res.MoveQuiet.Quiet {
		w.t.Fatalf("arm: %+v %+v", res, res.MoveQuiet)
	}
}

func (w *leaseWorld) tick(d time.Duration) {
	w.now = w.now.Add(d)
	w.r.leaseTick(context.Background())
}

func (w *leaseWorld) leaseOnDisk() bool {
	_, err := os.Stat(filepath.Join(w.dir, leaseFile))
	return err == nil
}

func TestLeaseEndsByItselfWhenNotRenewed(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	if !w.d.paused || w.d.running("files") || !w.d.running("web") {
		t.Fatalf("after arm: paused %v files %v web %v", w.d.paused, w.d.running("files"), w.d.running("web"))
	}
	// Healing leaves the stopped part stopped.
	if err := w.r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w.d.running("files") {
		t.Fatal("a heal started a part the quiet time stopped")
	}
	for range 11 {
		w.tick(10 * time.Second) // renewals inside the 25 seconds
	}
	if res := w.job(proto.MoveQuietRenew, proto.MoveQuietJob{}); !res.MoveQuiet.Quiet {
		t.Fatalf("renew: %+v", res.MoveQuiet)
	}
	for range 12 {
		w.tick(10 * time.Second)
	}
	if !w.d.paused || !w.leaseOnDisk() {
		t.Fatal("the lease ended before two minutes without a renewal")
	}
	w.tick(10 * time.Second)
	if w.d.paused || !w.d.running("files") || w.leaseOnDisk() {
		t.Fatalf("after two minutes without a renewal: paused %v files %v lease %v", w.d.paused, w.d.running("files"), w.leaseOnDisk())
	}
	res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{})
	if res.MoveQuiet.Quiet || !strings.Contains(res.MoveQuiet.NotQuiet, "stopped renewing") {
		t.Fatalf("disarm after the lease ran out: %+v", res.MoveQuiet)
	}
	if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); res.OK {
		t.Fatal("a commit after the lease ran out was taken")
	}
}

func TestLeaseHardLimit(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	for range 59 {
		w.tick(10 * time.Second)
		w.job(proto.MoveQuietRenew, proto.MoveQuietJob{})
	}
	if !w.leaseOnDisk() {
		t.Fatal("the lease ended before its hard limit")
	}
	w.tick(11 * time.Second)
	if w.leaseOnDisk() {
		t.Fatal("the lease outlived its hard limit")
	}
}

func TestDisarmedLeaseWaitsAndCommitNeverUndoes(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	w.tick(10 * time.Second)
	res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{})
	if !res.MoveQuiet.Quiet || !res.MoveQuiet.Disarmed || len(res.MoveQuiet.Redis) != 1 || res.MoveQuiet.Redis[0].ArmRunID != "run-1" {
		t.Fatalf("disarm: %+v", res.MoveQuiet)
	}
	if last := w.d.pauses[len(w.d.pauses)-1]; !strings.Contains(last, "CLIENT PAUSE 600000 WRITE") {
		t.Fatalf("a disarmed pause is %q", last)
	}
	// No renewals, far past the hard limit: still quiet.
	for range 6 * 60 {
		w.tick(10 * time.Second)
	}
	if !w.d.paused || w.d.running("files") || !w.leaseOnDisk() {
		t.Fatal("a disarmed lease ended by itself")
	}
	// The helper restarts after the commit was written, before it answered.
	if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); !res.OK || !res.MoveQuiet.Committed {
		t.Fatalf("commit: %+v", res)
	}
	w.restart()
	if s := w.r.LeaseState(); s == nil || !s.Committed {
		t.Fatalf("after a restart the lease is %+v", s)
	}
	if err := w.r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w.d.running("files") {
		t.Fatal("a restarted helper started a part the committed move stopped")
	}
	res = w.job(proto.MoveQuietUndo, proto.MoveQuietJob{Why: "End the quiet time on A"})
	if res.OK || !strings.Contains(res.Message, "Shop has moved to B") {
		t.Fatalf("undo after a commit: %+v", res)
	}
	if !w.d.paused || w.d.unpause != 0 {
		t.Fatal("an undo after a commit gave the writes back")
	}
	// A's new desired state drops the parts; once they are gone the lease ends.
	w.r.mu.Lock()
	w.r.desired = proto.Desired{Revision: 2}
	w.r.mu.Unlock()
	w.tick(10 * time.Second)
	if !w.leaseOnDisk() {
		t.Fatal("the lease ended while the parts were still on the server")
	}
	if err := w.r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	w.tick(10 * time.Second)
	if w.leaseOnDisk() || w.d.unpause != 0 {
		t.Fatalf("after the parts left: lease %v unpauses %d", w.leaseOnDisk(), w.d.unpause)
	}
	// #1397 item 1: with the lease gone, an undo is still refused, also
	// after a restart, and a repeated commit is still taken (item 5).
	for range 2 {
		if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{}); res.OK || res.MoveQuiet.Undone || !strings.Contains(res.Message, "was committed") {
			t.Fatalf("undo after the committed lease ended: %+v", res)
		}
		if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); !res.OK || !res.MoveQuiet.Committed {
			t.Fatalf("a repeated commit: %+v", res)
		}
		w.restart()
	}
}

func TestLapsedPauseAnswersNotQuiet(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	w.tick(26 * time.Second) // the helper was away past the pause
	res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{})
	if res.MoveQuiet.Quiet || res.MoveQuiet.Disarmed || !strings.Contains(res.MoveQuiet.NotQuiet, "lapsed") {
		t.Fatalf("disarm after a lapse: %+v", res.MoveQuiet)
	}

	w = newLeaseWorld(t)
	w.arm()
	w.d.runID = "run-2" // Redis restarted
	w.tick(10 * time.Second)
	res = w.job(proto.MoveQuietStill, proto.MoveQuietJob{})
	if res.MoveQuiet.Quiet || !strings.Contains(res.MoveQuiet.NotQuiet, "restarted") ||
		res.MoveQuiet.Redis[0].RunID != "run-2" || res.MoveQuiet.Redis[0].ArmRunID != "run-1" {
		t.Fatalf("still after a Redis restart: %+v", res.MoveQuiet)
	}
}

func TestLeaseSurvivesAHelperRestart(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	w.tick(10 * time.Second)
	w.restart()
	if err := w.r.Heal(context.Background()); err != nil {
		t.Fatal(err)
	}
	if w.d.running("files") {
		t.Fatal("a restarted helper started a part the quiet time stopped")
	}
	// Back within the pause: still quiet, and renewals go on.
	w.tick(10 * time.Second)
	if res := w.job(proto.MoveQuietRenew, proto.MoveQuietJob{}); !res.MoveQuiet.Quiet {
		t.Fatalf("renew after a short restart: %+v", res.MoveQuiet)
	}
	// Away longer than a pause: a lapse, by the wall clock it wrote.
	w.restart()
	w.tick(40 * time.Second)
	if res := w.job(proto.MoveQuietRenew, proto.MoveQuietJob{}); res.MoveQuiet.Quiet || !strings.Contains(res.MoveQuiet.NotQuiet, "lapsed") {
		t.Fatalf("renew after a long restart: %+v", res.MoveQuiet)
	}
	// The control server puts back: everything is given back.
	res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{Why: "Put back to A."})
	if !res.OK || !res.MoveQuiet.Undone || w.d.paused || !w.d.running("files") || w.leaseOnDisk() {
		t.Fatalf("undo: %+v paused %v files %v", res.MoveQuiet, w.d.paused, w.d.running("files"))
	}
}

func TestUndoGoesOnUntilEveryStepIsDone(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	w.r.lease.Undo = append([]undoStep{{Kind: undoSQL, ServiceID: "web", Owner: "shop", DB: "orders", SQL: "grant x to y;"}}, w.r.lease.Undo...)
	w.d.failSQL = true
	res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{Why: "Put back to A."})
	if !res.OK || res.MoveQuiet.Undone || !w.leaseOnDisk() {
		t.Fatalf("undo with a step failing: %+v", res.MoveQuiet)
	}
	if w.d.paused || !w.d.running("files") {
		t.Fatal("the other steps waited for the one that failed")
	}
	if s := w.r.LeaseState(); s == nil || !s.Ending {
		t.Fatalf("lease state %+v", s)
	}
	w.d.failSQL = false
	w.tick(10 * time.Second)
	if w.leaseOnDisk() {
		t.Fatal("the undo was not finished by the helper itself")
	}
}

func TestLeaseRefusesUserJobsAndChanges(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	db := proto.DBRef{ServiceID: "web", Engine: "postgres", User: "shop", Name: "orders"}
	res := w.r.RunJob(context.Background(), proto.Job{ID: "u", Kind: proto.JobDBUser, DBUser: &proto.DBUserJob{Op: proto.DBUserEnsure, Database: db,
		User: "shop_web", Password: strings.Repeat("Ab3d", 8)}})
	if res.OK || !strings.Contains(res.Message, "Shop is moving; its database users are left as they are") {
		t.Fatalf("ensure under a lease: %+v", res)
	}
	res = w.r.RunJob(context.Background(), proto.Job{ID: "q", Kind: proto.JobDBQuery, DBQuery: &proto.DBQueryJob{Database: db, Mode: proto.DBQueryRun, SQL: "delete from t"}})
	if res.DBQuery == nil || !strings.Contains(res.DBQuery.Error, "Shop is moving to B. Database changes open again") {
		t.Fatalf("change under a lease: %+v", res)
	}
	res = w.r.RunJob(context.Background(), proto.Job{ID: "mk", Kind: proto.JobDBMake, DBMake: &proto.DBMakeJob{Database: db, Name: "extra"}})
	if res.OK || !strings.Contains(res.Message, "Shop is moving to B. Databases can be added again once the move ends.") {
		t.Fatalf("new database under a lease: %+v", res)
	}
	if s := w.r.LeaseState(); s == nil || s.MoveID != "m1" {
		t.Fatalf("hello's lease = %+v", s)
	}
	if res := w.job(proto.MoveQuietArm, proto.MoveQuietJob{ForMs: 1000}); !res.OK {
		t.Fatalf("arming the same move again: %+v", res)
	}
	res = w.r.RunJob(context.Background(), proto.Job{ID: "a", Kind: proto.JobMoveQuiet, MoveQuiet: &proto.MoveQuietJob{MoveID: "m2", Op: proto.MoveQuietArm, ForMs: 1000}})
	if res.OK {
		t.Fatal("a second move armed over the first")
	}
}

// A heal that began before the arm named a part, and lists the copies
// after the arm stopped it, must not start it again (#1396 review).
func TestQuietStopDoesNotRaceAHeal(t *testing.T) {
	w := newLeaseWorld(t)
	w.d.mu.Lock()
	w.d.listGate, w.d.listed = make(chan struct{}), make(chan struct{})
	listed := w.d.listed
	w.d.mu.Unlock()
	healed := make(chan error, 1)
	go func() { healed <- w.r.Heal(context.Background()) }()
	<-listed // the heal copied the quiet parts (none yet) and is listing
	w.arm()
	if err := <-healed; err != nil {
		t.Fatal(err)
	}
	for range 3 {
		if err := w.r.Heal(context.Background()); err != nil {
			t.Fatal(err)
		}
	}
	if w.d.running("files") {
		t.Fatal("a heal running during the arm started the part the quiet time stopped")
	}
}

// #1429 review: an undo that reaches the helper before the arm it was sent
// after (the move was stopped while A was being armed) ends the move here:
// the arm is then refused and nothing is made quiet, also after a restart.
func TestArmAfterTheMoveEndedIsRefused(t *testing.T) {
	w := newLeaseWorld(t)
	if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{Why: "Stopped by o@example.com."}); !res.OK || !res.MoveQuiet.Undone {
		t.Fatalf("undo with no lease: %+v", res)
	}
	armJob := proto.MoveQuietJob{App: "Shop", To: "B", From: "A", ForMs: (10 * time.Minute).Milliseconds(),
		Redis: []proto.DBRef{{ServiceID: "cache", Engine: "redis"}}, Stop: []string{"files"}, Services: []string{"cache", "files", "web"}}
	res := w.job(proto.MoveQuietArm, armJob)
	if res.OK || !strings.Contains(res.Message, "already ended here: Stopped by o@example.com.") {
		t.Fatalf("arm after the undo: %+v", res)
	}
	if w.d.paused || !w.d.running("files") || w.leaseOnDisk() {
		t.Fatalf("after a refused arm: paused %v files %v lease %v", w.d.paused, w.d.running("files"), w.leaseOnDisk())
	}
	w.restart()
	if res := w.job(proto.MoveQuietArm, armJob); res.OK {
		t.Fatal("an arm after the undo was taken after a restart")
	}
	// Another move arms as before.
	q := armJob
	q.MoveID, q.Op = "m2", proto.MoveQuietArm
	if res := w.r.RunJob(context.Background(), proto.Job{ID: "j", Kind: proto.JobMoveQuiet, MoveQuiet: &q}); !res.OK || !res.MoveQuiet.Quiet {
		t.Fatalf("another move's arm: %+v", res)
	}
}

// #1433 review 2: a Redis pause that lapses after the disarm (Redis
// restarted) refuses the commit, so the control server holds the move for
// an owner's choice. The lease stays held while both servers stop the app.
// Keep A brings the parts back first, so the undo gives the writes back for
// real (the SQL runs, Redis unpaused, the stopped part runs); Keep B's undo
// ends the lease with the parts gone, and the next move can arm.
func TestLapseAfterTheDisarmRefusesTheCommit(t *testing.T) {
	for _, keepA := range []bool{false, true} {
		t.Run(map[bool]string{false: "parts gone (keep B)", true: "parts back on A (for #1470)"}[keepA], func(t *testing.T) {
			w := newLeaseWorld(t)
			w.arm()
			w.r.lease.Undo = append([]undoStep{{Kind: undoSQL, ServiceID: "web", Owner: "shop", DB: "orders", SQL: "grant shop_data to shop; alter role shop reset default_transaction_read_only;"}},
				w.r.lease.Undo...)
			if res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{}); !res.MoveQuiet.Disarmed {
				t.Fatalf("disarm: %+v", res.MoveQuiet)
			}
			w.d.runID = "run-2" // Redis restarted after the disarm
			w.tick(10 * time.Second)
			res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{})
			if res.OK || res.MoveQuiet.Committed || !strings.Contains(res.MoveQuiet.NotQuiet, "restarted") || w.r.lease.committed() {
				t.Fatalf("commit after a lapse: %+v %+v", res, res.MoveQuiet)
			}
			// Waiting for the choice: neither server runs the app.
			desired := w.r.desired
			w.r.mu.Lock()
			w.r.desired = proto.Desired{Revision: 2}
			w.r.mu.Unlock()
			for name := range w.d.cs {
				_ = w.d.Remove(context.Background(), name)
			}
			w.tick(10 * time.Second)
			if !w.leaseOnDisk() {
				t.Fatal("the lease ended while the owner chooses")
			}
			w.d.mu.Lock()
			w.d.sql = nil
			w.d.mu.Unlock()
			if keepA {
				desired.Revision = 3
				w.r.mu.Lock()
				w.r.desired = desired
				w.r.mu.Unlock()
				if err := w.r.Heal(context.Background()); err != nil {
					t.Fatal(err)
				}
			}
			res = w.job(proto.MoveQuietUndo, proto.MoveQuietJob{Why: "The copy was kept."})
			if !res.OK || !res.MoveQuiet.Undone || w.leaseOnDisk() {
				t.Fatalf("undo after the choice: %+v", res.MoveQuiet)
			}
			w.d.mu.Lock()
			ran := strings.Join(w.d.sql, "\n")
			w.d.mu.Unlock()
			if !keepA {
				if res := w.job(proto.MoveQuietArm, proto.MoveQuietJob{App: "Shop", To: "B", From: "A", ForMs: time.Minute.Milliseconds()}); res.OK {
					// The same move id is refused once ended; another move arms.
					t.Fatalf("an arm for the ended move: %+v", res)
				}
				q := proto.MoveQuietJob{MoveID: "m2", Op: proto.MoveQuietArm, App: "Shop", To: "B", From: "A", ForMs: time.Minute.Milliseconds()}
				if res := w.r.RunJob(context.Background(), proto.Job{ID: "j2", Kind: proto.JobMoveQuiet, MoveQuiet: &q}); !res.OK || !res.MoveQuiet.Quiet {
					t.Fatalf("a second move from A: %+v %+v", res, res.MoveQuiet)
				}
				return
			}
			if !strings.Contains(ran, "grant shop_data to shop") || !strings.Contains(ran, "reset default_transaction_read_only") {
				t.Fatalf("the writes were not given back on A: %q", ran)
			}
			if w.d.paused || !w.d.running("files") || !w.d.running("web") || !w.d.running("cache") {
				t.Fatalf("after Keep A: paused %v files %v web %v cache %v", w.d.paused, w.d.running("files"), w.d.running("web"), w.d.running("cache"))
			}
		})
	}
}

// #1467 item 6: a second move that ends on the same helper does not wipe
// out how the first one ended. A late undo or commit for the first move,
// also after a restart, still hears "committed", and its arm is refused.
func TestEndedMovesAreRememberedPastTheNext(t *testing.T) {
	w := newLeaseWorld(t)
	w.r.leaseMu.Lock()
	if err := w.r.setEnded(leaseEnded{MoveID: "m1", Why: "committed"}); err != nil {
		t.Fatal(err)
	}
	w.r.leaseMu.Unlock()
	// A second move is undone here with nothing held: it is now the last.
	q := proto.MoveQuietJob{MoveID: "m2", Op: proto.MoveQuietUndo, Why: "the move to C was cancelled"}
	if res := w.r.RunJob(context.Background(), proto.Job{ID: "u", Kind: proto.JobMoveQuiet, MoveQuiet: &q}); !res.OK || !res.MoveQuiet.Undone {
		t.Fatalf("undo of m2: %+v", res)
	}
	for range 2 {
		if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{}); res.OK || !res.MoveQuiet.Committed {
			t.Fatalf("a late undo of the first move: %+v", res)
		}
		if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); !res.OK || !res.MoveQuiet.Committed {
			t.Fatalf("a late commit of the first move: %+v", res)
		}
		if res := w.job(proto.MoveQuietArm, proto.MoveQuietJob{ForMs: 1000}); res.OK || !strings.Contains(res.Message, "already ended") {
			t.Fatalf("a late arm of the first move: %+v", res)
		}
		w.restart()
	}
	if e, ok := w.r.endedFor("m2"); !ok || e.Why != "the move to C was cancelled" {
		t.Fatalf("m2 ended as %+v %v", e, ok)
	}
}

// The earlier ended moves are kept to the newest endedPastKeep, and a
// damaged file of them never stops the helper starting.
func TestEndedPastIsCappedAndADamagedFileIsForgotten(t *testing.T) {
	w := newLeaseWorld(t)
	w.r.leaseMu.Lock()
	for i := range endedPastKeep + 5 {
		if err := w.r.setEnded(leaseEnded{MoveID: fmt.Sprintf("m%d", i), Why: "committed"}); err != nil {
			t.Fatal(err)
		}
	}
	w.r.leaseMu.Unlock()
	if n := len(w.r.endedPast); n != endedPastKeep {
		t.Fatalf("%d earlier moves kept, want %d", n, endedPastKeep)
	}
	if _, ok := w.r.endedFor("m0"); ok {
		t.Fatal("the oldest move outlived the cap")
	}
	if _, ok := w.r.endedFor(fmt.Sprintf("m%d", endedPastKeep+3)); !ok {
		t.Fatal("a recent earlier move was forgotten")
	}
	if err := os.WriteFile(filepath.Join(w.dir, endedPastFile), []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	w.restart()
	if len(w.r.endedPast) != 0 {
		t.Fatal("a damaged file was read")
	}
	if _, ok := w.r.endedFor(fmt.Sprintf("m%d", endedPastKeep+4)); !ok {
		t.Fatal("the last ended move was lost with the damaged earlier ones")
	}
}

// A save that fails (a full disk) must not make the running helper forget
// a commit: the answer is in memory first (review of #1524).
func TestEndedIsKeptInMemoryWhenItsSaveFails(t *testing.T) {
	w := newLeaseWorld(t)
	w.r.leaseMu.Lock()
	defer w.r.leaseMu.Unlock()
	if err := w.r.setEnded(leaseEnded{MoveID: "m0", Why: "committed"}); err != nil {
		t.Fatal(err)
	}
	// A folder where the file goes: both saves fail from here on.
	for _, f := range []string{endedPastFile, endedFile} {
		_ = os.Remove(filepath.Join(w.dir, f))
		if err := os.Mkdir(filepath.Join(w.dir, f), 0o700); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.r.setEnded(leaseEnded{MoveID: "m1", Why: "committed"}); err == nil {
		t.Fatal("a failed save was not reported")
	}
	for _, id := range []string{"m0", "m1"} {
		if e, ok := w.r.endedFor(id); !ok || e.Why != "committed" {
			t.Fatalf("%s is %+v %v after a failed save", id, e, ok)
		}
	}
}

// An undo for a move that committed, asked while a later move holds the
// lease, is refused as committed, never answered "undone" (review of #1524).
func TestUndoOfACommittedMoveWhileAnotherHoldsTheLease(t *testing.T) {
	w := newLeaseWorld(t)
	w.r.leaseMu.Lock()
	err := w.r.setEnded(leaseEnded{MoveID: "m1", Why: "committed"})
	w.r.leaseMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	q := proto.MoveQuietJob{MoveID: "m2", Op: proto.MoveQuietArm, App: "Shop", To: "B", From: "A", ForMs: time.Minute.Milliseconds()}
	if res := w.r.RunJob(context.Background(), proto.Job{ID: "a", Kind: proto.JobMoveQuiet, MoveQuiet: &q}); !res.OK {
		t.Fatalf("arm m2: %+v", res)
	}
	if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{}); res.OK || res.MoveQuiet.Undone || !res.MoveQuiet.Committed {
		t.Fatalf("undo of the committed m1 while m2 is armed: %+v %+v", res, res.MoveQuiet)
	}
	if res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{}); !res.OK || !res.MoveQuiet.Committed {
		t.Fatalf("a repeated commit of m1 while m2 is armed: %+v %+v", res, res.MoveQuiet)
	}
}

// #1467 item 11: a Redis restart after the last renewal tick, with the
// commit before the next tick, is seen by the commit itself: refused, never
// committed over.
func TestCommitLooksAtRedisItself(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	if res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{}); !res.MoveQuiet.Disarmed {
		t.Fatalf("disarm: %+v", res.MoveQuiet)
	}
	w.d.runID = "run-2" // restarted, and no tick has run since
	res := w.job(proto.MoveQuietCommit, proto.MoveQuietJob{})
	if res.OK || res.MoveQuiet.Committed || !strings.Contains(res.MoveQuiet.NotQuiet, "restarted") || w.r.lease.committed() {
		t.Fatalf("commit right after a restart: %+v %+v", res, res.MoveQuiet)
	}
}

// TestMoveHoldKeepsTheHelperVersion: the helper keeps its version while a
// move holds the server or its record is damaged, and not after (#1408
// item 6).
func TestMoveHoldKeepsTheHelperVersion(t *testing.T) {
	w := newLeaseWorld(t)
	if why := w.r.MoveHold(); why != "" {
		t.Fatalf("held with no move: %q", why)
	}
	w.arm()
	if w.r.MoveHold() == "" {
		t.Fatal("not held under a lease")
	}
	if res := w.job(proto.MoveQuietDisarm, proto.MoveQuietJob{}); !res.OK {
		t.Fatalf("disarm: %+v", res)
	}
	if w.r.MoveHold() == "" {
		t.Fatal("not held once disarmed")
	}
	if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{Why: "Put back to A."}); !res.OK || w.leaseOnDisk() {
		t.Fatalf("undo: %+v", res.MoveQuiet)
	}
	if why := w.r.MoveHold(); why != "" {
		t.Fatalf("still held after the move ended: %q", why)
	}
	w.r.mu.Lock()
	w.r.leaseDamaged = "test"
	w.r.mu.Unlock()
	if w.r.MoveHold() == "" {
		t.Fatal("not held with a damaged move record")
	}
}

// #1525: the helper stops between keeping how a move ended and removing its
// lease. It starts again knowing the end, with no lease, and holds nothing.
func TestAnEndKeptBeforeTheLeaseWentIsKnown(t *testing.T) {
	w := newLeaseWorld(t)
	w.arm()
	w.r.leaseMu.Lock()
	err := w.r.setEnded(leaseEnded{MoveID: w.r.lease.MoveID, Why: "committed", Armed: w.r.lease.Armed})
	w.r.leaseMu.Unlock()
	if err != nil {
		t.Fatal(err)
	}
	w.restart()
	if w.r.lease != nil || w.r.MoveHold() != "" {
		t.Fatalf("still held after the end was kept: %+v", w.r.lease)
	}
	if _, err := os.Stat(filepath.Join(w.r.StateDir, leaseFile)); !os.IsNotExist(err) {
		t.Fatalf("the ended lease is still on disk: %v", err)
	}
	if res := w.job(proto.MoveQuietUndo, proto.MoveQuietJob{}); res.OK || !res.MoveQuiet.Committed {
		t.Fatalf("a late undo: %+v", res)
	}
}
