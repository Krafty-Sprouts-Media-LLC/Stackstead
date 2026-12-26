package backups

// Make it a managed database: the work on the server (#96, decision 0020
// section 7; the steps are in internal/databases/convert.go). The old part
// keeps running, read-only, while its data is copied; nothing switches
// until every check passed, and any failure, here or after a restart of
// the control server, ends with the apps on the old part as they were.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// convertJobWait is how long the copy may take.
const convertJobWait = 6 * time.Hour

// ConvertLook is the confirm sheet's look: the plan from Stackstead's own
// records and what the old database holds.
type ConvertLook struct {
	databases.ConvertPlan
	Version   string             `json:"version"`
	Line      string             `json:"line"`
	Databases []proto.MySQLFound `json:"databases"`
	Bytes     int64              `json:"bytes"`
	Minutes   int                `json:"minutes"` // the downtime, about
}

// convertMinutes is the downtime of a copy of n bytes, about: the dump
// and the load at 20 MB a second, and the checks, stops and starts.
func convertMinutes(n int64) int {
	return 2 + int(n/(20<<20)/60)
}

// ConvertLook looks at part for the confirm sheet (the action checked the
// caller may).
func (d *Deps) ConvertLook(ctx context.Context, ws, partID uuid.UUID) (ConvertLook, error) {
	part, err := services.Get(ctx, d.Pool, actions.Actor{Kind: actions.ActorSystem}, ws, partID)
	if err != nil {
		return ConvertLook{}, err
	}
	plan, rootPW, err := databases.PlanConvert(ctx, d.Pool, d.Box, ws, part)
	if err != nil {
		return ConvertLook{}, err
	}
	out := ConvertLook{ConvertPlan: plan, Databases: []proto.MySQLFound{}}
	if rootPW == "" {
		return out, nil
	}
	_, server, err := d.serviceNameServer(ctx, partID)
	if err != nil {
		return out, err
	}
	res, msg, err := d.importJob(ctx, server, proto.MySQLImportJob{Part: partID.String(), RootPassword: rootPW, Look: true})
	if err != nil {
		return out, err
	}
	if msg != "" {
		out.Refused = append(out.Refused, msg)
		return out, nil
	}
	out.Version, out.Databases, out.Bytes = res.Version, res.Databases, res.Bytes
	out.Minutes = convertMinutes(res.Bytes)
	if res.Engine != plan.Engine {
		out.Engine = res.Engine
	}
	line, ok := databases.MySQLLine(out.Engine, res.Version)
	if !ok {
		out.Refused = append(out.Refused, fmt.Sprintf("It runs %s %s, newer than Stackstead offers (%s). It stays an app.",
			engineName(out.Engine), res.Version, proto.MySQLVersionsOf(out.Engine)[0]))
	}
	out.Line = line
	if res.Room != "" {
		out.Refused = append(out.Refused, res.Room)
	}
	return out, nil
}

func engineName(engine string) string {
	if engine == databases.MySQL {
		return "MySQL"
	}
	return "MariaDB"
}

// importJob runs a JobMySQLImport; msg is why it failed on the server.
func (d *Deps) importJob(ctx context.Context, server uuid.UUID, m proto.MySQLImportJob) (proto.MySQLImportResult, string, error) {
	timeout := 2 * time.Minute
	if !m.Look && !m.Writable {
		timeout = convertJobWait
	}
	res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobMySQLImport, Timeout: timeout, MySQLImport: &m}, nil)
	if err != nil {
		return proto.MySQLImportResult{}, "", err
	}
	var out proto.MySQLImportResult
	if res.MySQLImport != nil {
		out = *res.MySQLImport
	}
	if !res.OK {
		msg := res.Message
		if msg == "" {
			msg = "The server did not say why."
		}
		return out, msg, nil
	}
	return out, "", nil
}

// convertWork is one conversion under way.
type convertWork struct {
	d   *Deps
	ws  uuid.UUID
	run uuid.UUID
	det databases.ConvertDetail
}

func (w *convertWork) save(ctx context.Context, step int) {
	if _, err := w.d.Pool.Exec(ctx, `update mysql_conversions set detail = $2, step = $3, database_id = nullif($4, '00000000-0000-0000-0000-000000000000'::uuid) where id = $1`,
		w.run, w.det, step, w.det.New); err != nil {
		w.d.logf("backups: could not record a conversion's step: %v", err)
	}
}

// RunConvert runs a recorded conversion to its end, and says how it went in
// Activity.
func (d *Deps) RunConvert(ctx context.Context, st databases.ConvertStart) {
	bg := context.WithoutCancel(ctx)
	w := &convertWork{d: d, ws: st.Call.WorkspaceID, run: st.RunID, det: st.Detail}
	step, err := w.do(bg)
	state, reason, kept := "passed", "", any(nil)
	switch {
	case err != nil:
		state = "failed"
		reason = w.undo(bg, sentence(err))
	default:
		kept = d.now().Add(databases.KeepConvertedFor)
	}
	if _, err := d.Pool.Exec(bg, `update mysql_conversions set state = $2, step = $3, reason = $4, detail = $5, kept_until = $6, ended_at = now(),
		database_id = case when $2 = 'passed' then database_id else null end where id = $1`,
		st.RunID, state, step, reason, w.det, kept); err != nil {
		d.logf("backups: could not record a conversion: %v", err)
	}
	summary := fmt.Sprintf("%s is now the managed database %s. Its apps run on it; %s is kept, stopped, with its data: removed after 30 days if it has no backups, otherwise kept until its app is deleted.",
		w.det.PartName, w.det.NewName, w.det.PartName)
	if state == "failed" {
		summary = fmt.Sprintf("Making %s a managed database failed at %s: %s Nothing was changed: its apps run on %s as before.",
			w.det.PartName, databases.ConvertSteps[max(step, 1)], strings.TrimSuffix(reason, ".")+".", w.det.PartName)
	} else if w.det.FinishLeft {
		summary = strings.Replace(summary, " Its apps run on it;", "", 1) + finishWaits
	}
	entry := actions.Followup("database.convert", st.Call, activity.Entry{TargetKind: "service", TargetID: st.PartID.String(), Summary: summary})
	if err := activity.Insert(bg, d.Pool, entry); err != nil {
		d.logf("backups: could not record a conversion: %v", err)
	}
}

// do runs the steps; it returns the step it reached.
func (w *convertWork) do(ctx context.Context) (int, error) {
	d := w.d
	at := 1
	fail := func(step int, format string, args ...any) (int, error) {
		return step, fmt.Errorf(format, args...)
	}
	// A release still owed for an earlier, undone conversion (#1574) is
	// sent first, before this run holds anything: the part must run to be
	// looked at, and no release may come after this run's hold (review
	// of #1588, rounds 1 and 2).
	if why := w.releaseOwed(ctx); why != "" {
		return fail(at, "%s is still held stopped from an earlier conversion and its server could not let it go yet: %s", w.det.PartName, why)
	}
	part, err := services.Get(ctx, d.Pool, actions.Actor{Kind: actions.ActorSystem}, w.ws, w.det.Part)
	if err != nil {
		return fail(at, "%s could not be read: %v", w.det.PartName, err)
	}
	plan, rootPW, err := databases.PlanConvert(ctx, d.Pool, d.Box, w.ws, part)
	if err != nil {
		return fail(at, "%v", err)
	}
	if len(plan.Refused) > 0 {
		return fail(at, "%s", plan.Refused[0])
	}
	// 1. The look.
	look, msg, err := d.importJob(ctx, w.det.Server, proto.MySQLImportJob{Part: part.ID.String(), RootPassword: rootPW, Look: true})
	if err != nil {
		return fail(at, "the server could not be asked: %v", err)
	}
	if msg != "" {
		return fail(at, "%s", msg)
	}
	if look.Room != "" {
		return fail(at, "%s", look.Room)
	}
	line, ok := databases.MySQLLine(look.Engine, look.Version)
	if !ok {
		return fail(at, "It runs %s %s, newer than Stackstead offers. It stays an app.", engineName(look.Engine), look.Version)
	}
	w.det.Engine, w.det.Version, w.det.Line = look.Engine, look.Version, line
	w.det.ReadOnly, w.det.SuperReadOnly = look.ReadOnly, look.SuperReadOnly
	found := map[string]bool{}
	for _, f := range look.Databases {
		found[f.Name] = true
	}
	for db := range w.det.Assign {
		if !found[db] {
			return fail(at, "The database %s is not in %s.", db, w.det.PartName)
		}
	}
	if part.LiveSettings != nil {
		for _, v := range part.LiveSettings.Volumes {
			w.det.OldVolumes = append(w.det.OldVolumes, deploys.PartVolume(part.EnvironmentID, v))
		}
	}
	w.save(ctx, at)

	// 2. The new part, with each app's link and user.
	at = 2
	env, err := projects.GetEnvironment(ctx, d.Pool, actions.Actor{Kind: actions.ActorSystem}, w.ws, part.EnvironmentID)
	if err != nil {
		return fail(at, "%v", err)
	}
	users, err := w.makePart(ctx, env)
	if err != nil {
		return fail(at, "%v", err)
	}
	w.save(ctx, at)
	if d.Deploy == nil {
		return fail(at, "this control server cannot start services")
	}
	if err := d.Deploy(ctx, w.ws, convertActor, []uuid.UUID{w.det.New}); err != nil {
		return fail(at, "%s did not start: %s", w.det.NewName, sentence(err))
	}
	if msg := d.waitRunning(ctx, w.det.Server, w.det.New); msg != "" {
		return fail(at, "%s did not start: %s", w.det.NewName, msg)
	}

	// 3. The apps stop. Those already held stopped are noted first, so
	// finish and undo leave them so (#1463 item 25).
	at = 3
	if err := d.Pool.QueryRow(ctx, `select coalesce(array_agg(id), '{}') from services where id = any($1)
		and coalesce((live_settings->>'paused')::boolean, false)`, w.det.Apps).Scan(&w.det.WasPaused); err != nil {
		return fail(at, "%v", err)
	}
	w.det.Stopped = true
	w.save(ctx, at)
	if err := d.setPaused(ctx, w.det.Apps, true); err != nil {
		return fail(at, "%v", err)
	}
	if err := d.push(ctx, w.det.Server); err != nil {
		return fail(at, "%v", err)
	}
	if msg := d.waitStopped(ctx, w.det.Server, w.det.Apps); msg != "" {
		return fail(at, "the apps did not stop: %s", msg)
	}

	// 4. The copy and the checks.
	at = 4
	w.save(ctx, at)
	res, msg, err := d.importJob(ctx, w.det.Server, proto.MySQLImportJob{Part: part.ID.String(), RootPassword: rootPW,
		Into: proto.DBRef{ServiceID: w.det.New.String(), Engine: w.det.Engine}, Users: users})
	if err != nil {
		return fail(at, "the server could not be asked: %v", err)
	}
	if msg != "" {
		return fail(at, "%s", strings.ReplaceAll(msg, rootPW, "…"))
	}
	_ = res

	// 5. The switch: the apps' variables that named the old part go (the
	// link fills them), the old part stops, the apps start on the new one.
	at = 5
	if err := w.switchApps(ctx); err != nil {
		return fail(at, "%v", err)
	}
	w.finish(ctx)
	return at, nil
}

// convertActor is who deploys a conversion's parts.
var convertActor = actions.Actor{Kind: actions.ActorSystem, Label: "Make it a managed database"}

// makePart makes the new managed part, links each app to the databases it
// is given (in the order its own variables name them first), and records
// its user.
func (w *convertWork) makePart(ctx context.Context, env projects.Environment) ([]proto.MySQLUser, error) {
	d := w.d
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	id, err := databases.Create(ctx, tx, d.Box, w.ws, env, w.det.NewName, databases.Settings{Engine: w.det.Engine, Version: w.det.Line})
	if err != nil {
		return nil, err
	}
	w.det.New = id
	var vol string
	if err := tx.QueryRow(ctx, `select settings->'volumes'->0->>'name' from services where id = $1`, id).Scan(&vol); err == nil && vol != "" {
		w.det.NewVolume = deploys.VolumeName(env.ID, vol)
	}
	byApp := map[uuid.UUID][]string{}
	for db, apps := range w.det.Assign {
		for _, a := range apps {
			byApp[a] = append(byApp[a], db)
		}
	}
	var users []proto.MySQLUser
	for app, dbs := range byApp {
		named := ""
		vals := map[string]string{}
		for _, n := range []string{"WORDPRESS_DB_NAME", "MYSQL_DATABASE", "DB_DATABASE"} {
			if v, set, err := variables.SetFor(ctx, tx, d.Box, w.ws, app, n); err == nil && set {
				vals[n] = v
			}
		}
		for _, n := range []string{"WORDPRESS_DB_NAME", "MYSQL_DATABASE", "DB_DATABASE"} {
			if named == "" && slices.Contains(dbs, vals[n]) {
				named = vals[n]
			}
		}
		slices.SortFunc(dbs, func(a, b string) int {
			switch {
			case a == named:
				return -1
			case b == named:
				return 1
			}
			return strings.Compare(a, b)
		})
		u, err := databases.LinkKept(ctx, tx, d.Box, w.ws, id, app, dbs)
		if err != nil {
			return nil, err
		}
		users = append(users, u)
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return users, nil
}

// switchApps replaces the apps' variables that named the old part, holds
// the old part stopped, and records the switch, in one transaction: a
// restart after it finishes the conversion, before it undoes it.
func (w *convertWork) switchApps(ctx context.Context) error {
	d := w.d
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	for _, app := range w.det.Apps {
		ids, wpNames, lvNames, err := databases.ConvertVariables(ctx, tx, d.Box, w.ws, w.det.Env, app, w.det.PartName)
		if err != nil {
			return err
		}
		if wpNames {
			if err := databases.MarkWordPressNames(ctx, tx, w.det.New, app); err != nil {
				return err
			}
		}
		if lvNames {
			if err := databases.MarkLaravelNames(ctx, tx, w.det.New, app); err != nil {
				return err
			}
		}
		// Removed outright, live and staged (#1463 item 31): the apps then
		// deploy with what runs now, so nothing else that waits for a
		// deploy goes live with the conversion.
		if _, err := tx.Exec(ctx, `delete from variables where id = any($1) and workspace_id = $2`, ids, w.ws); err != nil {
			return err
		}
	}
	if _, err := tx.Exec(ctx, `update services set settings = settings || '`+services.HeldJSON+`',
		live_settings = case when live_settings is null then null else live_settings || '`+services.HeldJSON+`' end where id = $1`, w.det.Part); err != nil {
		return err
	}
	w.det.Switched = true
	if _, err := tx.Exec(ctx, `update mysql_conversions set detail = $2, step = 5 where id = $1`, w.run, w.det); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// finish stops the old part and starts the apps on the new one. When the
// server cannot be told, FinishLeft says the rest waits (RetryWritable).
func (w *convertWork) finish(ctx context.Context) {
	d := w.d
	w.det.FinishLeft = true
	if err := d.push(ctx, w.det.Server); err != nil {
		d.logf("backups: a conversion waits for its server to start its apps: %v", err)
		return
	}
	if msg := d.waitStopped(ctx, w.det.Server, []uuid.UUID{w.det.Part}); msg != "" {
		d.logf("backups: a converted part did not stop yet: %s", msg)
	}
	if err := d.setPaused(ctx, w.toStart(), false); err != nil {
		d.logf("backups: a conversion's apps could not be let go yet: %v", err)
		return
	}
	w.det.FinishLeft = false
	if start := w.toStart(); len(start) > 0 && d.Deploy != nil {
		// What runs now, not what is staged (#1463 item 31): changes waiting
		// for the owner's deploy stay waiting.
		var err error
		if d.DeployLive != nil {
			err = d.DeployLive(ctx, w.ws, convertActor, start, "Moved to its managed database")
		} else {
			err = d.Deploy(ctx, w.ws, convertActor, start)
		}
		if err != nil {
			d.logf("backups: a conversion's apps did not deploy: %v", err)
		}
	}
}

// finishWaits is added to what Activity says of a conversion whose apps
// still wait for their server.
const finishWaits = " The server could not be reached, so its apps are still stopped: Stackstead starts them once its server answers."

// finishLeft finishes the switched conversions whose server was away.
func (d *Deps) finishLeft(ctx context.Context) error {
	rows, err := d.Pool.Query(ctx, `select c.id, c.workspace_id, c.detail from mysql_conversions c join servers sv on sv.id = (c.detail->>'server')::uuid
		where c.kind = 'convert' and c.state = 'passed' and sv.removed_at is null and coalesce((c.detail->>'finishLeft')::boolean, false)`)
	if err != nil {
		return err
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (*convertWork, error) {
		w := &convertWork{d: d}
		return w, r.Scan(&w.run, &w.ws, &w.det)
	})
	if err != nil {
		return err
	}
	var errs []error
	for _, w := range all {
		if w.finish(ctx); w.det.FinishLeft {
			continue
		}
		if _, err := d.Pool.Exec(ctx, `update mysql_conversions set detail = $2 where id = $1`, w.run, w.det); err != nil {
			errs = append(errs, err)
		}
		ws := w.ws
		_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.convert",
			TargetKind: "service", TargetID: w.det.Part.String(), Summary: "The server answers again, so the apps of " + w.det.NewName + " were started on it."})
	}
	return errors.Join(errs...)
}

// undo puts everything back: the new part goes with its volume, the old
// database is writable again, and the apps start. It returns reason with
// anything that could not be put back.
func (w *convertWork) undo(ctx context.Context, reason string) string {
	d := w.d
	var notes []string
	if w.det.Switched {
		// Past the switch nothing is undone: the apps run on the new part.
		return reason
	}
	if w.det.New != uuid.Nil {
		if _, err := d.Pool.Exec(ctx, `delete from services where id = $1 and workspace_id = $2`, w.det.New, w.ws); err != nil {
			notes = append(notes, "the new part could not be removed: "+err.Error())
		}
		_ = d.push(ctx, w.det.Server)
		d.waitStopped(ctx, w.det.Server, []uuid.UUID{w.det.New})
		if w.det.NewVolume != "" && len(notes) == 0 {
			d.removeVolumes(ctx, w.ws, w.det.Server, []string{w.det.NewVolume})
		}
	}
	// Every undo past the apps' stop puts the old database back as it was
	// (review of #1485, blockers 1 and 3): a copy that passed left it
	// stopped and held, and a helper that ended mid-copy may have left
	// MySQL read-only. The helper lets it run again and sets MySQL's
	// read_only and super_read_only back to what the look found.
	if w.det.Stopped {
		if why := w.writable(ctx); why != "" {
			// Asked again every round until it is (RetryWritable): a
			// restart cannot do it, as nothing of it runs (#1463 item 41).
			w.det.WritableLeft = true
			notes = append(notes, fmt.Sprintf("%s could not be made writable again yet (%s); Stackstead keeps trying", w.det.PartName, why))
		}
	}
	if w.det.Stopped {
		if err := d.setPaused(ctx, w.toStart(), false); err != nil {
			notes = append(notes, "its apps could not be started: "+err.Error())
		}
		_ = d.push(ctx, w.det.Server)
	}
	if len(notes) > 0 {
		reason = strings.TrimSuffix(reason, ".") + ". Also, " + strings.Join(notes, "; ")
	}
	return reason
}

// writable asks the old part's helper to let it run again and set MySQL's
// read_only and super_read_only back to what the look found; it answers
// why not, or "" once done.
func (w *convertWork) writable(ctx context.Context) string {
	plan, pw, err := w.rootPassword(ctx)
	if err != nil || pw == "" {
		return "its root password could not be read"
	}
	_, msg, err := w.d.importJob(ctx, w.det.Server, proto.MySQLImportJob{Part: plan.String(), RootPassword: pw, Writable: true,
		ReadOnly: w.det.ReadOnly, SuperReadOnly: w.det.SuperReadOnly})
	if err == nil && msg == "" {
		return ""
	}
	why := msg
	if err != nil {
		why = err.Error()
	}
	return strings.TrimSuffix(strings.ReplaceAll(why, pw, "…"), ".")
}

// RetryWritable asks again, once a round, for the old parts of undone
// conversions that could not be made writable (#1463 item 41): the hold
// was saved on its server, the answer lost, or the server away. Activity
// says when one is writable again. It also finishes the switched ones whose
// server was away (#2272).
func (d *Deps) RetryWritable(ctx context.Context) error {
	return errors.Join(d.finishLeft(ctx), d.retryWritable(ctx))
}

func (d *Deps) retryWritable(ctx context.Context) error {
	// A new conversion of the part is refused while a Writable is left (review of
	// #1540), so nothing else touches the part meanwhile. A release left (#1574)
	// waits while a new conversion runs, which sends it itself first. A part deleted
	// since has nothing left to make writable.
	rows, err := d.Pool.Query(ctx, `select c.id, c.workspace_id, c.detail from mysql_conversions c
		where c.kind = 'convert' and c.state = 'failed' and c.part_id is not null
		and (coalesce((c.detail->>'writableLeft')::boolean, false) or coalesce((c.detail->>'releaseLeft')::boolean, false))`)
	if err != nil {
		return err
	}
	var all []*convertWork
	for rows.Next() {
		w := &convertWork{d: d}
		var raw []byte
		if err := rows.Scan(&w.run, &w.ws, &raw); err == nil && json.Unmarshal(raw, &w.det) == nil {
			all = append(all, w)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	now := d.now()
	var errs []error
	for _, w := range all {
		if now.Before(w.det.WritableNext) {
			continue
		}
		ws := w.ws
		// Only a release is left once an owner said it is writable (#1574).
		releasing := !w.det.WritableLeft && w.det.ReleaseLeft
		save := func(reason string) {
			// Only while it still waits: an owner who said it is writable
			// meanwhile (#1541) is never undone by this round (review of #1573).
			waiting := ` and coalesce((detail->>'writableLeft')::boolean, false)`
			if releasing {
				waiting = ` and coalesce((detail->>'releaseLeft')::boolean, false)`
			}
			q := `update mysql_conversions set detail = $2 where id = $1` + waiting
			args := []any{w.run, w.det}
			if reason != "" {
				q, args = `update mysql_conversions set detail = $2, reason = $3 where id = $1`+waiting, append(args, reason)
			}
			if _, err := d.Pool.Exec(ctx, q, args...); err != nil {
				errs = append(errs, err)
			}
		}
		// Where the part runs now (#1541): a part moved since is asked on
		// its new server; one whose server was removed has nothing left to
		// make writable, so the retry ends, and a new conversion may start.
		var server uuid.UUID
		var removed bool
		err := d.Pool.QueryRow(ctx, `select e.server_id, coalesce(sv.removed_at is not null, true) from services s
			join environments e on e.id = s.environment_id left join servers sv on sv.id = e.server_id
			where s.id = $1 and s.workspace_id = $2`, w.det.Part, w.ws).Scan(&server, &removed)
		switch {
		case errors.Is(err, pgx.ErrNoRows):
			continue // the part is gone; its row's part_id is cleared with it
		case err != nil:
			errs = append(errs, err)
			continue
		case removed:
			w.det.WritableLeft, w.det.ReleaseLeft = false, false
			save("It was undone. " + w.det.PartName + "'s server was removed, so there was nothing left to make writable.")
			_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.convert",
				TargetKind: "service", TargetID: w.det.Part.String(), Summary: "Stackstead stopped trying to make " + w.det.PartName +
					" writable after its undone conversion: its server was removed."})
			continue
		case server != w.det.Server:
			w.det.Server = server
		}
		if releasing {
			// The owner made it writable: only the helper's hold is let go,
			// with no root needed (#1574). Read again right before sending,
			// and never while a new conversion of the part runs: that run sends
			// it itself before it holds anything (review of #1588).
			var still bool
			if err := d.Pool.QueryRow(ctx, `select coalesce((c.detail->>'releaseLeft')::boolean, false) and not exists (select 1 from mysql_conversions r
				where r.part_id = c.part_id and r.kind = 'convert' and r.state = 'running') from mysql_conversions c where c.id = $1`, w.run).Scan(&still); err != nil || !still {
				continue
			}
			_, msg, err := d.importJob(ctx, w.det.Server, proto.MySQLImportJob{Part: w.det.Part.String(), Writable: true, ReleaseOnly: true})
			if err == nil && (msg == "" || strings.HasPrefix(msg, oldHelperReleased)) {
				w.det.ReleaseLeft = false
				save("")
				_ = d.push(ctx, w.det.Server)
				continue
			}
			w.det.WritableTries++
			w.det.WritableNext = now.Add(min(time.Minute<<min(w.det.WritableTries-1, 6), time.Hour))
			save("")
			// Said, not only tried again (#1574): a log line each time, and
			// Activity once it has failed five times.
			why := msg
			if err != nil {
				why = err.Error()
			}
			d.logf("backups: %s's hold could not be let go yet after its undone conversion (try %d): %s", w.det.PartName, w.det.WritableTries, why)
			if w.det.WritableTries == 5 {
				_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.convert",
					TargetKind: "service", TargetID: w.det.Part.String(), Summary: "The helper on " + w.det.PartName + "'s server has not let go of it after five tries: " + why + ". Stackstead keeps trying; if it stays stopped, check the server's helper is connected and up to date."})
			}
			continue
		}
		why := w.writable(ctx)
		if why == "" {
			w.det.WritableLeft = false
			save("It was undone, and " + w.det.PartName + " is writable again.")
			_ = d.push(ctx, w.det.Server)
			_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.convert",
				TargetKind: "service", TargetID: w.det.Part.String(), Summary: w.det.PartName + " is writable again: its undone conversion had left it stopped or read-only."})
			continue
		}
		// Back off: 1, 2, 4 … minutes, at most an hour between tries.
		w.det.WritableTries++
		wait := time.Minute << min(w.det.WritableTries-1, 6)
		w.det.WritableNext = now.Add(min(wait, time.Hour))
		d.logf("backups: %s is still not writable after an undone conversion (try %d): %s", w.det.PartName, w.det.WritableTries, why)
		if w.det.WritableTries >= 5 && !w.det.WritableSaid {
			// Its apps cannot write meanwhile: a person should know.
			w.det.WritableSaid = true
			_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.convert",
				TargetKind: "service", TargetID: w.det.Part.String(), Summary: w.det.PartName + " is still stopped or read-only after its conversion was undone (" + why +
					"), so its apps cannot write to it. Stackstead keeps trying, at most once an hour; put right what that says (its server offline, " +
					"its root password changed in its variables) and it is made writable at the next try."})
		}
		save("")
	}
	return errors.Join(errs...)
}

func (w *convertWork) rootPassword(ctx context.Context) (uuid.UUID, string, error) {
	part, err := services.Get(ctx, w.d.Pool, actions.Actor{Kind: actions.ActorSystem}, w.ws, w.det.Part)
	if err != nil {
		return uuid.Nil, "", err
	}
	_, pw, err := databases.PlanConvert(ctx, w.d.Pool, w.d.Box, w.ws, part)
	return part.ID, pw, err
}

// ConvertLeftovers ends the conversions a stopped control server left
// running: undone before their switch, finished after it.
func (d *Deps) ConvertLeftovers(ctx context.Context) {
	rows, err := d.Pool.Query(ctx, `select id, workspace_id, detail from mysql_conversions where state = 'running' and kind = 'convert'`)
	if err != nil {
		d.logf("backups: could not look for leftover conversions: %v", err)
		return
	}
	var all []*convertWork
	for rows.Next() {
		w := &convertWork{d: d}
		var raw []byte
		if err := rows.Scan(&w.run, &w.ws, &raw); err == nil && json.Unmarshal(raw, &w.det) == nil {
			all = append(all, w)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		d.logf("backups: could not look for leftover conversions: %v", err)
	}
	for _, w := range all {
		state, reason, kept := "failed", "", any(nil)
		summary := ""
		if w.det.Switched {
			w.finish(ctx)
			state, kept = "passed", d.now().Add(databases.KeepConvertedFor)
			summary = fmt.Sprintf("%s is now the managed database %s: the control server restarted after the switch, and the conversion was finished. %s is kept, stopped, with its data: removed after 30 days if it has no backups, otherwise kept until its app is deleted.",
				w.det.PartName, w.det.NewName, w.det.PartName)
			if w.det.FinishLeft {
				summary = strings.Replace(summary, ", and the conversion was finished", "", 1) + finishWaits
			}
		} else {
			reason = w.undo(ctx, "Stopped before it finished: the control server restarted. Try again.")
			summary = fmt.Sprintf("Making %s a managed database was undone: %s Its apps run on %s as before.", w.det.PartName, reason, w.det.PartName)
		}
		if _, err := d.Pool.Exec(ctx, `update mysql_conversions set state = $2, reason = $3, kept_until = $4, ended_at = now(),
			database_id = case when $2 = 'passed' then database_id else null end, detail = $5 where id = $1`, w.run, state, reason, kept, w.det); err != nil {
			d.logf("backups: could not end a leftover conversion: %v", err)
		}
		ws := w.ws
		_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.convert",
			TargetKind: "service", TargetID: w.det.Part.String(), Summary: summary})
	}
}

// CleanConverted removes the old parts conversions kept 30 days, with
// their volumes, and says so in Activity.
func (d *Deps) CleanConverted(ctx context.Context, now time.Time) error {
	rows, err := d.Pool.Query(ctx, `select id, workspace_id, detail from mysql_conversions where kind = 'convert' and state = 'passed' and kept_until < $1 and cleaned_at is null`, now)
	if err != nil {
		return err
	}
	var all []*convertWork
	for rows.Next() {
		w := &convertWork{d: d}
		var raw []byte
		if err := rows.Scan(&w.run, &w.ws, &raw); err == nil && json.Unmarshal(raw, &w.det) == nil {
			all = append(all, w)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var errs []error
	for _, w := range all {
		// A part with restore points is kept whole, stopped, with its data
		// (#1442 item 8): deleting its row deletes its backup records with
		// it, and the rule of #1028 is that a part that keeps data goes only
		// with its app. Removing only its data leaves a part that any deploy,
		// move or backup would bring back empty (review of #1532), so its data
		// stays too.
		// Held means stopped and never started since the conversion ended: a
		// part a person started again and later stopped for a reason of their
		// own is theirs, though it is stopped again (#1563 item 4). Any start
		// is a deploy of it, so one that succeeded since tells them apart.
		var points, held bool
		if err := d.Pool.QueryRow(ctx, `select exists (select 1 from backup_runs where service_id = $1 and status = 'succeeded' and part <> 'settings'),
			exists (select 1 from services where id = $1 and coalesce((settings->>'paused')::boolean, false))
			and not exists (select 1 from deployments p join mysql_conversions c on c.id = $2
				where $1 = any(p.service_ids) and p.status = 'succeeded' and p.started_at > coalesce(c.ended_at, c.started_at))`,
			w.det.Part, w.run).Scan(&points, &held); err != nil {
			errs = append(errs, err)
			continue
		}
		var summary string
		switch {
		case points && !held:
			summary = fmt.Sprintf("%s was kept: it was started again after it became the managed database %s.", w.det.PartName, w.det.NewName)
		case points:
			summary = fmt.Sprintf("%s is kept stopped with its data after it became the managed database %s: it has restore points, "+
				"and a part that keeps data goes only with its app.", w.det.PartName, w.det.NewName)
		default:
			// Only a part still held stopped: one started again since is
			// the person's, and stays.
			if !held {
				summary = fmt.Sprintf("%s was kept: it was started again after it became the managed database %s.", w.det.PartName, w.det.NewName)
				break
			}
			tag, err := d.Pool.Exec(ctx, `delete from services where id = $1 and workspace_id = $2 and coalesce((settings->>'paused')::boolean, false)`, w.det.Part, w.ws)
			if err != nil {
				errs = append(errs, err)
				continue
			}
			if tag.RowsAffected() == 0 {
				summary = fmt.Sprintf("%s was kept: it was started again after it became the managed database %s.", w.det.PartName, w.det.NewName)
				break
			}
			summary = fmt.Sprintf("%s, kept stopped for 30 days after it became the managed database %s, was removed with its data.", w.det.PartName, w.det.NewName)
			_ = d.push(ctx, w.det.Server)
			d.waitStopped(ctx, w.det.Server, []uuid.UUID{w.det.Part})
			// Only volumes no other part uses (#1463 item 32): a volume shared
			// with another part, or adopted by one since, stays.
			gone, err := d.unusedVolumes(ctx, w.ws, w.det.Server, w.det.OldVolumes)
			if err != nil {
				errs = append(errs, err)
			} else {
				d.removeVolumes(ctx, w.ws, w.det.Server, gone)
			}
		}
		if _, err := d.Pool.Exec(ctx, `update mysql_conversions set cleaned_at = $2 where id = $1`, w.run, now); err != nil {
			errs = append(errs, err)
		}
		ws := w.ws
		_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.convert",
			TargetKind: "service", TargetID: w.det.Part.String(), Summary: summary})
	}
	return errors.Join(errs...)
}

// toStart are the conversion's apps to start again: all but those already
// held stopped before it (#1463 item 25).
func (w *convertWork) toStart() []uuid.UUID {
	var out []uuid.UUID
	for _, id := range w.det.Apps {
		if !slices.Contains(w.det.WasPaused, id) {
			out = append(out, id)
		}
	}
	return out
}

// releaseOwed sends the release-only job an earlier, undone conversion of
// the part still owes, and clears it; it says why not, or "".
func (w *convertWork) releaseOwed(ctx context.Context) string {
	var owed bool
	if err := w.d.Pool.QueryRow(ctx, `select exists (select 1 from mysql_conversions where part_id = $1 and state = 'failed'
		and coalesce((detail->>'releaseLeft')::boolean, false))`, w.det.Part).Scan(&owed); err != nil {
		return err.Error()
	}
	if !owed {
		return ""
	}
	_, msg, err := w.d.importJob(ctx, w.det.Server, proto.MySQLImportJob{Part: w.det.Part.String(), Writable: true, ReleaseOnly: true})
	if err != nil {
		return err.Error()
	}
	// A helper older than 1.11.2 does not know ReleaseOnly: it lets the
	// hold go and heals, then stops for want of root (review of #1588).
	// The release is done.
	if msg != "" && !strings.HasPrefix(msg, oldHelperReleased) {
		return msg
	}
	if _, err := w.d.Pool.Exec(ctx, `update mysql_conversions set detail = detail || '{"releaseLeft": false}'
		where part_id = $1 and state = 'failed'`, w.det.Part); err != nil {
		return err.Error()
	}
	return ""
}

// ReleaseHold sends the release-only job (no root) an owner asked for
// (#1574) and says why not, or "". A part its helper did not hold is not
// harmed: only the hold is let go, and the desired state decides whether
// it runs.
func (d *Deps) ReleaseHold(ctx context.Context, r databases.ReleaseHold) string {
	_, msg, err := d.importJob(ctx, r.Server, proto.MySQLImportJob{Part: r.PartID.String(), Writable: true, ReleaseOnly: true})
	if err != nil {
		return err.Error()
	}
	// A helper older than 1.11.2 lets the hold go, then stops for want of root.
	if msg != "" && !strings.HasPrefix(msg, oldHelperReleased) {
		return msg
	}
	_ = d.push(ctx, r.Server)
	return ""
}

// oldHelperReleased is how a helper older than 1.11.2 answers a
// release-only job, after it let the hold go (internal/agent importPart).
const oldHelperReleased = "Root's password is not known"

// convertingSQL is SQL true when part (an expression) is being converted
// to a managed database now (#1463 item 27).
func convertingSQL(part string) string {
	return `exists (select 1 from mysql_conversions mc where mc.part_id = ` + part + ` and mc.state = 'running')`
}

// refuseConverting refuses a restore into a part that is being converted
// to a managed database: the conversion stops it, copies it and may end
// its sessions, and a restore meanwhile would be lost or cut off (#1463
// item 27).
func refuseConverting(ctx context.Context, q db.Querier, ids ...uuid.UUID) error {
	var name string
	err := q.QueryRow(ctx, `select mc.part_name from mysql_conversions mc where mc.part_id = any($1) and mc.state = 'running' limit 1`, ids).Scan(&name)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return actions.Invalid(name + " is becoming a managed database now. Restores wait until that ends.")
}

// unusedVolumes are those of vols that no part on server still uses.
func (d *Deps) unusedVolumes(ctx context.Context, ws, server uuid.UUID, vols []string) ([]string, error) {
	used, err := d.volumeUsers(ctx, ws, server)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, v := range vols {
		if len(used[v]) == 0 {
			out = append(out, v)
		}
	}
	return out, nil
}

// volumeUsers are the parts on server that use each volume, by what they save
// and what they run.
func (d *Deps) volumeUsers(ctx context.Context, ws, server uuid.UUID) (map[string][]uuid.UUID, error) {
	rows, err := d.Pool.Query(ctx, `select s.id, s.environment_id, coalesce(s.settings->'volumes', '[]') || coalesce(s.live_settings->'volumes', '[]') from services s
		join environments e on e.id = s.environment_id where s.workspace_id = $1 and e.server_id = $2`, ws, server)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	used := map[string][]uuid.UUID{}
	for rows.Next() {
		var id, env uuid.UUID
		var raw []byte
		if err := rows.Scan(&id, &env, &raw); err != nil {
			return nil, err
		}
		var list []services.Volume
		// Unreadable: refuse rather than count its volumes as unused, since
		// this decides what is deleted (#1658 review).
		if err := json.Unmarshal(raw, &list); err != nil {
			return nil, fmt.Errorf("the volumes of a part on the server could not be read, so nothing was removed: %w", err)
		}
		for _, v := range list {
			name := deploys.PartVolume(env, v)
			used[name] = append(used[name], id)
		}
	}
	return used, rows.Err()
}
