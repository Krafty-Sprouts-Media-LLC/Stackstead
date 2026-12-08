package databases

// The real upgrade to a new major version, and going back (Phase 9 database
// tools, task 11, design 5.5). Owners only, and only after a passed try of
// that version (task 10). The work on the server is done by the backups
// package through Upgrader (it already makes hidden copies and runs jobs):
//
//  1. the parts that use the database stop, so nothing writes during the
//     move, and a snapshot is taken (over the snapshot limit, the newest
//     backup is named instead);
//  2. a new database of the new version starts on a new volume;
//  3. the old database is dumped into it, in one transaction;
//  4. both are checked the same way as the try, and must match;
//  5. the database switches to the new volume and version, each app's user
//     is made in it, the parts start, and the sign-in proof runs.
//
// Any step that fails stops there: the database is put back on its old
// volume, which the move never wrote to, the parts start, and Activity says
// which step failed (Review Focus 4). The old volume is kept 7 days, during
// which Go back switches to it again; anything written since is lost, and
// it says so. After 7 days the volume no longer used is removed.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
)

// KeepOldFor is how long the old volume is kept after an upgrade, and Go
// back stays open.
const KeepOldFor = 7 * 24 * time.Hour

// UpgradeSteps are the steps of the real upgrade, as Activity names them.
var UpgradeSteps = []string{
	1: "the snapshot, with the parts stopped",
	2: "starting the new version",
	3: "the move",
	4: "the checks",
	5: "the switch",
}

// MariaDBMoveSteps are a MariaDB move's to a newer line (#96, decision 0020
// section 5, as the owner decided on 2026-12-07): the files are copied with
// the database stopped, and the new line upgrades the copy.
var MariaDBMoveSteps = []string{
	1: "stopping the parts and checking the database",
	2: "copying its files",
	3: "starting the new line on the copy, which upgrades it",
	4: "the checks",
	5: "the switch",
}

// stepsOf are the steps of engine's upgrade.
func stepsOf(engine string) []string {
	if MySQLLike(engine) {
		return MariaDBMoveSteps
	}
	return UpgradeSteps
}

// UpgradeDetail is what an upgrade keeps to go back and to clean up: the
// old and new image, data folder and volume (by its setting name and its
// name on the server), and the parts it stopped. No password.
type UpgradeDetail struct {
	Server      uuid.UUID   `json:"server"`
	OldImage    string      `json:"oldImage"`
	OldVersion  string      `json:"oldVersion"`
	OldPath     string      `json:"oldPath"`
	OldVolume   string      `json:"oldVolume"`
	OldOnServer string      `json:"oldOnServer"`
	NewImage    string      `json:"newImage"`
	NewVersion  string      `json:"newVersion"`
	NewPath     string      `json:"newPath"`
	NewVolume   string      `json:"newVolume"`
	NewOnServer string      `json:"newOnServer"`
	Apps        []uuid.UUID `json:"apps"`
	AppNames    []string    `json:"appNames"`
	Safety      string      `json:"safety"`
	// Engine is set for MariaDB (#96); empty is PostgreSQL.
	Engine string `json:"engine,omitempty"`
	// Started says the parts were let run on the new version. From then on
	// the move stands: they may have written to the new volume, so nothing
	// goes back on its own or removes it, not a failure after it nor a
	// restart of the control server; going back is the owner's (#1507 review).
	Started bool `json:"started,omitempty"`
}

// word is how the upgraded engine is named to people.
func (d UpgradeDetail) word() string { return engineWord(d.Engine) }

// UpgradeResult is how an upgrade went. Step is the step that failed.
type UpgradeResult struct {
	State       string
	Step        int
	Reason      string
	Detail      UpgradeDetail
	TookMs      int64
	Tables      int
	Differences []string
	// Warning is what went wrong after the parts started on the new version
	// (Detail.Started): the upgrade stands, and this is said with it.
	Warning string
}

// UserMaker makes each app's user again in a moved database and proves it.
type UserMaker interface {
	RemakeUsers(ctx context.Context, ws, databaseID uuid.UUID) error
	ProveUsers(ctx context.Context, ws, databaseID uuid.UUID) error
}

// Upgrader does an upgrade's work on the server.
type Upgrader interface {
	UpgradeDatabase(ctx context.Context, ws, id uuid.UUID, to Target, run uuid.UUID, users UserMaker, done func(step int, detail UpgradeDetail)) UpgradeResult
	GoBack(ctx context.Context, ws, id uuid.UUID, d UpgradeDetail, users UserMaker) error
	RemoveVolume(ctx context.Context, ws, server uuid.UUID, volume string) error
	// StartParts lets the parts run again on a server (an upgrade the
	// control server's restart left after it started them).
	StartParts(ctx context.Context, server uuid.UUID, apps []uuid.UUID) error
}

// UpgradeStart is an upgrade the action recorded, to run once it is saved.
type UpgradeStart struct {
	RunID      uuid.UUID
	DatabaseID uuid.UUID
	Name       string
	From       string
	To         Target
	Minutes    int
	Call       actions.Call
}

// GoBackStart is a going back the action recorded.
type GoBackStart struct {
	RunID      uuid.UUID
	DatabaseID uuid.UUID
	Name       string
	UpgradedAt time.Time
	Detail     UpgradeDetail
	Call       actions.Call
}

func minutes(ms int64) int {
	m := int((time.Duration(ms)*time.Millisecond + time.Minute - 1) / time.Minute)
	return max(m, 1)
}

func registerUpgradeRunActions(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.upgrade.run", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				Version    string
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, d, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := moves.Refuse(ctx, tx, "Upgrades wait until the move ends.", s.ID); err != nil {
				return actions.Result{}, err
			}
			// Not while it goes back: going back switches the data under the
			// upgrade's copy (#1510 item 7). One a restart cut short stops
			// holding after an hour.
			var goingBack bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from database_upgrade_runs where database_id = $1
				and going_back_since > now() - interval '1 hour')`, s.ID).Scan(&goingBack); err != nil {
				return actions.Result{}, err
			}
			if goingBack {
				return actions.Result{}, actions.Invalid(s.Name + " is going back to its earlier version now. Upgrade once that ends.")
			}
			if d.Engine != Postgres && d.Engine != MariaDB || s.LiveSettings == nil {
				return actions.Result{}, actions.Invalid(s.Name + " has nothing to upgrade.")
			}
			if err := movableTo(s, d, in.Version); err != nil {
				return actions.Result{}, err
			}
			to := TargetFor(d, in.Version)
			if s.Settings.Paused {
				return actions.Result{}, actions.Invalid(s.Name + " is stopped. Start it again on its Settings first: the upgrade copies its data while it runs.")
			}
			if err := refuseDeploying(ctx, tx, c.WorkspaceID, s.ID, s.Name); err != nil {
				return actions.Result{}, err
			}
			// Only after a passed try of this version, from the version it runs.
			var tookMs int64
			err = tx.QueryRow(ctx, `select took_ms from database_upgrade_runs where database_id = $1 and kind = 'rehearsal'
				and state = 'passed' and from_version = $2 and to_version = $3
				and not exists (select 1 from database_upgrade_runs r where r.database_id = $1 and r.kind = 'rehearsal'
					and r.to_version = $3 and r.started_at > database_upgrade_runs.started_at)
				order by started_at desc limit 1`, s.ID, d.Version, in.Version).Scan(&tookMs)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, actions.Invalid("Try " + to.Word() + " " + in.Version + " on a copy of " + s.Name + " first. Upgrade now opens once a try passes.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			// The move takes about as long as the try's; twice that covers
			// the stop, the checks and the start. Until it ends, took_ms is
			// this guess, for "back in about N minutes".
			n := minutes(2 * tookMs)
			id := uuid.Must(uuid.NewV7())
			if _, err := tx.Exec(ctx, `insert into database_upgrade_runs (id, workspace_id, database_id, kind, from_version, to_version, state, started_by, took_ms)
				values ($1, $2, $3, 'upgrade', $4, $5, 'running', $6, $7)`, id, c.WorkspaceID, s.ID, d.Version, in.Version, c.Actor.Label, int64(n)*60000); err != nil {
				var pe *pgconn.PgError
				if errors.As(err, &pe) && pe.Code == "23505" {
					return actions.Result{}, actions.Invalid(s.Name + " is already being tried on a copy or upgraded. Wait for it to finish.")
				}
				return actions.Result{}, err
			}
			st := UpgradeStart{RunID: id, DatabaseID: s.ID, Name: s.Name, From: d.Version, To: to, Minutes: n, Call: c}
			return actions.Result{
				Output: st,
				Activity: activity.Entry{TargetKind: "service", TargetID: s.ID.String(),
					Summary: fmt.Sprintf("Upgrading %s to %s %s: the parts that use it stop until it is done, back in about %d minutes. The old data is kept for 7 days.",
						s.Name, to.Word(), in.Version, n)},
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "database.upgrade.back", Risk: actions.RiskHigh, MinRole: tenancy.RoleOwner,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, _, err := getDatabase(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if err := moves.Refuse(ctx, tx, "Upgrades wait until the move ends.", s.ID); err != nil {
				return actions.Result{}, err
			}
			if s.Settings.Paused {
				return actions.Result{}, actions.Invalid(s.Name + " is stopped. Start it again on its Settings first: going back starts the old version and waits for it to answer.")
			}
			// Not in the middle of another upgrade: going back would start the
			// old data under it, and its switch would then lose what was
			// written there (#1507 review). The dashboard hides the button;
			// this holds for a stale page and the API too.
			var upgrading bool
			if err := tx.QueryRow(ctx, `select exists (select 1 from database_upgrade_runs
				where database_id = $1 and kind = 'upgrade' and state = 'running')`, s.ID).Scan(&upgrading); err != nil {
				return actions.Result{}, err
			}
			if upgrading {
				return actions.Result{}, actions.Invalid(s.Name + " is being upgraded now. Go back once that ends.")
			}
			var st GoBackStart
			var raw []byte
			err = tx.QueryRow(ctx, `update database_upgrade_runs set went_back_at = now(), going_back_since = now()
				where id = (select id from database_upgrade_runs where database_id = $1 and kind = 'upgrade' and state = 'passed'
					order by started_at desc limit 1)
				and went_back_at is null and kept_until > now() and cleaned_at is null
				returning id, ended_at, detail`, s.ID).Scan(&st.RunID, &st.UpgradedAt, &raw)
			if errors.Is(err, pgx.ErrNoRows) {
				return actions.Result{}, actions.Invalid(s.Name + " has no upgrade to go back from: going back is open for 7 days after one.")
			}
			if err != nil {
				return actions.Result{}, err
			}
			if err := json.Unmarshal(raw, &st.Detail); err != nil {
				return actions.Result{}, err
			}
			st.DatabaseID, st.Name, st.Call = s.ID, s.Name, c
			return actions.Result{
				Output: st,
				Activity: activity.Entry{TargetKind: "service", TargetID: s.ID.String(),
					Summary: fmt.Sprintf("Going back to %s %s for %s: anything written since the upgrade at %s UTC is lost.",
						st.Detail.word(), st.Detail.OldVersion, s.Name, st.UpgradedAt.UTC().Format("2 January 15:04"))},
			}, nil
		},
	})
}

// refuseDeploying refuses an upgrade while a deploy of the database or of a
// part that uses it is queued, running or waiting: it would start them on
// the old data mid-move (#1507 review). It takes the same per-part locks a
// deploy takes (deploys.lockParts) until the action's transaction ends, so a
// deploy written after this check sees the upgrade's running row and is
// refused in its turn (deploys.refuseUpgrading).
func refuseDeploying(ctx context.Context, tx pgx.Tx, ws, db uuid.UUID, name string) error {
	rows, err := tx.Query(ctx, `select id from services where id = $1
		union select service_id from database_links where database_id = $1 order by 1`, db)
	if err != nil {
		return err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return err
	}
	for _, id := range ids {
		if _, err := tx.Exec(ctx, `select pg_advisory_xact_lock(hashtextextended('deploy_overlap:' || $1::text, 0))`, id); err != nil {
			return err
		}
	}
	// Nor while a restore puts data back into them: it switches their
	// settings and deploys them (a restore's claim takes the same locks).
	var restoring bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from restores where workspace_id = $1 and not test and state = 'applying'
		and (service_id = any($2) or exists (select 1 from jsonb_array_elements(coalesce(detail->'members', '[]'::jsonb)) m
			where (m->>'live')::uuid = any($2))))`, ws, ids).Scan(&restoring); err != nil {
		return err
	}
	if restoring {
		return actions.Invalid(name + " or a part that uses it is being restored. Upgrade it once the restore has ended.")
	}
	var part string
	err = tx.QueryRow(ctx, `select s.name from deployments d join services s on s.id = any(d.service_ids)
		where d.workspace_id = $1 and d.status in ('queued', 'running', 'waiting') and s.id = any($2)
		order by s.name limit 1`, ws, ids).Scan(&part)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	return actions.Invalid("A deploy of " + part + " is under way. Upgrade " + name + " once it has ended: the deploy would start it on its old data mid-move.")
}

// RunUpgrade runs a recorded upgrade to its end.
func (u *Upgrades) RunUpgrade(ctx context.Context, st UpgradeStart) {
	bg := context.WithoutCancel(ctx)
	var res UpgradeResult
	if u.Upgrade == nil || u.Users == nil {
		res = UpgradeResult{State: RunSkipped, Reason: "Upgrading is not available on this control server."}
	} else {
		res = u.Upgrade.UpgradeDatabase(bg, st.Call.WorkspaceID, st.DatabaseID, st.To, st.RunID, u.Users, func(step int, d UpgradeDetail) {
			d.Engine = st.To.Engine
			entry := actions.Followup("database.upgrade.run", st.Call, activity.Entry{TargetKind: "service", TargetID: st.DatabaseID.String(),
				Summary: UpgradeStepSummary(st.Name, st.To.Version, step, d)})
			if err := activity.Insert(bg, u.Pool, entry); err != nil {
				u.logf("database upgrades: could not record a step: %v", err)
			}
		})
	}
	if res.Differences == nil {
		res.Differences = []string{}
	}
	if res.Detail.Engine == "" {
		res.Detail.Engine = st.To.Engine // a run that ended before its detail was made
	}
	diffs, _ := json.Marshal(res.Differences)
	detail, _ := json.Marshal(res.Detail)
	reason := res.Reason
	if res.Warning != "" {
		reason = strings.TrimSpace(strings.TrimSuffix(res.Warning, ".") + ". " + res.Reason)
	}
	var kept any
	if res.State == RunPassed {
		kept = time.Now().Add(KeepOldFor)
	}
	if _, err := u.Pool.Exec(bg, `update database_upgrade_runs set state = $2, rows_match = $3, queries_match = $3, tables = $4, took_ms = $5,
		differences = $6, reason = $7, detail = $8, kept_until = $9, ended_at = now() where id = $1`,
		st.RunID, res.State, res.State == RunPassed, res.Tables, res.TookMs, diffs, reason, detail, kept); err != nil {
		u.logf("database upgrades: could not record an upgrade: %v", err)
	}
	entry := actions.Followup("database.upgrade.run", st.Call, activity.Entry{TargetKind: "service", TargetID: st.DatabaseID.String(),
		Summary: UpgradeSummary(st.Name, st.From, st.To.Version, res)})
	if err := activity.Insert(bg, u.Pool, entry); err != nil {
		u.logf("database upgrades: could not record an upgrade: %v", err)
	}
}

// UpgradeStepSummary is how a finished step of an upgrade reads in
// Activity. The switch, the last step, reads as the upgrade's own end.
func UpgradeStepSummary(name, to string, step int, d UpgradeDetail) string {
	word, steps := d.word(), stepsOf(d.Engine)
	what := ""
	switch step {
	case 1:
		parts := "nothing used it"
		if len(d.AppNames) > 0 {
			parts = strings.Join(d.AppNames, " and ") + " stopped"
		}
		what = parts
		if d.Safety != "" {
			what += "; " + d.Safety
		}
	case 2:
		what = "PostgreSQL " + to + " started on a new volume, out of sight"
		if MySQLLike(d.Engine) {
			what = "its files copied to a new volume, with the database stopped; the old volume is kept as it was"
		}
	case 3:
		what = "the data moved to PostgreSQL " + to
		if MySQLLike(d.Engine) {
			what = word + " " + to + " started on the copy, out of sight, and upgraded it"
		}
	case 4:
		what = "the same rows and answers on both"
	}
	label := ""
	if step > 0 && step < len(steps) {
		label = ", " + steps[step]
	}
	return fmt.Sprintf("Upgrading %s to %s %s: step %d of %d done%s: %s.", name, word, to, step, len(steps)-1, label, what)
}

// UpgradeSummary is how an upgrade reads in Activity.
func UpgradeSummary(name, from, to string, r UpgradeResult) string {
	word, steps := r.Detail.word(), stepsOf(r.Detail.Engine)
	parts := "its parts"
	if len(r.Detail.AppNames) > 0 {
		parts = strings.Join(r.Detail.AppNames, " and ")
	}
	switch r.State {
	case RunPassed:
		safety := ""
		if r.Detail.Safety != "" {
			safety = " Before the move: " + r.Detail.Safety + "."
		}
		note := ""
		if r.Reason != "" { // roles made without a login (#1290)
			note = " " + r.Reason
		}
		if r.Warning != "" {
			checked := "the checks passed"
			if r.Tables > 0 {
				checked = fmt.Sprintf("the same rows in all %d tables and the same answers", r.Tables)
			}
			return fmt.Sprintf("Upgraded %s to %s %s: %s, but at the end %s. It stays on %s %s, since %s may have written to it already; check them. The old data is kept for 7 days: Go back is open until then, and loses what was written since the upgrade.%s%s",
				name, word, to, checked, strings.TrimSuffix(r.Warning, "."), word, to, parts, safety, note)
		}
		return fmt.Sprintf("Upgraded %s to %s %s: the same rows in all %d tables and the same answers, and %s started again and signed in. The old data is kept for 7 days; Go back is open until then.%s%s",
			name, word, to, r.Tables, parts, safety, note)
	case RunFailed:
		why := r.Reason
		if len(r.Differences) > 0 {
			why = strings.Join(r.Differences, "; ")
		}
		step := ""
		if r.Step > 0 && r.Step < len(steps) {
			step = fmt.Sprintf(" at step %d, %s", r.Step, steps[r.Step])
		}
		return fmt.Sprintf("Could not upgrade %s to %s %s%s: %s. %s is back on %s %s, on its old data, and %s started again.",
			name, word, to, step, strings.TrimSuffix(why, "."), name, word, from, parts)
	default:
		return fmt.Sprintf("Did not upgrade %s to %s %s: %s Nothing changed.", name, word, to, r.Reason)
	}
}

// RunGoBack switches a database back to the version it had.
func (u *Upgrades) RunGoBack(ctx context.Context, st GoBackStart) {
	bg := context.WithoutCancel(ctx)
	err := errors.New("going back is not available on this control server")
	if u.Upgrade != nil && u.Users != nil {
		err = u.Upgrade.GoBack(bg, st.Call.WorkspaceID, st.DatabaseID, st.Detail, u.Users)
	}
	// Ended, whichever way: an upgrade may start again (#1510 item 7).
	if _, xerr := u.Pool.Exec(bg, `update database_upgrade_runs set going_back_since = null where id = $1`, st.RunID); xerr != nil {
		u.logf("database upgrades: could not mark going back ended: %v", xerr)
	}
	w := st.Detail.word()
	summary := fmt.Sprintf("Went back to %s %s for %s, on the data it had at the upgrade.", w, st.Detail.OldVersion, st.Name)
	if err != nil {
		summary = fmt.Sprintf("Could not go back to %s %s for %s: %s. It stays on %s %s.",
			w, st.Detail.OldVersion, st.Name, strings.TrimSuffix(err.Error(), "."), w, st.Detail.NewVersion)
		if _, xerr := u.Pool.Exec(bg, `update database_upgrade_runs set went_back_at = null where id = $1`, st.RunID); xerr != nil {
			u.logf("database upgrades: could not reopen going back: %v", xerr)
		}
	}
	entry := actions.Followup("database.upgrade.back", st.Call, activity.Entry{TargetKind: "service", TargetID: st.DatabaseID.String(), Summary: summary})
	if err := activity.Insert(bg, u.Pool, entry); err != nil {
		u.logf("database upgrades: could not record going back: %v", err)
	}
}

// Clean removes the volumes upgrades kept 7 days and no longer use: the old
// one, or after going back the new one.
func (u *Upgrades) Clean(ctx context.Context, now time.Time) error {
	if u.Upgrade == nil {
		return nil
	}
	rows, err := u.Pool.Query(ctx, `select id, workspace_id, detail, went_back_at is not null from database_upgrade_runs
		where kind = 'upgrade' and state = 'passed' and kept_until < $1 and cleaned_at is null`, now)
	if err != nil {
		return err
	}
	type due struct {
		id, ws uuid.UUID
		d      UpgradeDetail
		back   bool
	}
	var all []due
	for rows.Next() {
		var x due
		var raw []byte
		if err := rows.Scan(&x.id, &x.ws, &raw, &x.back); err != nil {
			rows.Close()
			return err
		}
		_ = json.Unmarshal(raw, &x.d)
		all = append(all, x)
	}
	rows.Close()
	var errs []error
	for _, x := range all {
		vol := x.d.OldOnServer
		if x.back {
			vol = x.d.NewOnServer
		}
		if err := u.Upgrade.RemoveVolume(ctx, x.ws, x.d.Server, vol); err != nil {
			errs = append(errs, err)
			continue
		}
		if _, err := u.Pool.Exec(ctx, `update database_upgrade_runs set cleaned_at = $2 where id = $1`, x.id, now); err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Run cleans every hour until ctx ends.
func (u *Upgrades) Run(ctx context.Context) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := u.Clean(ctx, time.Now()); err != nil {
			u.logf("database upgrades: %v", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
