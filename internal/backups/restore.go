package backups

// Restore (design, section 8) as a state machine kept in the database:
// preparing (restore jobs, then the copies start), checking, ready; then
// applied or discarded (Task 12 applies), or failed. A restore makes test
// copies: hidden services (restore_of) on a network of their own, where an
// app's copy reaches its databases' copies by the addresses it already
// knows, never the live ones. A copy is not deployed, so no release step or
// schedule runs. Its address has a password shown once. A copy nobody
// applies or discards goes after 24 hours.

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"golang.org/x/crypto/bcrypt"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Restore states.
const (
	RestorePreparing = "preparing"
	RestoreChecking  = "checking"
	RestoreReady     = "ready"
	RestoreApplying  = "applying"
	RestoreApplied   = "applied"
	RestoreDiscarded = "discarded"
	RestoreFailed    = "failed"
)

const (
	copyTTL       = 24 * time.Hour
	startWait     = 3 * time.Minute
	pointWindow   = 15 * time.Minute // a set's other parts were backed up within this of the point
	restoreUser   = "restore"
	passwordChars = "abcdefghijkmnpqrstuvwxyz23456789"
)

// Check is one thing a restore checked.
type Check struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// member is one service a restore copies.
type member struct {
	Live   uuid.UUID `json:"live"`
	Copy   uuid.UUID `json:"copy"`
	Name   string    `json:"name"`
	Kind   string    `json:"kind"`
	Engine string    `json:"engine,omitempty"`
	User   string    `json:"user,omitempty"`   // a Postgres database's user and
	DBName string    `json:"dbName,omitempty"` // database; empty means app
	// Also are a PostgreSQL part's other databases (#733), restored with it.
	Also []string `json:"also,omitempty"`
	// Kept are those of Also the restore point does not hold: the copy got
	// their live data, again just before Apply (#733 review).
	Kept    []string          `json:"kept,omitempty"`
	Parts   []string          `json:"parts"`
	Points  map[string]string `json:"points"`  // part -> snapshot
	Volumes map[string]string `json:"volumes"` // live volume -> the copy's new one
	// Stored maps the volumes as the files backup named them -> the copy's
	// new ones; an earlier apply may have renamed them since.
	Stored map[string]string `json:"stored,omitempty"`
	// PITR is set when its database is built from its changes instead of
	// a nightly backup (Phase 9 point-in-time, task 5).
	PITR *memberPITR `json:"pitr,omitempty"`
}

type restoreDetail struct {
	Suffix  string    `json:"suffix"`
	Server  uuid.UUID `json:"server"`
	Members []member  `json:"members"`
	// Skip are the members (by live id) unticked at Apply: their live data,
	// settings and undo points are left exactly as they were (#866).
	Skip []uuid.UUID `json:"skip,omitempty"`
	// UndoRuns and Replaced are what an apply leaves for undo (Task 12).
	UndoRuns []uuid.UUID       `json:"undoRuns,omitempty"`
	Replaced []string          `json:"replaced,omitempty"`
	Previous map[string][]byte `json:"previous,omitempty"`
	// Rehearsal marks the copies of a major version try (databases task 10).
	Rehearsal bool `json:"rehearsal,omitempty"`
	// Point is the kind of point (PointBackup when empty); Moment is the
	// named moment's name.
	Point  string `json:"point,omitempty"`
	Moment string `json:"moment,omitempty"`
	// BackupSettings are the main member's settings in the backup, read
	// while the copies are made so the page can show them against today's
	// before Apply (#1098). Empty when settings are not restored or could
	// not be read.
	BackupSettings json.RawMessage `json:"backupSettings,omitempty"`
	// Closed is set just before Apply's last copy closes the live databases
	// a restore point lacks, and cleared once they are open again, so a
	// control server that restarts in between still opens them (#733
	// review 4).
	Closed bool `json:"closed,omitempty"`
	// Move is the move these copies are for (#546): they run on the server
	// it moves to, and only the move removes them.
	Move *uuid.UUID `json:"move,omitempty"`
	// InUse marks a failed restore whose settings had switched, once Undo is
	// over: the live parts run on its data, so it is never discarded (#2269).
	InUse bool `json:"inUse,omitempty"`
}

// Restore is one restore as people see it. The password is never here.
type Restore struct {
	ID           uuid.UUID         `json:"id"`
	WorkspaceID  uuid.UUID         `json:"-"`
	ServiceID    uuid.UUID         `json:"serviceId"`
	StorageID    uuid.UUID         `json:"storageId"`
	PointAt      time.Time         `json:"pointAt"`
	Parts        []string          `json:"parts"`
	State        string            `json:"state"`
	Copies       map[string]string `json:"copies"` // live service -> copy
	Checks       []Check           `json:"checks"`
	Address      string            `json:"address"`
	Username     string            `json:"username"`
	Error        string            `json:"error"`
	CreatedAt    time.Time         `json:"createdAt"`
	UpdatedAt    time.Time         `json:"updatedAt"`
	Members      []string          `json:"members"`      // the services copied, by name
	AlsoAffected []string          `json:"alsoAffected"` // other services an apply changes (shared volumes)
	// EnvironmentID and Deploys: the environment and the services an apply
	// deploys. A change waiting on one of them blocks Apply, so the dialog
	// lists them with Review and Discard (#1099).
	EnvironmentID uuid.UUID   `json:"environmentId"`
	Deploys       []uuid.UUID `json:"deploys"`
	// Point is backup, second or moment; Moment is the named moment's name.
	Point  string `json:"point"`
	Moment string `json:"moment,omitempty"`
	// Settings are the settings Apply would change, the backup's against
	// today's, one per setting (#1098); null when they are not known.
	Settings []deploys.StagedChange `json:"settings"`
	detail   restoreDetail
	// over restores files over the copy's volumes (a move's last copy).
	over bool
}

const restoreCols = `id, workspace_id, service_id, storage_id, point_at, parts, state, copies, checks, detail, address, username, error, created_at, updated_at`

func scanRestore(r pgx.Row) (Restore, error) {
	var x Restore
	var copies, checks, detail []byte
	err := r.Scan(&x.ID, &x.WorkspaceID, &x.ServiceID, &x.StorageID, &x.PointAt, &x.Parts, &x.State, &copies, &checks, &detail,
		&x.Address, &x.Username, &x.Error, &x.CreatedAt, &x.UpdatedAt)
	if err != nil {
		return x, err
	}
	_ = json.Unmarshal(copies, &x.Copies)
	_ = json.Unmarshal(checks, &x.Checks)
	_ = json.Unmarshal(detail, &x.detail)
	if x.Checks == nil {
		x.Checks = []Check{}
	}
	for _, m := range x.detail.Members {
		x.Members = append(x.Members, m.Name)
	}
	x.AlsoAffected = []string{}
	x.Deploys = []uuid.UUID{}
	x.Point, x.Moment = x.detail.Point, x.detail.Moment
	if x.Point == "" {
		x.Point = PointBackup
	}
	return x, nil
}

// GetRestore returns one of a workspace's restores.
func GetRestore(ctx context.Context, q db.Querier, ws, id uuid.UUID) (Restore, error) {
	x, err := scanRestore(q.QueryRow(ctx, `select `+restoreCols+` from restores where workspace_id = $1 and id = $2`, ws, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return Restore{}, ErrNotFound
	}
	if err != nil {
		return x, err
	}
	if x.AlsoAffected, err = alsoAffected(ctx, q, x); err != nil {
		return x, err
	}
	if err := q.QueryRow(ctx, `select environment_id from services where workspace_id = $1 and id = $2`, ws, x.ServiceID).Scan(&x.EnvironmentID); err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return x, err
	}
	if len(x.detail.BackupSettings) > 0 && len(x.detail.Members) > 0 {
		var today json.RawMessage
		if err := q.QueryRow(ctx, `select settings from services where id = $1`, x.detail.Members[0].Live).Scan(&today); err == nil {
			back := x.detail.BackupSettings
			if x.detail.Members[0].Kind == "database" {
				// What Apply puts back (#2270).
				if back, err = keepData(back, today); err != nil {
					return x, err
				}
			}
			x.Settings = settingsChanges(today, back)
		} else if !errors.Is(err, pgx.ErrNoRows) {
			return x, err
		}
	}
	ps, err := plan(ctx, q, x)
	for _, p := range ps {
		x.Deploys = append(x.Deploys, p.id)
	}
	return x, err
}

// settingsChanges lists where a backup's settings differ from today's, as
// Apply would put them back. A database's own settings count one by one
// (database.version), without its timeline, which names its history and
// never a setting people chose.
func settingsChanges(today, backup json.RawMessage) []deploys.StagedChange {
	// Both read over the defaults, as a deploy reads them: a setting left
	// out is its default, not a change.
	now, then := services.Defaults(), services.Defaults()
	if json.Unmarshal(today, &now) != nil || json.Unmarshal(backup, &then) != nil {
		return nil
	}
	nowDB, thenDB := now.Database, then.Database
	now.Database, then.Database = nil, nil
	out := deploys.SettingChanges(now, then)
	if out == nil {
		out = []deploys.StagedChange{}
	}
	var a, b map[string]json.RawMessage
	_ = json.Unmarshal(nowDB, &a)
	_ = json.Unmarshal(thenDB, &b)
	delete(a, "timeline")
	delete(b, "timeline")
	var keys []string
	for k := range a {
		keys = append(keys, k)
	}
	for k := range b {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range slices.Compact(keys) {
		if string(a[k]) == string(b[k]) {
			continue
		}
		c := deploys.StagedChange{Kind: deploys.KindSettings, Target: "database." + k, Change: "changed", Before: plain(a[k]), After: plain(b[k])}
		switch {
		case a[k] == nil:
			c.Change = "added"
		case b[k] == nil:
			c.Change = "deleted"
		}
		out = append(out, c)
	}
	return out
}

// plain shows a JSON value as words: strings without quotes.
func plain(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	return string(raw)
}

func (d *Deps) setState(ctx context.Context, id uuid.UUID, state, errMsg string) {
	if _, err := d.Pool.Exec(ctx, `update restores set state = $2, error = $3, updated_at = $4 where id = $1`, id, state, errMsg, d.now()); err != nil {
		d.logf("backups: restore %s: could not record %s: %v", id, state, err)
	}
}

func randomWord(n int, alphabet string) string {
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(alphabet))))
		b[i] = alphabet[k.Int64()]
	}
	return string(b)
}

// pointFor is the newest successful backup of a service's part in a storage
// at or within slack after a point in time, with the volumes a files backup
// copied.
func pointFor(ctx context.Context, q db.Querier, service, storage uuid.UUID, part string, at time.Time, slack time.Duration) (string, []string, error) {
	var snap string
	var vols []string
	err := q.QueryRow(ctx, `select snapshot_id, volumes from backup_runs where service_id = $1 and storage_id = $2 and part = $3
		and status = 'succeeded' and snapshot_id <> '' and finished_at <= $4 order by finished_at desc limit 1`,
		service, storage, part, at.Add(slack)).Scan(&snap, &vols)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", nil, nil
	}
	return snap, vols, err
}

// restoredSuffix is what each apply adds to a volume's name.
var restoredSuffix = regexp.MustCompile(`-r[a-z]{6}$`)

// volumeBase is a Docker volume's setting name, without the environment's
// prefix or the suffixes earlier applies added.
func volumeBase(env uuid.UUID, name string) string {
	b := strings.TrimPrefix(name, deploys.VolumeName(env, ""))
	if proto.IsAnonVolume(b) {
		b = "data-" + b[:12] // an adopted volume, named as its restored copies are (#227)
	}
	for restoredSuffix.MatchString(b) {
		b = restoredSuffix.ReplaceAllString(b, "")
	}
	return b
}

// storedVolumes maps the volumes a backup copied to the copy's new volumes,
// matching them to today's live volumes by their setting name.
func storedVolumes(env uuid.UUID, stored []string, current map[string]string) (map[string]string, error) {
	if len(stored) == 0 {
		return current, nil // backed up before names were recorded: today's names
	}
	out := map[string]string{}
	for _, s := range stored {
		found := false
		for c, to := range current {
			if volumeBase(env, c) == volumeBase(env, s) {
				out[s], found = to, true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("its volume %s is no longer in its settings, so its files have nowhere to go", volumeBase(env, s))
		}
	}
	return out, nil
}

type restoreInput struct {
	ServiceID     uuid.UUID    `json:"serviceId"`
	StorageID     uuid.UUID    `json:"storageId"`
	At            time.Time    `json:"at"`
	Parts         []string     `json:"parts"`
	WithDatabases *[]uuid.UUID `json:"withDatabases"`
	// Point is backup (the default), second or moment; Moment is the named
	// moment's id (Phase 9 point-in-time, task 5).
	Point  string     `json:"point"`
	Moment *uuid.UUID `json:"moment"`
	moment *pitrMoment
}

// pitr says whether the restore goes back to a second or a moment.
func (in restoreInput) pitr() bool { return in.Point == PointSecond || in.Point == PointMoment }

// newMember builds a member: the live service, its running spec, and where
// each part comes from.
func (d *Deps) newMember(ctx context.Context, q db.Querier, c actions.Call, live uuid.UUID, parts []string, in *restoreInput, suffix string) (member, error) {
	name, kind, err := serviceOf(ctx, q, c, live)
	if err != nil {
		return member{}, err
	}
	m := member{Live: live, Copy: uuid.Must(uuid.NewV7()), Name: name, Kind: kind, Parts: parts, Points: map[string]string{}, Volumes: map[string]string{}}
	if kind == "database" {
		ds, _ := databaseSettings(ctx, q, live)
		m.Engine, m.User, m.DBName, m.Also = ds.Engine, ds.User, ds.DBName, ds.Databases
	}
	ds, err := deploys.RunningOf(ctx, q, d.Box, live)
	if err != nil {
		return member{}, err
	}
	if ds == nil {
		return member{}, actions.Invalid(name + " has not been deployed yet, so there is nothing to make a copy of.")
	}
	var env uuid.UUID
	if err := q.QueryRow(ctx, `select environment_id from services where id = $1`, live).Scan(&env); err != nil {
		return member{}, err
	}
	for _, v := range ds.Volumes {
		m.Volumes[v.Volume] = v.Volume + "-r" + suffix
		if v.Adopted && proto.IsAnonVolume(v.Volume) {
			// An adopted volume has Docker's own 64-character name: its copy
			// gets a short name of the environment's, which the part's
			// setting can hold once it is applied (#227).
			m.Volumes[v.Volume] = deploys.VolumeName(env, "data-"+v.Volume[:12]+"-r"+suffix)
		}
	}
	slack := pointWindow
	if in.pitr() {
		slack = 0 // files and Redis from the nightly backup before the second
	}
	for _, part := range parts {
		if in.pitr() && part == PartDatabase && m.Engine == "postgres" {
			var mo *pitrMoment
			if in.moment != nil && in.moment.ServiceID == live {
				mo = in.moment
			}
			if m.PITR, err = d.pitrPoint(ctx, q, c.WorkspaceID, live, name, in.At, mo); err != nil {
				return member{}, err
			}
			continue
		}
		snap, vols, err := pointFor(ctx, q, live, in.StorageID, part, in.At, slack)
		if err != nil {
			return member{}, err
		}
		if snap == "" && in.pitr() {
			return member{}, actions.Invalid(fmt.Sprintf("There is no backup of %s's %s in that storage from before then.", name, part))
		}
		if snap == "" {
			return member{}, actions.Invalid(fmt.Sprintf("There is no backup of %s's %s in that storage at that time.", name, part))
		}
		m.Points[part] = snap
		if part == PartVolumes {
			if m.Stored, err = storedVolumes(env, vols, m.Volumes); err != nil {
				return member{}, actions.Invalid(name + " can't be restored from that point: " + err.Error() + ".")
			}
		}
	}
	return m, nil
}

func registerRestoreActions(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "backup.restore.start", Risk: actions.RiskMedium, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in restoreInput
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			id, password, err := d.startRestore(ctx, tx, c, &in)
			if err != nil {
				return actions.Result{}, err
			}
			name, _, _ := serviceOf(ctx, tx, c, in.ServiceID)
			summary := fmt.Sprintf("Started restoring %s from %s into a test copy", name, in.At.UTC().Format("2 Jan 15:04 UTC"))
			switch {
			case in.moment != nil:
				summary = fmt.Sprintf("Started restoring %s to the moment “%s” into a test copy", name, in.moment.Name)
			case in.Point == PointSecond:
				summary = fmt.Sprintf("Started restoring %s to %s into a test copy", name, in.At.UTC().Format("2 Jan 15:04:05 UTC"))
			}
			return actions.Result{
				Output: map[string]any{"id": id, "username": restoreUser, "password": password},
				Activity: activity.Entry{Summary: summary,
					TargetKind: "service", TargetID: in.ServiceID.String()},
				AfterCommit: func() { d.goRestore(func(ctx context.Context) { d.prepare(ctx, id) }) },
			}, nil
		},
	})

	reg.Register(actions.Definition{
		Name: "backup.restore.discard", Risk: actions.RiskSafe, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				ID uuid.UUID `json:"id"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			x, err := GetRestore(ctx, tx, c.WorkspaceID, in.ID)
			if err != nil {
				return actions.Result{}, err
			}
			if _, _, err := serviceOf(ctx, tx, c, x.ServiceID); err != nil {
				return actions.Result{}, err
			}
			if len(x.detail.Previous) > 0 {
				return actions.Result{}, actions.Invalid("This restore already switched live services to the restored data, so discarding it would delete that data. Use Undo to put them back.")
			}
			if x.detail.InUse {
				return actions.Result{}, actions.Invalid("The live services run on this restore's data now, so there is nothing to discard.")
			}
			// Also while it prepares or checks: Stop (#866).
			ok, err := claim(ctx, tx, x.ID, RestoreDiscarded, d.now(), RestoreReady, RestoreFailed, RestorePreparing, RestoreChecking)
			if err != nil {
				return actions.Result{}, err
			}
			if !ok {
				return actions.Result{}, actions.Invalid("This restore can't be discarded now: it is " + x.State + ".")
			}
			summary := "Discarded a test copy"
			if x.State == RestorePreparing || x.State == RestoreChecking {
				summary = "Stopped a restore while it was being prepared"
			}
			return actions.Result{Output: map[string]any{"ok": true},
				Activity: activity.Entry{Summary: summary, TargetKind: "service", TargetID: x.ServiceID.String()},
				AfterCommit: func() {
					d.goRestore(func(ctx context.Context) {
						// Its preparing work ends before anything is removed.
						d.stopPrep(ctx, x.ID, x.detail.Server)
						d.discard(ctx, x.ID)
					})
				}}, nil
		},
	})
}

// claim moves a restore to a new state only from one of the expected ones,
// and only while nothing has switched live services (an empty "previous"),
// unless the new state is applying; ok is false when it was not there.
func claim(ctx context.Context, q db.Querier, id uuid.UUID, to string, now time.Time, from ...string) (bool, error) {
	tag, err := q.Exec(ctx, `update restores set state = $2, error = '', updated_at = $3 where id = $1 and state = any($4)
		and ($2 = 'applying' or not (detail ? 'previous')) and not coalesce((detail->>'inUse')::boolean, false)`, id, to, now, from)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() == 1, nil
}

// linkedDatabases are the databases linked to an app.
func linkedDatabases(ctx context.Context, q db.Querier, app uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, `select l.database_id from database_links l join services s on s.id = l.database_id
		where l.service_id = $1 order by s.name`, app)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
}

// goRestore runs restore work in the background; WaitRestores waits for it.
func (d *Deps) goRestore(fn func(context.Context)) {
	d.restoring.Add(1)
	go func() {
		defer d.restoring.Done()
		fn(context.Background())
	}()
}

// WaitRestores waits for restore work started in the background.
func (d *Deps) WaitRestores() { d.restoring.Wait() }

// restoreJob runs a restore job on the restore's server.
func (d *Deps) restoreJob(ctx context.Context, x Restore, b *proto.BackupJob) (proto.JobResult, error) {
	st, err := GetStorage(ctx, d.Pool, x.WorkspaceID, x.StorageID)
	if err != nil {
		return proto.JobResult{}, err
	}
	secret, err := d.secretOf(st)
	if err != nil {
		return proto.JobResult{}, err
	}
	// The current generation: restic opens every point, old or new, with it.
	wrapped, err := d.CurrentWrap(ctx, x.WorkspaceID, x.detail.Server)
	if err != nil {
		return proto.JobResult{}, err
	}
	b.Repo, b.Wrapped = RepoFor(st, x.WorkspaceID, secret), wrapped
	jid := uuid.NewString()
	defer d.trackJob(x.ID, jid)()
	if err := ctx.Err(); err != nil {
		return proto.JobResult{}, err // stopped: never sent
	}
	res, err := d.Jobs.RunJob(ctx, x.detail.Server, proto.Job{ID: jid, Kind: proto.JobBackupRestore, Timeout: backupTimeout, Backup: b}, nil)
	if err != nil {
		return res, fmt.Errorf("could not reach the server: %w", err)
	}
	if !res.OK {
		return res, errors.New(res.Message)
	}
	return res, nil
}

// prepare restores into the copies, starts them and checks them.
func (d *Deps) prepare(ctx context.Context, id uuid.UUID) {
	// Stop can end this work (#866); state is then written only while the
	// restore is still preparing or checking, never over a stopped one.
	ctx, end := d.startPrep(ctx, id)
	defer end()
	x, err := scanRestore(d.Pool.QueryRow(ctx, `select `+restoreCols+` from restores where id = $1`, id))
	if err != nil {
		d.logf("backups: restore %s: %v", id, err)
		return
	}
	if x.State != RestorePreparing {
		return // stopped before it began: nothing to make
	}
	fail := func(err error) {
		if ctx.Err() != nil {
			return // stopped: Stop cleans up
		}
		if _, err2 := d.Pool.Exec(context.Background(), `update restores set state = $2, error = $3, updated_at = $4
			where id = $1 and state in ('preparing', 'checking')`, id, RestoreFailed, sentence(err), d.now()); err2 != nil {
			d.logf("backups: restore %s: could not record failed: %v", id, err2)
		}
	}
	// Before the copies start: files into new volumes, Redis data in place,
	// and a database built from its changes.
	for i := range x.detail.Members {
		m := &x.detail.Members[i]
		if m.PITR != nil {
			if err := d.pitrRestoreJob(ctx, x, m); err != nil {
				fail(fmt.Errorf("building %s from its changes: %w", m.Name, err))
				return
			}
			if raw, err := json.Marshal(x.detail); err == nil {
				if _, err := d.Pool.Exec(ctx, `update restores set detail = $2, updated_at = $3 where id = $1`, id, raw, d.now()); err != nil {
					d.logf("backups: restore %s: %v", id, err)
				}
			}
		}
		if snap := m.Points[PartVolumes]; snap != "" && len(m.Volumes) > 0 {
			into := m.Stored
			if len(into) == 0 {
				into = m.Volumes
			}
			if _, err := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: snap, Into: &proto.RestoreTarget{Volumes: into}}); err != nil {
				fail(fmt.Errorf("restoring the files of %s: %w", m.Name, err))
				return
			}
		}
		if snap := m.Points[PartDatabase]; snap != "" && proto.RedisLike(m.Engine) {
			var data string
			for _, v := range m.Volumes {
				data = v
			}
			if _, err := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: snap, Into: &proto.RestoreTarget{
				Database: &proto.DBRef{ServiceID: m.Copy.String(), Engine: m.Engine}, Volumes: map[string]string{"data": data}}}); err != nil {
				fail(fmt.Errorf("restoring the data of %s: %w", m.Name, err))
				return
			}
		}
	}
	// The backup's settings, read now so the page shows what Apply would
	// change (#1098). A failed read only leaves them unshown: Apply reads
	// them again and stops there if it still cannot.
	if main := x.detail.Members[0]; main.Points[PartSettings] != "" {
		if res, err := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: main.Points[PartSettings], Parts: []string{PartSettings}}); err == nil {
			var part struct {
				Settings json.RawMessage `json:"settings"`
			}
			if json.Unmarshal(res.Backup.Settings, &part) == nil && len(part.Settings) > 0 {
				x.detail.BackupSettings = part.Settings
				// Written only while it is still preparing, as every step here is.
				if raw, err := json.Marshal(x.detail); err == nil {
					if _, err := d.Pool.Exec(ctx, `update restores set detail = $2, updated_at = $3 where id = $1 and state = 'preparing'`, id, raw, d.now()); err != nil {
						d.logf("backups: restore %s: %v", id, err)
					}
				}
			}
		} else if ctx.Err() != nil {
			return // stopped: Stop cleans up
		} else {
			d.logf("backups: restore %s: could not read the backup's settings: %v", id, err)
		}
	}
	// The copies start, as the live services run, on the restore's network.
	for _, m := range x.detail.Members {
		live, err := deploys.RunningOf(ctx, d.Pool, d.Box, m.Live)
		if err != nil || live == nil {
			fail(fmt.Errorf("%s has no running settings to copy", m.Name))
			return
		}
		ds := deploys.TestCopy(*live, m.Copy.String(), m.Name+"-restore-"+x.detail.Suffix, x.ID, m.Volumes)
		if err := deploys.SaveRunning(ctx, d.Pool, d.Box, x.WorkspaceID, m.Copy, ds); err != nil {
			fail(err)
			return
		}
	}
	if d.Push != nil {
		if err := d.Push(ctx, x.detail.Server); err != nil {
			fail(fmt.Errorf("could not tell the server to start the copies: %w", err))
			return
		}
	}
	if tag, err := d.Pool.Exec(ctx, `update restores set state = 'checking', error = '', updated_at = $2 where id = $1 and state = 'preparing'`,
		id, d.now()); err != nil || tag.RowsAffected() == 0 {
		return // stopped meanwhile: Stop cleans up
	}
	var checks []Check
	keptAny := false
	for i, m := range x.detail.Members {
		up := d.waitRunning(ctx, x.detail.Server, m.Copy)
		if m.Kind == "app" {
			c := Check{Name: m.Name + " starts and passes its health check", OK: up == ""}
			c.Detail = up
			if up == "" {
				c.Detail = "Running."
			}
			checks = append(checks, c)
			continue
		}
		c := Check{Name: m.Name + " restored without errors"}
		switch {
		case up != "":
			c.Detail = up
		case m.PITR != nil:
			c = d.pitrCheck(ctx, x, m)
		case m.Engine == "postgres" && m.Points[PartDatabase] != "":
			res, err := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase],
				Database: m.liveRef(), Into: &proto.RestoreTarget{Database: m.ref()}})
			switch {
			case err != nil && res.Backup != nil && len(res.Backup.Stopped) > 0:
				// A database this point lacks keeps its live data, which a
				// stopped part cannot give (#733 review).
				names := res.Backup.Stopped
				its := map[bool]string{true: "its", false: "their"}[len(names) == 1]
				c.Detail = m.Name + " is stopped, so " + strings.Join(names, ", ") + " cannot keep " + its +
					" live data. Start " + m.Name + " first, then restore again."
			case err != nil:
				c.Detail = sentence(err)
			default:
				c.OK, c.Detail = true, counts(res.Backup.Tables)
				if len(res.Backup.Kept) > 0 {
					c.Detail += " " + KeptWords(res.Backup.Kept)
					x.detail.Members[i].Kept, keptAny = res.Backup.Kept, true
				}
				// How the tables' owners came back, said before Apply (#1268).
				if o, ok := ownersCheck(m.Name, res.Backup); ok {
					checks = append(checks, c)
					c = o
					// In Activity too, also roles made without a login: that
					// check passes, and a replace-with-backup goes on (#1290).
					if note := OwnersNote(res.Backup); note != "" {
						ws := x.WorkspaceID
						if err := activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Backups",
							Action: "backup.restore.owners", TargetKind: "service", TargetID: m.Live.String(),
							Summary: m.Name + ", in the test copy: " + note}); err != nil {
							d.logf("backups: restore %s: %v", id, err)
						}
					}
				}
			}
		case databases.OwnDatabaseEach(m.Engine) && m.Points[PartDatabase] != "":
			// The apps' users are made again in the copy, so they sign in as
			// before once it takes the part's place (#96, #1442.5, #715).
			users, err := databases.MySQLRestoreUsers(ctx, d.Pool, d.Box, m.Live)
			if err == nil {
				var res proto.JobResult
				res, err = d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase],
					Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: m.Copy.String(), Engine: m.Engine}, Users: users}})
				if err == nil {
					c.OK, c.Detail = true, counts(res.Backup.Tables)
					why := ObjectsDiffer(objectsOf(res.Backup), savedOf(ctx, d.Pool, m.Points[PartDatabase]))
					if m.Engine == databases.ClickHouse {
						why = RowsDiffer(rowsOf(res.Backup), savedOf(ctx, d.Pool, m.Points[PartDatabase]))
					}
					if why != "" {
						c.OK, c.Detail = false, sentence(errors.New(why))
					}
				}
			}
			if err != nil {
				c.Detail = sentence(err)
			}
		case proto.RedisLike(m.Engine) && m.Points[PartDatabase] != "":
			res, err := d.restoreJob(ctx, x, &proto.BackupJob{SnapshotID: m.Points[PartDatabase],
				Into: &proto.RestoreTarget{Database: &proto.DBRef{ServiceID: m.Copy.String(), Engine: m.Engine}}})
			if err != nil {
				c.Detail = sentence(err)
			} else {
				c.OK, c.Detail = RedisCountOK(res.Backup.Tables, savedKeysOf(ctx, d.Pool, m.Points[PartDatabase]))
			}
		default:
			c.OK, c.Detail = true, "Running."
		}
		checks = append(checks, c)
	}
	if keptAny {
		// Apply brings their newest live data into the copy again.
		if _, err := d.Pool.Exec(ctx, `update restores set detail = $2, updated_at = $3 where id = $1 and state = 'checking'`, id, mustJSON(x.detail), d.now()); err != nil {
			d.logf("backups: restore %s: %v", id, err)
		}
	}
	address := ""
	var isTest bool
	_ = d.Pool.QueryRow(ctx, `select test from restores where id = $1`, id).Scan(&isTest)
	// Automated restore tests never get a temporary address.
	if !isTest {
		if s, err := services.Get(ctx, d.Pool, actions.Actor{Kind: actions.ActorSystem}, x.WorkspaceID, x.detail.Members[0].Copy); err == nil {
			if t := domains.Temporary(ctx, d.Pool, s); t != "" {
				address = "https://" + t
			}
		}
	}
	raw, _ := json.Marshal(checks)
	if _, err := d.Pool.Exec(ctx, `update restores set state = 'ready', checks = $2, address = $3, updated_at = $4 where id = $1 and state = 'checking'`,
		id, raw, strings.TrimPrefix(address, "https://"), d.now()); err != nil {
		d.logf("backups: restore %s: %v", id, err)
	}
}

// KeptWords says which databases of a PostgreSQL part a restore point does
// not hold, so they keep their data (#733 review).
func KeptWords(names []string) string {
	if len(names) == 1 {
		return names[0] + " is not in this backup; it keeps its data."
	}
	return strings.Join(names, ", ") + " are not in this backup; they keep their data."
}

// savedKeysOf is how many keys the backup at snapshot held, or -1 when it
// is not known (an older backup).
func savedKeysOf(ctx context.Context, q db.Querier, snapshot string) int64 {
	var n *int64
	if err := q.QueryRow(ctx, `select saved_keys from backup_runs where snapshot_id = $1 and saved_keys is not null
		order by queued_at desc limit 1`, snapshot).Scan(&n); err != nil || n == nil {
		return -1
	}
	return *n
}

// savedOf is what the backup run that made snapshot recorded it saved, or
// nil when it recorded nothing.
func savedOf(ctx context.Context, q db.Querier, snapshot string) *proto.BackupSaved {
	var id uuid.UUID
	if err := q.QueryRow(ctx, `select id from backup_runs where snapshot_id = $1 order by queued_at desc limit 1`, snapshot).Scan(&id); err != nil {
		return nil
	}
	s, known, err := SavedOf(ctx, q, id)
	if err != nil || !known {
		return nil
	}
	return &s
}

// rowsOf is what a ClickHouse restore found, per table (#715).
func rowsOf(b *proto.BackupResult) []proto.TableRows {
	if b == nil || b.Saved == nil {
		return nil
	}
	return b.Saved.Rows
}

// objectsOf is what a MariaDB or MySQL restore found, per database.
func objectsOf(b *proto.BackupResult) []proto.DBObjects {
	if b == nil || b.Saved == nil {
		return nil
	}
	return b.Saved.Objects
}

// OwnersNoneWords is the sentence for a PostgreSQL restore whose tables came
// back owned by the database's main user (#1268).
func OwnersNoneWords(why string) string {
	return "Restored without the app's own owners: " + strings.TrimSuffix(why, ".") + ". Its own database user may not reach these tables."
}

// NoLoginWords is the sentence for roles a restore made without a login.
func NoLoginWords(names []string) string {
	return "Made without a login, as none was found to copy: " + strings.Join(names, ", ") + ". If the app logs in as one of them, set its password again."
}

// OwnersNote is what a PostgreSQL restore's result says about its tables'
// owners, in words: lost, or roles made without a login; "" otherwise.
func OwnersNote(b *proto.BackupResult) string {
	switch {
	case b == nil:
		return ""
	case b.Owners == proto.OwnersNone:
		return OwnersNoneWords(b.OwnersWhy)
	case len(b.NoLogin) > 0:
		return NoLoginWords(b.NoLogin)
	}
	return ""
}

// ownersCheck is the check that says how a PostgreSQL restore's tables'
// owners came back; ok is false when the helper did not say (before 1.6.1).
func ownersCheck(name string, b *proto.BackupResult) (Check, bool) {
	c := Check{Name: name + " keeps its tables' owners"}
	switch {
	case b == nil || b.Owners == "":
		return c, false
	case b.Owners == proto.OwnersNone:
		c.Detail = OwnersNoneWords(b.OwnersWhy)
	case len(b.NoLogin) > 0:
		c.OK, c.Detail = true, "Yes. "+NoLoginWords(b.NoLogin)
	default:
		c.OK, c.Detail = true, "Yes."
	}
	return c, true
}

// RedisCountOK checks a restored Redis copy's keys against its backup's
// (want < 0: not known). A copy with no keys from a backup that had some
// failed to load its data and is never used (#596).
func RedisCountOK(found []proto.Count, want int64) (bool, string) {
	var got int64
	for _, c := range found {
		if c.Name == "keys" {
			got = c.N
		}
	}
	if want > 0 && got == 0 {
		return false, fmt.Sprintf("The copy has no keys, but its backup had %d: its data did not load.", want)
	}
	return true, counts(found)
}

// counts is "orders: 3, customers: 12", or "No tables." for none.
func counts(c []proto.Count) string {
	if len(c) == 0 {
		return "No tables."
	}
	parts := make([]string, len(c))
	for i, x := range c {
		parts[i] = fmt.Sprintf("%s: %d", x.Name, x.N)
	}
	return strings.Join(parts, ", ")
}

// waitRunning waits for a copy to run and not be unhealthy; it is the reason
// it did not, or "".
func (d *Deps) waitRunning(ctx context.Context, server, copy uuid.UUID) string {
	deadline := time.Now().Add(startWait) // real time: copies start in real time
	last := "It did not start."
	for {
		if d.Actual != nil {
			if a, ok := d.Actual(server); ok {
				for _, s := range a.Services {
					if s.ID != copy.String() {
						continue
					}
					for _, c := range s.Containers {
						switch {
						case c.State == "running" && c.Health != "unhealthy" && c.Health != "starting":
							return ""
						case c.Health == "unhealthy":
							last = "It runs, but its health check fails."
						case c.State != "":
							last = "It is " + c.State + "."
						}
					}
				}
			}
		}
		if !time.Now().Before(deadline) || ctx.Err() != nil {
			return last + " Waited " + startWait.String() + "."
		}
		time.Sleep(2 * time.Second)
	}
}

// discard removes a restore's copies, then their volumes.
func (d *Deps) discard(ctx context.Context, id uuid.UUID) {
	x, err := scanRestore(d.Pool.QueryRow(ctx, `select `+restoreCols+` from restores where id = $1`, id))
	if err != nil {
		return
	}
	var ids []uuid.UUID
	var vols []string
	for _, m := range x.detail.Members {
		ids = append(ids, m.Copy)
		for _, v := range m.Volumes {
			vols = append(vols, v)
		}
	}
	slices.Sort(vols)
	if len(x.detail.Previous) > 0 {
		return // live services use these volumes now
	}
	// A failed Apply's last copy may have left the kept databases closed.
	if x.detail.Closed {
		d.reopenKept(ctx, x)
	}
	if _, err := d.Pool.Exec(ctx, `delete from services where id = any($1) and restore_of is not null`, ids); err != nil {
		d.logf("backups: restore %s: could not remove its copies: %v", id, err)
		return
	}
	if d.Push != nil {
		_ = d.Push(ctx, x.detail.Server)
	}
	// Never one a live part names, now its copies are gone, whatever the restore says (#2269).
	if vols, err = d.unusedVolumes(ctx, x.WorkspaceID, x.detail.Server, vols); err != nil {
		d.logf("backups: restore %s: kept its volumes, as Stackstead could not check who uses them: %v", id, err)
		vols = nil
	}
	d.removeVolumes(ctx, x.WorkspaceID, x.detail.Server, vols)
}

// removeVolume asks a server to remove one volume and says whether it is gone.
func (d *Deps) removeVolume(ctx context.Context, server uuid.UUID, volume string) bool {
	res, err := d.Jobs.RunJob(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobVolumeRemove, Timeout: time.Minute,
		Backup: &proto.BackupJob{Volumes: []string{volume}}}, nil)
	return err == nil && res.OK
}

// removeVolumes removes volumes on a server once nothing uses them, trying
// a few times while the containers go.
func (d *Deps) removeVolumes(ctx context.Context, ws, server uuid.UUID, vols []string) {
	if len(vols) == 0 {
		return
	}
	for try := range 3 {
		// One at a time: one that is refused must not hold back the others.
		var left []string
		for _, v := range vols {
			if !d.removeVolume(ctx, server, v) {
				left = append(left, v)
			}
		}
		if vols = left; len(vols) == 0 {
			return
		}
		if try < 2 {
			time.Sleep(10 * time.Second)
		}
	}
	// Not removed yet (its containers still going, the server busy or away):
	// kept, and tried again until it is (#2055), never given up for good.
	d.logf("backups: could not remove volumes %v on server %s yet; trying again later", vols, server)
	if _, err := d.Pool.Exec(context.WithoutCancel(ctx), `insert into volume_removals (server_id, workspace_id, volume, next_at)
		select $1, $2, v, now() + $4::interval from unnest($3::text[]) v on conflict do nothing`,
		server, ws, vols, fmt.Sprintf("%d seconds", int(removalRetry.Seconds()))); err != nil {
		d.logf("backups: could not keep volumes %v to remove later: %v", vols, err)
	}
}

// removalRetry is how long a volume a server could not remove waits before
// it is asked again (#2055).
const removalRetry = 15 * time.Minute

// retryRemovals asks servers again to remove the volumes they could not
// (#2055). A removed volume, or one already gone, is done; one still refused
// waits removalRetry again. What was unwanted then may be wanted now: an import
// uses its part's own volume, the same one on its second try, so each is
// checked against the parts first (#2084). One a part uses comes off the list
// for good; one whose only user is held stopped, as after a failed import,
// waits: starting that import again removes it (clearLeftover). When it cannot
// be checked, nothing is removed.
func (d *Deps) retryRemovals(ctx context.Context, now time.Time) error {
	rows, err := d.Pool.Query(ctx, `select server_id, workspace_id, volume from volume_removals where next_at <= $1 order by server_id, volume`, now)
	if err != nil {
		return err
	}
	type due struct {
		server, ws uuid.UUID
		volume     string
	}
	all, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (due, error) {
		var x due
		return x, r.Scan(&x.server, &x.ws, &x.volume)
	})
	if err != nil {
		return err
	}
	for _, x := range all {
		use, err := d.volumeUse(ctx, x.ws, x.server, x.volume)
		if err != nil {
			d.logf("backups: kept volume %s for now: %v", x.volume, err)
			use = volumeHeld
		}
		if use == volumeUsed {
			d.logf("backups: volume %s is in use again, so it is not removed", x.volume)
		}
		if use == volumeUsed || use == volumeFree && d.removeVolume(ctx, x.server, x.volume) {
			if _, err := d.Pool.Exec(ctx, `delete from volume_removals where server_id = $1 and volume = $2`, x.server, x.volume); err != nil {
				return err
			}
			continue
		}
		if _, err := d.Pool.Exec(ctx, `update volume_removals set tries = tries + 1, next_at = $3 where server_id = $1 and volume = $2`,
			x.server, x.volume, now.Add(removalRetry)); err != nil {
			return err
		}
	}
	return nil
}

// Who uses a volume that waits to be removed.
const (
	volumeFree = iota // no part names it
	volumeHeld        // only parts Stackstead holds stopped do
	volumeUsed        // a part that runs, or that someone stopped, does
)

// volumeUse says who uses a volume on a server, by what the workspace's parts
// save and what they run.
func (d *Deps) volumeUse(ctx context.Context, ws, server uuid.UUID, volume string) (int, error) {
	rows, err := d.Pool.Query(ctx, `select s.id, coalesce((s.settings->>'paused')::boolean, false) and coalesce((s.settings->>'held')::boolean, false)
			and (s.live_settings is null or coalesce((s.live_settings->>'paused')::boolean, false))
		from services s join environments e on e.id = s.environment_id where s.workspace_id = $1 and e.server_id = $2`, ws, server)
	if err != nil {
		return 0, err
	}
	held := map[uuid.UUID]bool{}
	var id uuid.UUID
	var h bool
	if _, err := pgx.ForEachRow(rows, []any{&id, &h}, func() error { held[id] = h; return nil }); err != nil {
		return 0, err
	}
	// Any mention of the full name counts, in any part of the workspace (#602).
	named, err := d.notNamed(ctx, ws, []string{volume})
	if err != nil {
		return 0, err
	}
	if len(named) == 0 {
		return volumeUsed, nil
	}
	users, err := d.volumeUsers(ctx, ws, server)
	if err != nil {
		return 0, err
	}
	use := volumeFree
	for _, part := range users[volume] {
		if !held[part] {
			return volumeUsed, nil
		}
		use = volumeHeld
	}
	return use, nil
}

// clearLeftover removes a volume an earlier try left and could not remove, before
// it is filled again; it says why when the server still refuses (#2084).
func (d *Deps) clearLeftover(ctx context.Context, server uuid.UUID, volume string) error {
	var waits bool
	if err := d.Pool.QueryRow(ctx, `select exists (select 1 from volume_removals where server_id = $1 and volume = $2)`, server, volume).Scan(&waits); err != nil || !waits {
		return err
	}
	if !d.removeVolume(ctx, server, volume) {
		return errors.New("the copy the last try left is still being removed from the server. Try again in a few minutes")
	}
	_, err := d.Pool.Exec(ctx, `delete from volume_removals where server_id = $1 and volume = $2`, server, volume)
	return err
}

// cleanCopies discards copies left ready or failed for over 24 hours.
func (d *Deps) cleanCopies(ctx context.Context, now time.Time) error {
	rows, err := d.Pool.Query(ctx, `select id, workspace_id, service_id from restores where state in ('ready', 'failed') and created_at < $1
		and detail->>'move' is null`, now.Add(-copyTTL))
	if err != nil {
		return err
	}
	type old struct{ id, ws, svc uuid.UUID }
	var list []old
	for rows.Next() {
		var o old
		if err := rows.Scan(&o.id, &o.ws, &o.svc); err != nil {
			rows.Close()
			return err
		}
		list = append(list, o)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, o := range list {
		ok, err := claim(ctx, d.Pool, o.id, RestoreDiscarded, now, RestoreReady, RestoreFailed)
		if err != nil {
			return err
		}
		if !ok {
			continue // applied, or switched, meanwhile
		}
		ws := o.ws
		_ = activity.Insert(ctx, d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Backups", Action: "backup.restore.discard",
			TargetKind: "service", TargetID: o.svc.String(), Summary: "Removed a test copy nobody used for 24 hours"})
		id := o.id
		d.goRestore(func(ctx context.Context) { d.discard(ctx, id) })
	}
	return nil
}

// startRestore checks a restore, makes its copies (hidden services) and
// records it as preparing. The caller starts the preparing.
func (d *Deps) startRestore(ctx context.Context, tx pgx.Tx, c actions.Call, in *restoreInput) (uuid.UUID, string, error) {
	name, kind, err := serviceOf(ctx, tx, c, in.ServiceID)
	if err != nil {
		return uuid.Nil, "", err
	}
	if err := moves.Refuse(ctx, tx, "Restores wait until the move ends.", in.ServiceID); err != nil {
		return uuid.Nil, "", err
	}
	if err := refuseConverting(ctx, tx, in.ServiceID); err != nil {
		return uuid.Nil, "", err
	}
	switch in.Point {
	case "":
		in.Point = PointBackup
	case PointBackup, PointSecond, PointMoment:
	default:
		return uuid.Nil, "", actions.Invalid("Choose a nightly backup, a second or a named moment to restore from.")
	}
	if in.Point == PointMoment {
		if in.Moment == nil {
			return uuid.Nil, "", actions.Invalid("Choose the moment to go back to.")
		}
		mo, err := d.restoreMoment(ctx, tx, c.WorkspaceID, *in.Moment)
		if err != nil {
			return uuid.Nil, "", err
		}
		in.moment, in.At = &mo, mo.At
	}
	if in.pitr() && in.At.IsZero() {
		return uuid.Nil, "", actions.Invalid("Choose the second to go back to.")
	}
	if in.pitr() && in.StorageID == uuid.Nil {
		// Files and Redis come from the nightly backups in the policy's
		// first storage, where its changes go too.
		st, ok, err := primaryStorage(ctx, tx, c.WorkspaceID, in.ServiceID)
		if err != nil {
			return uuid.Nil, "", err
		}
		if !ok {
			return uuid.Nil, "", actions.Invalid(name + " is on no backup policy, so it cannot go back to any second.")
		}
		in.StorageID = st
	}
	if _, err := GetStorage(ctx, tx, c.WorkspaceID, in.StorageID); err != nil {
		return uuid.Nil, "", err
	}
	can := partsOfKind(kind)
	for _, p := range in.Parts {
		if !slices.Contains(can, p) {
			return uuid.Nil, "", actions.Invalid(fmt.Sprintf("%s has no %s to restore.", name, p))
		}
	}
	if len(in.Parts) == 0 {
		return uuid.Nil, "", actions.Invalid("Choose what to restore.")
	}
	suffix := randomWord(6, "abcdefghijklmnopqrstuvwxyz")
	main, err := d.newMember(ctx, tx, c, in.ServiceID, in.Parts, in, suffix)
	if err != nil {
		return uuid.Nil, "", err
	}
	members := []member{main}
	if kind == "app" {
		linked, err := linkedDatabases(ctx, tx, in.ServiceID)
		if err != nil {
			return uuid.Nil, "", err
		}
		chosen := linked
		if in.WithDatabases != nil {
			chosen = nil
			for _, id := range *in.WithDatabases {
				if !slices.Contains(linked, id) {
					return uuid.Nil, "", actions.Invalid("Only databases linked to " + name + " can be restored with it.")
				}
				chosen = append(chosen, id)
			}
		}
		for _, dbID := range chosen {
			m, err := d.newMember(ctx, tx, c, dbID, []string{PartDatabase}, in, suffix)
			if err != nil {
				return uuid.Nil, "", err
			}
			members = append(members, m)
		}
	}
	if in.moment != nil && !slices.ContainsFunc(members, func(m member) bool { return m.Live == in.moment.ServiceID }) {
		return uuid.Nil, "", actions.Invalid("That moment is of a database this restore does not include.")
	}
	if in.pitr() && !slices.ContainsFunc(members, func(m member) bool { return m.PITR != nil }) {
		return uuid.Nil, "", actions.Invalid(name + " has no PostgreSQL database that keeps every change, so it cannot go back to a second.")
	}
	var server uuid.UUID
	if err := tx.QueryRow(ctx, `select e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1`, in.ServiceID).Scan(&server); err != nil {
		return uuid.Nil, "", err
	}
	// The copies: hidden services that start as the live ones are.
	copies := map[string]string{}
	for _, m := range members {
		if _, err := tx.Exec(ctx, `insert into services (id, workspace_id, environment_id, kind, name, image, tag, settings, restore_of)
				select $1, workspace_id, environment_id, kind, $2, image, tag, settings, id from services where id = $3`,
			m.Copy, m.Name+"-restore-"+suffix, m.Live); err != nil {
			return uuid.Nil, "", err
		}
		copies[m.Live.String()] = m.Copy.String()
	}
	password := randomWord(20, passwordChars)
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return uuid.Nil, "", err
	}
	id := uuid.Must(uuid.NewV7())
	rd := restoreDetail{Suffix: suffix, Server: server, Members: members, Point: in.Point}
	if in.moment != nil {
		rd.Moment = in.moment.Name
	}
	detail, _ := json.Marshal(rd)
	copiesJSON, _ := json.Marshal(copies)
	if _, err := tx.Exec(ctx, `insert into restores (id, workspace_id, service_id, storage_id, point_at, parts, state, copies, detail,
				username, password_hash, created_at, updated_at)
			values ($1, $2, $3, $4, $5, $6, 'preparing', $7, $8, $9, $10, $11, $11)`,
		id, c.WorkspaceID, in.ServiceID, in.StorageID, in.At, in.Parts, copiesJSON, detail, restoreUser, string(hash), d.now()); err != nil {
		return uuid.Nil, "", err
	}
	return id, password, nil
}

// ref names the member's copy for a helper job, with the live database's
// user and database (the copy runs with the same settings).
func (m member) ref() *proto.DBRef {
	return databases.Ref(m.Copy.String(), databases.Settings{Engine: m.Engine, User: m.User, DBName: m.DBName, Databases: m.Also})
}

// liveRef is the live database a copy is restored beside: the helper reads
// the roles the dump names from it, with their passwords, so the app logs in
// as before once the copy is applied (#808). nil when there is none.
func (m member) liveRef() *proto.DBRef {
	if m.Live == uuid.Nil {
		return nil
	}
	return databases.Ref(m.Live.String(), databases.Settings{Engine: m.Engine, User: m.User, DBName: m.DBName, Databases: m.Also})
}

// databaseSettings reads a database service's own settings, which sit
// under "database" in its service settings.
func databaseSettings(ctx context.Context, q db.Querier, id uuid.UUID) (databases.Settings, error) {
	var ds databases.Settings
	var raw []byte
	if err := q.QueryRow(ctx, `select coalesce(settings->'database', '{}') from services where id = $1`, id).Scan(&raw); err != nil {
		return ds, err
	}
	return ds, json.Unmarshal(raw, &ds)
}
