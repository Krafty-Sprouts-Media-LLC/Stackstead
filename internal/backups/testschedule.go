// Restore-test schedule (Phase 8 rest, task 3): when Stackstead runs a restore
// test of every backed-up database, Redis and volume, how often the workspace
// asks for it, and what the Backups page shows about the last result.
package backups

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// How often a workspace runs restore tests.
const (
	TestsWeek  = "week"
	TestsMonth = "month"
	TestsNever = "never"
)

// bigPartBytes is the size at which a part is tested only monthly, even when
// the workspace asks for every week (parent Phase 8 spec).
const bigPartBytes = 20 << 30 // 20 GiB

// nonePassDays is how long a backed-up part may go without a passed restore
// test before people are told, while tests are on.
const nonePassDays = 35

// TestSlot is when restore tests run on day in loc: two hours after the latest
// daily policy's at, or 04:00 when every policy is hourly or there is none.
func TestSlot(policies []Policy, loc *time.Location, day time.Time) time.Time {
	if loc == nil {
		loc = time.UTC
	}
	day = day.In(loc)
	latest := -1
	for _, p := range policies {
		if p.Every != "day" {
			continue
		}
		h, m := parseClock(p.At)
		mins := h*60 + m
		if mins > latest {
			latest = mins
		}
	}
	if latest < 0 {
		return time.Date(day.Year(), day.Month(), day.Day(), 4, 0, 0, 0, loc)
	}
	// Two hours after the latest daily. After 22:00 that is past midnight, so
	// day's slot is the one that follows the evening before (#2291).
	latest = (latest + 120) % (24 * 60)
	return time.Date(day.Year(), day.Month(), day.Day(), latest/60, latest%60, 0, 0, loc)
}

func parseClock(at string) (h, m int) {
	h, m = 3, 0
	if hh, mm, ok := strings.Cut(at, ":"); ok {
		h, _ = strconv.Atoi(hh)
		m, _ = strconv.Atoi(mm)
	}
	return h, m
}

// NextTest is when the next restore-test run is due for the workspace. false
// when tests are off (never).
func NextTest(ctx context.Context, q db.Querier, ws uuid.UUID) (time.Time, bool) {
	setting, zone, err := restoreTestsOf(ctx, q, ws)
	if err != nil || setting == TestsNever {
		return time.Time{}, false
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || loc == nil {
		loc = time.UTC
	}
	policies, err := Policies(ctx, q, ws)
	if err != nil {
		return time.Time{}, false
	}
	now := time.Now().In(loc)
	last, ok, err := lastScheduledStart(ctx, q, ws)
	if err != nil {
		return time.Time{}, false
	}
	slot := TestSlot(policies, loc, now)
	switch setting {
	case TestsMonth:
		return nextMonthSlot(slot, last, ok, loc), true
	default: // week
		return nextWeekSlot(slot, last, ok, loc), true
	}
}

func nextWeekSlot(todaySlot time.Time, last time.Time, hadLast bool, loc *time.Location) time.Time {
	if !hadLast {
		if time.Now().In(loc).Before(todaySlot) {
			return todaySlot
		}
		return todaySlot.AddDate(0, 0, 1)
	}
	next := last.In(loc).AddDate(0, 0, 7)
	// Align to the slot clock on that day.
	next = time.Date(next.Year(), next.Month(), next.Day(), todaySlot.Hour(), todaySlot.Minute(), 0, 0, loc)
	if !next.After(time.Now().In(loc)) {
		// Already due: the next upcoming slot from now.
		if time.Now().In(loc).Before(todaySlot) {
			return todaySlot
		}
		return todaySlot.AddDate(0, 0, 1)
	}
	return next
}

func nextMonthSlot(todaySlot time.Time, last time.Time, hadLast bool, loc *time.Location) time.Time {
	now := time.Now().In(loc)
	if !hadLast {
		if now.Before(todaySlot) {
			return todaySlot
		}
		return todaySlot.AddDate(0, 0, 1)
	}
	y, m, _ := last.In(loc).Date()
	nextMonth := time.Date(y, m+1, 1, todaySlot.Hour(), todaySlot.Minute(), 0, 0, loc)
	if !nextMonth.After(now) {
		if now.Before(todaySlot) {
			return todaySlot
		}
		return todaySlot.AddDate(0, 0, 1)
	}
	return nextMonth
}

func restoreTestsOf(ctx context.Context, q db.Querier, ws uuid.UUID) (setting, zone string, err error) {
	err = q.QueryRow(ctx, `select restore_tests, time_zone from workspaces where id = $1`, ws).Scan(&setting, &zone)
	return setting, zone, err
}

// lastScheduledStart is when the workspace's latest restore-test row started
// (any part): used to know whether this week or month has already run.
func lastScheduledStart(ctx context.Context, q db.Querier, ws uuid.UUID) (time.Time, bool, error) {
	var at time.Time
	err := q.QueryRow(ctx, `select started_at from restore_tests where workspace_id = $1
		order by started_at desc limit 1`, ws).Scan(&at)
	if err == pgx.ErrNoRows {
		return time.Time{}, false, nil
	}
	return at, err == nil, err
}

// LastTest is the newest ended restore test, for the Backups page.
type LastTest struct {
	// ServiceID is the part's service: the Backups page shows a part's own
	// newest result in that part's panel (#1943).
	ServiceID uuid.UUID `json:"serviceId"`
	Part      string    `json:"part"`
	// Engine is a database part's engine (postgres, redis), or "".
	Engine   string             `json:"engine,omitempty"`
	App      string             `json:"app"`
	Label    string             `json:"label"`
	State    string             `json:"state"`
	Found    proto.BackupSaved  `json:"found"`
	Expected *proto.BackupSaved `json:"expected,omitempty"`
	Reason   string             `json:"reason"`
	EndedAt  time.Time          `json:"endedAt"`
}

// TestsStatus is GET /backups/tests.
type TestsStatus struct {
	Setting string     `json:"setting"`
	Next    *time.Time `json:"next"`
	Last    *LastTest  `json:"last"`
	// Parts is the newest ended test of each part that has had one (#1943).
	Parts []LastTest `json:"parts"`
}

// TestsOf is the workspace's restore-test setting, next run, and last result.
// Only tests of services the actor may see are in it.
func TestsOf(ctx context.Context, q db.Querier, ws uuid.UUID, actor actions.Actor) (TestsStatus, error) {
	all, ids, err := projects.Visible(ctx, q, actor, ws)
	if err != nil {
		return TestsStatus{}, err
	}
	setting, _, err := restoreTestsOf(ctx, q, ws)
	if err != nil {
		return TestsStatus{}, err
	}
	out := TestsStatus{Setting: setting}
	if next, ok := NextTest(ctx, q, ws); ok {
		t := next.UTC()
		out.Next = &t
	}
	last, err := lastEndedTest(ctx, q, ws, all, ids)
	if err != nil {
		return TestsStatus{}, err
	}
	out.Last = last
	out.Parts, err = lastTestsByPart(ctx, q, ws, all, ids)
	if err != nil {
		return TestsStatus{}, err
	}
	return out, nil
}

// lastTestsByPart is the newest ended restore test of each service's part.
func lastTestsByPart(ctx context.Context, q db.Querier, ws uuid.UUID, all bool, ids []uuid.UUID) ([]LastTest, error) {
	rows, err := q.Query(ctx, `
		select distinct on (t.service_id, t.part) t.service_id, t.part, t.state, coalesce(t.reason, ''), t.found, t.ended_at,
			coalesce(p.name, ''), s.name, coalesce(s.settings->'database'->>'engine', '')
		from restore_tests t
		join services s on s.id = t.service_id
		join environments e on e.id = s.environment_id
		join projects p on p.id = e.project_id
		where t.workspace_id = $1 and t.ended_at is not null and ($2::bool or e.project_id = any($3))
		order by t.service_id, t.part, t.ended_at desc`, ws, all, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []LastTest{}
	for rows.Next() {
		var (
			svc                                    uuid.UUID
			part, state, reason, app, name, engine string
			foundRaw                               []byte
			ended                                  time.Time
		)
		if err := rows.Scan(&svc, &part, &state, &reason, &foundRaw, &ended, &app, &name, &engine); err != nil {
			return nil, err
		}
		l := LastTest{ServiceID: svc, Part: part, Engine: engine, App: app, Label: testLabel(part, name, engine), State: state, Reason: reason, EndedAt: ended.UTC()}
		if len(foundRaw) > 0 && string(foundRaw) != "null" {
			_ = json.Unmarshal(foundRaw, &l.Found)
		}
		out = append(out, l)
	}
	return out, rows.Err()
}

func lastEndedTest(ctx context.Context, q db.Querier, ws uuid.UUID, all bool, ids []uuid.UUID) (*LastTest, error) {
	var (
		svc                                    uuid.UUID
		part, state, reason, app, name, engine string
		foundRaw                               []byte
		ended                                  time.Time
		runID                                  *uuid.UUID
	)
	err := q.QueryRow(ctx, `
		select t.service_id, t.part, t.state, coalesce(t.reason, ''), t.found, t.ended_at, t.backup_run_id,
			coalesce(p.name, ''), s.name, coalesce(s.settings->'database'->>'engine', '')
		from restore_tests t
		join services s on s.id = t.service_id
		join environments e on e.id = s.environment_id
		join projects p on p.id = e.project_id
		where t.workspace_id = $1 and t.ended_at is not null and ($2::bool or e.project_id = any($3))
		order by t.ended_at desc limit 1`, ws, all, ids).
		Scan(&svc, &part, &state, &reason, &foundRaw, &ended, &runID, &app, &name, &engine)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	last := &LastTest{ServiceID: svc, Part: part, Engine: engine, App: app, Label: testLabel(part, name, engine), State: state, Reason: reason, EndedAt: ended.UTC()}
	if len(foundRaw) > 0 && string(foundRaw) != "null" {
		_ = json.Unmarshal(foundRaw, &last.Found)
	}
	if runID != nil {
		if saved, known, serr := SavedOf(ctx, q, *runID); serr == nil && known {
			e := saved
			last.Expected = &e
		}
	}
	return last, nil
}

// testLabel is how the Backups page names the part: PostgreSQL, Redis, or the
// service's name for volumes.
func testLabel(part, name, engine string) string {
	if part == PartVolumes {
		if name == "" {
			return "files"
		}
		return name
	}
	switch engine {
	case proto.EngineRedis:
		return "Redis"
	case proto.EngineValkey:
		return "Valkey"
	case "postgres", "":
		return "PostgreSQL"
	}
	return name
}

// TestablePart is one part the schedule may test, with its newest backup size.
type TestablePart struct {
	PartRef
	Bytes int64
	Name  string
}

// PartsToTest lists every backed-up database and volume in the workspace that
// should be tested on this run, smallest newest-backup first. Big parts
// (>20 GiB) are left out on a weekly run unless this is the month's first run.
func (d *Deps) PartsToTest(ctx context.Context, ws uuid.UUID, setting string, monthFirst bool) ([]TestablePart, error) {
	if setting == TestsNever {
		return nil, nil
	}
	rows, err := d.Pool.Query(ctx, `
		select s.id, s.name, s.kind, coalesce(jsonb_array_length(s.settings->'volumes'), 0), b.parts
		from service_backup b
		join services s on s.id = b.service_id
		where s.workspace_id = $1 and s.restore_of is null
			and `+moves.NotMovingSQL("s.environment_id"), ws) // a move's parts are tested after it ends (#546)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []TestablePart
	for rows.Next() {
		var id uuid.UUID
		var name, kind string
		var volumes int
		var parts []string
		if err := rows.Scan(&id, &name, &kind, &volumes, &parts); err != nil {
			return nil, err
		}
		a := attached{service: id, name: name, kind: kind, volumes: volumes, parts: parts}
		for _, p := range a.wanted() {
			if p != PartDatabase && p != PartVolumes {
				continue
			}
			run, err := newestBackup(ctx, d.Pool, id, p)
			if err != nil {
				return nil, err
			}
			if run.ID == uuid.Nil {
				continue
			}
			if setting == TestsWeek && run.Bytes > bigPartBytes && !monthFirst {
				continue
			}
			out = append(out, TestablePart{
				PartRef: PartRef{WorkspaceID: ws, ServiceID: id, Part: p},
				Bytes:   run.Bytes,
				Name:    name,
			})
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Bytes != out[j].Bytes {
			return out[i].Bytes < out[j].Bytes
		}
		return out[i].Name < out[j].Name
	})
	return out, nil
}

// dueRestoreTests reports whether the workspace should start a restore-test
// run at now: past today's slot, and no run yet in this week or month.
func dueRestoreTests(setting string, loc *time.Location, slot, now time.Time, last time.Time, hadLast bool) bool {
	if setting == TestsNever {
		return false
	}
	now = now.In(loc)
	slot = slot.In(loc)
	if now.Before(slot) {
		return false
	}
	if !hadLast {
		return true
	}
	last = last.In(loc)
	switch setting {
	case TestsMonth:
		y1, m1, _ := last.Date()
		y2, m2, _ := now.Date()
		return y1 != y2 || m1 != m2
	default: // week
		return weekStart(now, loc).After(weekStart(last, loc))
	}
}

func weekStart(t time.Time, loc *time.Location) time.Time {
	t = t.In(loc)
	// Monday 00:00 in loc (ISO week).
	wd := int(t.Weekday())
	if wd == 0 {
		wd = 7
	}
	d := t.AddDate(0, 0, -(wd - 1))
	return time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, loc)
}

// monthFirstRun reports whether this run is the first restore-test batch of
// the month in loc (no ended test yet this month).
func monthFirstRun(ctx context.Context, q db.Querier, ws uuid.UUID, now time.Time, loc *time.Location) (bool, error) {
	start := time.Date(now.In(loc).Year(), now.In(loc).Month(), 1, 0, 0, 0, 0, loc)
	var n int
	err := q.QueryRow(ctx, `select count(*) from restore_tests where workspace_id = $1 and started_at >= $2`,
		ws, start.UTC()).Scan(&n)
	return n == 0, err
}

// startRestoreTests hands the restore tests to a goroutine of their own. A
// week of tests can take hours, and run inside the tick they would hold up
// every backup, the late check and the copy clean-up until they ended. Only
// one run goes at a time: a run still going is not started again.
func (s *Scheduler) startRestoreTests(ctx context.Context, _ time.Time) error {
	if !s.testing.CompareAndSwap(false, true) {
		return nil
	}
	s.wg.Add(1)
	go func() {
		defer s.wg.Done()
		defer s.testing.Store(false)
		if err := s.runRestoreTests(ctx); err != nil && ctx.Err() == nil {
			s.d.logf("backups: restore tests: %v", err)
		}
	}()
	return nil
}

// runRestoreTests starts a restore-test batch for every workspace that is
// due. The time is read again for each workspace, so one that waited behind
// a long batch is judged by the clock now, not by when the run began.
func (s *Scheduler) runRestoreTests(ctx context.Context) error {
	rows, err := s.d.Pool.Query(ctx, `select id, restore_tests, time_zone from workspaces`)
	if err != nil {
		return err
	}
	defer rows.Close()
	type wsRow struct {
		id            uuid.UUID
		setting, zone string
	}
	var list []wsRow
	for rows.Next() {
		var r wsRow
		if err := rows.Scan(&r.id, &r.setting, &r.zone); err != nil {
			return err
		}
		list = append(list, r)
	}
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range list {
		if err := s.runWorkspaceTests(ctx, r.id, r.setting, r.zone); err != nil {
			s.d.logf("backups: restore tests for %s: %v", r.id, err)
		}
	}
	return s.checkNonePassed(ctx, s.d.now())
}

func (s *Scheduler) runWorkspaceTests(ctx context.Context, ws uuid.UUID, setting, zone string) error {
	now := s.d.now()
	if setting == TestsNever {
		return nil
	}
	loc, err := time.LoadLocation(zone)
	if err != nil || loc == nil {
		loc = time.UTC
	}
	policies, err := Policies(ctx, s.d.Pool, ws)
	if err != nil {
		return err
	}
	slot := TestSlot(policies, loc, now)
	last, hadLast, err := lastScheduledStart(ctx, s.d.Pool, ws)
	if err != nil {
		return err
	}
	if !dueRestoreTests(setting, loc, slot, now, last, hadLast) {
		return nil
	}
	monthFirst, err := monthFirstRun(ctx, s.d.Pool, ws, now, loc)
	if err != nil {
		return err
	}
	parts, err := s.d.PartsToTest(ctx, ws, setting, monthFirst || setting == TestsMonth)
	if err != nil {
		return err
	}
	for _, p := range parts {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		res, err := s.runTest(ctx, p.PartRef)
		if err != nil {
			s.d.logf("backups: restore test of %s %s: %v", p.Name, p.Part, err)
			continue
		}
		s.notifyTest(ctx, ws, p.ServiceID, p.Name, res)
	}
	return nil
}

func (s *Scheduler) notifyTest(ctx context.Context, ws, svc uuid.UUID, name string, res TestResult) {
	if s.d.Notify == nil {
		return
	}
	switch res.State {
	case TestPassed:
		s.d.Notify.TestRecovered(ctx, ws, svc)
	case TestFailed:
		s.d.Notify.TestFailed(ctx, ws, svc, name, res.Reason)
	case TestSkipped:
		s.d.Notify.TestSkipped(ctx, ws, svc, name, res.Reason)
	}
}

// checkNonePassed raises restore-test-none for each part whose data is backed
// up and has had no passed test for 35 days, while its workspace's tests are
// on; clears otherwise. A part that keeps no data (an app with no volumes)
// has nothing to test, and a part younger than the period has nothing
// overdue: the 35 days count from its first backup, or from when it was made
// while it has none (#1052).
func (s *Scheduler) checkNonePassed(ctx context.Context, now time.Time) error {
	if s.d.Notify == nil {
		return nil
	}
	rows, err := s.d.Pool.Query(ctx, `
		select s.id, s.workspace_id, s.name, s.kind, coalesce(jsonb_array_length(s.settings->'volumes'), 0), b.parts,
			s.created_at,
			(select min(coalesce(r.finished_at, r.queued_at)) from backup_runs r
				where r.service_id = s.id and r.status = 'succeeded') as first_backup,
			(select max(t.ended_at) from restore_tests t
				where t.service_id = s.id and t.state = 'passed') as last_pass
		from service_backup b
		join services s on s.id = b.service_id
		join workspaces w on w.id = s.workspace_id
		where s.restore_of is null and w.restore_tests <> 'never'`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var svc, ws uuid.UUID
		var name, kind string
		var volumes int
		var parts []string
		var made time.Time
		var firstBackup, lastPass *time.Time
		if err := rows.Scan(&svc, &ws, &name, &kind, &volumes, &parts, &made, &firstBackup, &lastPass); err != nil {
			return err
		}
		a := attached{service: svc, name: name, kind: kind, volumes: volumes, parts: parts}
		if noneOverdue(now, a, made, firstBackup, lastPass) {
			s.d.Notify.TestNone(ctx, ws, svc, name)
		} else {
			s.d.Notify.TestNoneClear(ctx, ws, svc)
		}
	}
	return rows.Err()
}

// noneOverdue says whether a part has gone nonePassDays without a passed
// restore test. Only a part with data backed up can be tested, and the days
// count from its first backup, or from when it was made while it has none.
func noneOverdue(now time.Time, a attached, made time.Time, firstBackup, lastPass *time.Time) bool {
	testable := false
	for _, p := range a.wanted() {
		if p == PartDatabase || p == PartVolumes {
			testable = true
		}
	}
	if !testable {
		return false
	}
	cutoff := now.AddDate(0, 0, -nonePassDays)
	since := made
	if firstBackup != nil {
		since = *firstBackup
	}
	if since.After(cutoff) {
		return false
	}
	return lastPass == nil || lastPass.Before(cutoff)
}

// registerTestActions adds backups.tests.set.
func registerTestActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "backups.tests.set", Risk: actions.RiskLow, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				Setting string `json:"setting"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			in.Setting = strings.TrimSpace(in.Setting)
			switch in.Setting {
			case TestsWeek, TestsMonth, TestsNever:
			default:
				return actions.Result{}, actions.Invalid("Choose Every week, Every month, or Never.")
			}
			if _, err := tx.Exec(ctx, `update workspaces set restore_tests = $2 where id = $1`, c.WorkspaceID, in.Setting); err != nil {
				return actions.Result{}, err
			}
			said := map[string]string{
				TestsWeek:  "Restore tests run every week.",
				TestsMonth: "Restore tests run every month.",
				TestsNever: "Restore tests are off.",
			}[in.Setting]
			return actions.Result{
				Output:   map[string]any{"setting": in.Setting},
				Activity: activity.Entry{Summary: said, TargetKind: "workspace", TargetID: c.WorkspaceID.String()},
			}, nil
		},
	})
}

// Sentence is the Backups page line for a last test: what happened and when
// the next run is due. Client may rebuild it; this matches the drawing.
func (l LastTest) Sentence(next *time.Time, now time.Time) (title, body string) {
	when := relativeDay(l.EndedAt, now)
	switch l.State {
	case TestPassed:
		title = "Restore test passed, " + when
		body = fmt.Sprintf("%s's %s was restored into a throwaway copy, opened, and %s. %s",
			l.App, l.Label, counted(l), nextIn(next, now))
	case TestFailed:
		title = "Restore test failed, " + when
		body = l.Reason
		if body == "" {
			body = fmt.Sprintf("%s's %s did not pass its restore test.", l.App, l.Label)
		}
		if n := nextIn(next, now); n != "" {
			body = strings.TrimSuffix(body, ".") + ". " + n
		}
	case TestSkipped:
		title = "Restore test skipped, " + when
		body = l.Reason
		if n := nextIn(next, now); n != "" && body != "" {
			body = strings.TrimSuffix(body, ".") + ". " + n
		}
	default:
		title = "Restore test, " + when
		body = l.Reason
	}
	return title, body
}

func counted(l LastTest) string {
	switch l.Part {
	case PartDatabase:
		// Redis has keys, not tables (#1100).
		if proto.RedisLike(l.Engine) || (l.Engine == "" && l.Found.Keys > 0) {
			if l.Found.Keys == 1 {
				return "its 1 key counted"
			}
			return fmt.Sprintf("its %d keys counted", l.Found.Keys)
		}
		n := l.Found.Tables
		if n == 1 {
			return "its 1 table counted"
		}
		return fmt.Sprintf("its %d tables counted", n)
	case PartVolumes:
		n := l.Found.Files
		if n == 1 {
			return "its 1 file counted"
		}
		return fmt.Sprintf("its %d files counted", n)
	}
	return "checked"
}

func relativeDay(at, now time.Time) string {
	at, now = at.UTC(), now.UTC()
	days := int(now.Truncate(24*time.Hour).Sub(at.Truncate(24*time.Hour)).Hours() / 24)
	switch {
	case days <= 0:
		return "today"
	case days == 1:
		return "yesterday"
	default:
		return fmt.Sprintf("%d days ago", days)
	}
}

func nextIn(next *time.Time, now time.Time) string {
	if next == nil {
		return ""
	}
	d := int(next.UTC().Sub(now.UTC()).Hours() / 24)
	switch {
	case d <= 0:
		return "Next today."
	case d == 1:
		return "Next in 1 day."
	default:
		return fmt.Sprintf("Next in %d days.", d)
	}
}
