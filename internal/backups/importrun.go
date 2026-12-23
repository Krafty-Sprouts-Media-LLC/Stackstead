package backups

// A Compose import's MariaDB or MySQL database (decision 0020 section 7; the
// rules are in internal/databases/importrun.go): the look on the server for
// the volume an earlier run of the stack left, and, when it holds data, the
// copy into the new part. The old volume is never adopted nor written.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// importActor is who deploys an import's parts.
var importActor = actions.Actor{Kind: actions.ActorSystem, Label: "Import"}

type importWork struct {
	d   *Deps
	ws  uuid.UUID
	run uuid.UUID
	by  string
	det databases.ImportDetail
}

func (w *importWork) save(ctx context.Context, step int) {
	if _, err := w.d.Pool.Exec(ctx, `update mysql_conversions set detail = $2, step = $3 where id = $1`, w.run, w.det, step); err != nil {
		w.d.logf("backups: could not record an import's step: %v", err)
	}
}

// StartImports runs the imports recorded and not started yet, one after
// another; a run is taken by one control server only.
func (d *Deps) StartImports(ctx context.Context) {
	for {
		w := &importWork{d: d}
		err := d.Pool.QueryRow(ctx, `update mysql_conversions set step = 1 where id = (select id from mysql_conversions
			where kind = 'import' and state = 'running' and step = 0 order by started_at limit 1 for update skip locked)
			returning id, workspace_id, started_by, detail`).Scan(&w.run, &w.ws, &w.by, &w.det)
		if err != nil {
			return // none left, or the database is away: the next tick tries again
		}
		w.runIt(ctx)
	}
}

// runIt runs one import to its end and says how it went in Activity.
func (w *importWork) runIt(ctx context.Context) {
	d := w.d
	step, said, err := w.do(ctx)
	state, reason := "passed", said
	if err != nil {
		state, reason = "failed", w.hold(ctx, sentence(err))
	}
	if _, err := d.Pool.Exec(ctx, `update mysql_conversions set state = $2, step = $3, reason = $4, detail = $5, ended_at = now() where id = $1`,
		w.run, state, step, reason, w.det); err != nil {
		d.logf("backups: could not record an import: %v", err)
	}
	summary := fmt.Sprintf("%s: %s", w.det.NewName, reason)
	if state == "failed" {
		summary = fmt.Sprintf("Importing %s's data failed at %s: %s", w.det.NewName, databases.ImportSteps[max(step, 1)], reason)
	}
	ws := w.ws
	if err := activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: cmpOr(w.by, "Stackstead"),
		Action: "database.import", TargetKind: "service", TargetID: w.det.New.String(), Summary: summary}); err != nil {
		d.logf("backups: could not record an import: %v", err)
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// do runs the steps; said is what the result says when it passed.
func (w *importWork) do(ctx context.Context) (int, string, error) {
	d := w.d
	at := 1
	fail := func(step int, format string, args ...any) (int, string, error) {
		return step, "", fmt.Errorf(format, args...)
	}
	// 1. The look: which volume, and what it holds.
	vol, err := w.findVolume(ctx)
	if err != nil {
		return fail(at, "%v", err)
	}
	var look proto.MySQLImportResult
	if vol != "" {
		var msg string
		look, msg, err = d.importJob(ctx, w.det.Server, proto.MySQLImportJob{Volume: vol, Look: true})
		if err != nil {
			return fail(at, "the server could not be asked: %v", err)
		}
		if msg != "" {
			return fail(at, "%s", msg)
		}
	}
	if vol == "" || look.Empty {
		if err := w.letGo(ctx, false); err != nil {
			return fail(at, "%v", err)
		}
		return at, "it had no data on the server, so it starts new and empty with its apps' first deploy.", nil
	}
	w.det.Volume = vol
	if look.Image == "" {
		return fail(at, "Its data is on the volume %s, but it can't be read safely: %s The volume was not changed. Import it as an app part instead, or start the old stack once so its container is there again, then import again.",
			vol, look.ImageWords)
	}
	if look.Engine != w.det.Engine {
		return fail(at, "The volume %s holds %s data, not %s. The volume was not changed.", vol, engineName(look.Engine), engineName(w.det.Engine))
	}
	line, ok := databases.MySQLLine(look.Engine, look.Version)
	if !ok {
		return fail(at, "The volume %s holds %s %s data, newer than Stackstead offers (%s). The volume was not changed; import it as an app part instead.",
			vol, engineName(look.Engine), look.Version, proto.MySQLVersionsOf(look.Engine)[0])
	}
	if look.Room != "" {
		return fail(at, "%s", look.Room)
	}
	w.det.Version = look.Version
	// Never down: the line at or above the data's own, the planned one
	// when that is higher.
	if !w.det.Moving && lineBelow(line, w.det.Line) {
		line = w.det.Line
	}
	w.det.Line = line
	w.save(ctx, at)

	// 2. The part starts on that line, each app linked to its database
	// with the data, and its user recorded.
	at = 2
	users, err := w.prepare(ctx)
	if err != nil {
		return fail(at, "%v", err)
	}
	if w.det.NewVolume != "" {
		if err := d.clearLeftover(ctx, w.det.Server, w.det.NewVolume); err != nil {
			return fail(at, "%v", err)
		}
	}
	w.det.Started = true
	w.save(ctx, at)
	if d.Deploy == nil {
		return fail(at, "this control server cannot start services")
	}
	if err := d.Deploy(ctx, w.ws, importActor, []uuid.UUID{w.det.New}); err != nil {
		return fail(at, "%s did not start: %s", w.det.NewName, sentence(err))
	}
	if msg := d.waitRunning(ctx, w.det.Server, w.det.New); msg != "" {
		return fail(at, "%s did not start: %s", w.det.NewName, msg)
	}

	// 3. The copy and the checks.
	at = 3
	w.save(ctx, at)
	res, msg, err := d.importJob(ctx, w.det.Server, proto.MySQLImportJob{Volume: vol, Image: look.Image,
		Into: proto.DBRef{ServiceID: w.det.New.String(), Engine: w.det.Engine}, Users: users})
	if err != nil {
		return fail(at, "the server could not be asked: %v", err)
	}
	if msg != "" {
		return fail(at, "%s", msg)
	}
	if err := w.letGo(ctx, true); err != nil {
		return fail(at, "%v", err)
	}
	names := make([]string, 0, len(res.Databases))
	for _, f := range res.Databases {
		names = append(names, f.Name)
	}
	said := fmt.Sprintf("its data (%s) was copied from the volume %s, which ran %s %s, into %s %s, and checked. The volume was not changed; remove it from the server's disk once you no longer need it.",
		strings.Join(names, ", "), vol, engineName(look.Engine), look.Version, engineName(w.det.Engine), w.det.Line)
	var fresh []string
	for i, app := range w.det.Apps {
		if w.det.AppDBs[app] == "" {
			fresh = append(fresh, w.det.AppNames[i])
		}
	}
	if len(fresh) > 0 {
		said += " " + strings.Join(fresh, ", ") + " named no database, so each gets a new one of its own; link it to one of these on the database's page if it should read it."
	}
	return at, said, nil
}

// lineBelow says whether line a is below line b.
func lineBelow(a, b string) bool {
	pa, pb := lineNumbers(a), lineNumbers(b)
	return pa[0] < pb[0] || pa[0] == pb[0] && pa[1] < pb[1]
}

func lineNumbers(l string) [2]int {
	var out [2]int
	_, _ = fmt.Sscanf(l, "%d.%d", &out[0], &out[1])
	return out
}

// findVolume is the volume an earlier run of the stack left for this
// database on its server, or "": Stackstead's own name for it, or the one
// docker compose gave it, found by the stack's name and the volume's.
// Without the stack's name only Stackstead's own is looked for: a volume
// of the same name in another stack is someone else's data.
func (w *importWork) findVolume(ctx context.Context) (string, error) {
	if w.det.DataVolume == "" {
		return "", nil
	}
	res, err := w.d.Jobs.RunJob(ctx, w.det.Server, proto.Job{ID: uuid.NewString(), Kind: proto.JobVolumeList, Timeout: proto.DiskJobTimeout}, nil)
	if err != nil {
		return "", fmt.Errorf("the server could not be asked: %w", err)
	}
	if !res.OK || res.VolumeList == nil {
		return "", errors.New(cmpOr(res.Message, "the server could not list its volumes"))
	}
	own := deploys.VolumeName(w.det.Env, w.det.DataVolume)
	var found []string
	for _, v := range res.VolumeList.Volumes {
		switch {
		case v.Name == own:
		case w.det.Project != "" && v.Labels["com.docker.compose.project"] == w.det.Project && v.Labels["com.docker.compose.volume"] == w.det.DataVolume:
		default:
			continue
		}
		found = append(found, v.Name)
	}
	slices.Sort(found)
	switch len(found) {
	case 0:
		return "", nil
	case 1:
		return found[0], nil
	}
	return "", fmt.Errorf("several volumes on the server could hold its data (%s). None was changed. Remove the one that is not, then import again", strings.Join(found, ", "))
}

// prepare puts the part on its line, links each app to the database its
// variables name (with the data: kept), records its user, and lets the
// part run; the apps stay held. It gives the users for the copy.
func (w *importWork) prepare(ctx context.Context) ([]proto.MySQLUser, error) {
	d := w.d
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `update services set settings = jsonb_set(settings - 'paused', '{database,version}', to_jsonb($2::text)),
		live_settings = case when live_settings is null then null else live_settings - 'paused' end where id = $1`, w.det.New, w.det.Line); err != nil {
		return nil, err
	}
	var vol string
	if err := tx.QueryRow(ctx, `select coalesce(settings->'volumes'->0->>'name', '') from services where id = $1`, w.det.New).Scan(&vol); err == nil && vol != "" {
		w.det.NewVolume = deploys.VolumeName(w.det.Env, vol)
	}
	var users []proto.MySQLUser
	for _, app := range w.det.Apps {
		var dbs []string
		if n := w.det.AppDBs[app]; n != "" {
			dbs = []string{n}
		}
		if len(dbs) == 0 {
			continue // linked as a new database is: its own, made new
		}
		u, err := databases.LinkKept(ctx, tx, d.Box, w.ws, w.det.New, app, dbs)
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

// letGo lets the part and its apps run: staged, and live where they were
// deployed in the meantime (then deployed again). It records that it did
// in the same transaction, so a restart after it never holds the part and
// removes its volume, which now holds live data.
func (w *importWork) letGo(ctx context.Context, started bool) error {
	d := w.d
	ids := append([]uuid.UUID{w.det.New}, w.det.Apps...)
	tx, err := d.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var live []uuid.UUID
	rows, err := tx.Query(ctx, `update services set settings = settings - 'paused',
		live_settings = case when live_settings is null then null else live_settings - 'paused' end
		where id = any($1) and workspace_id = $2 returning id, live_settings is not null`, ids, w.ws)
	if err != nil {
		return err
	}
	for rows.Next() {
		var id uuid.UUID
		var isLive bool
		if rows.Scan(&id, &isLive) == nil && isLive && (id != w.det.New || !started) {
			live = append(live, id)
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	det := w.det
	det.LetGo = true
	if _, err := tx.Exec(ctx, `update mysql_conversions set detail = $2 where id = $1`, w.run, det); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	w.det = det
	if len(live) > 0 && d.Deploy != nil {
		// What runs now, not what is staged (#1653, as #1649 did for a
		// conversion): changes waiting for the owner's deploy stay waiting.
		var err error
		if d.DeployLive != nil {
			err = d.DeployLive(ctx, w.ws, importActor, live, "Started again after the Compose import")
		} else {
			err = d.Deploy(ctx, w.ws, importActor, live)
		}
		if err != nil {
			d.logf("backups: an import's apps did not deploy: %v", err)
		}
	}
	return nil
}

// hold keeps the part and its apps stopped after a failure, the part
// emptied for an import again; reason gets what could not be done.
func (w *importWork) hold(ctx context.Context, reason string) string {
	d := w.d
	var notes []string
	if _, err := d.Pool.Exec(ctx, `update services set settings = settings || '`+services.HeldJSON+`',
		live_settings = case when live_settings is null then null else live_settings || '`+services.HeldJSON+`' end
		where id = any($1) and workspace_id = $2`, append([]uuid.UUID{w.det.New}, w.det.Apps...), w.ws); err != nil {
		notes = append(notes, "it could not be held stopped: "+err.Error())
	}
	if w.det.Started {
		_ = d.push(ctx, w.det.Server)
		if msg := d.waitStopped(ctx, w.det.Server, []uuid.UUID{w.det.New}); msg == "" && w.det.NewVolume != "" {
			d.removeVolumes(ctx, w.ws, w.det.Server, []string{w.det.NewVolume})
		} else if msg != "" {
			notes = append(notes, "it did not stop: "+msg)
		}
	}
	reason = strings.TrimSuffix(reason, ".") + "."
	if w.det.Volume != "" {
		reason += " The volume " + w.det.Volume + " was not changed."
	}
	reason += fmt.Sprintf(" %s", w.det.NewName)
	if len(w.det.AppNames) > 0 {
		reason += " and " + strings.Join(w.det.AppNames, ", ")
	}
	reason += " are held stopped and it is empty: put it right and import again, or remove it."
	if len(notes) > 0 {
		reason += " Also, " + strings.Join(notes, "; ") + "."
	}
	return reason
}

// ImportLeftovers ends the imports a stopped control server left part way:
// held, as a failure is. Those not started yet start with StartImports.
func (d *Deps) ImportLeftovers(ctx context.Context) {
	rows, err := d.Pool.Query(ctx, `select id, workspace_id, started_by, detail, step from mysql_conversions where kind = 'import' and state = 'running' and step > 0`)
	if err != nil {
		d.logf("backups: could not look for leftover imports: %v", err)
		return
	}
	type left struct {
		w    *importWork
		step int
	}
	var all []left
	for rows.Next() {
		w := &importWork{d: d}
		var raw []byte
		var step int
		if err := rows.Scan(&w.run, &w.ws, &w.by, &raw, &step); err == nil && json.Unmarshal(raw, &w.det) == nil {
			all = append(all, left{w, step})
		}
	}
	rows.Close()
	for _, l := range all {
		if l.w.det.LetGo {
			// Let go before the restart: the part runs its data and its
			// apps use it. It is finished, never held.
			if err := l.w.letGo(ctx, l.w.det.Started); err != nil {
				d.logf("backups: could not finish a leftover import: %v", err)
			}
			reason := "it was finished after the control server restarted: its data had been copied and checked, and its apps let go."
			if _, err := d.Pool.Exec(ctx, `update mysql_conversions set state = 'passed', reason = $2, ended_at = now() where id = $1`, l.w.run, reason); err != nil {
				d.logf("backups: could not end a leftover import: %v", err)
			}
			ws := l.w.ws
			_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.import",
				TargetKind: "service", TargetID: l.w.det.New.String(), Summary: fmt.Sprintf("%s: %s", l.w.det.NewName, reason)})
			continue
		}
		reason := l.w.hold(ctx, "Stopped before it finished: the control server restarted")
		if _, err := d.Pool.Exec(ctx, `update mysql_conversions set state = 'failed', reason = $2, ended_at = now() where id = $1`, l.w.run, reason); err != nil {
			d.logf("backups: could not end a leftover import: %v", err)
		}
		ws := l.w.ws
		_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.import",
			TargetKind: "service", TargetID: l.w.det.New.String(),
			Summary: fmt.Sprintf("Importing %s's data failed at %s: %s", l.w.det.NewName, databases.ImportSteps[max(l.step, 1)], reason)})
	}
}
