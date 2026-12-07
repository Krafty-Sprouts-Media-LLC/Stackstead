package databases

// A major version, tried on a copy first (Phase 9 database tools, task 10,
// design 5.5). An owner asks for a new major version; the newest backup is
// restored into two hidden copies, one on the version the database runs and
// one on the new version (dump and restore, the path the real upgrade takes),
// and the two are compared: every table's rows, its columns and indexes, a
// fingerprint of its contents, every sequence, the views. A difference fails
// the try and names it. Nothing live is read or changed, and both copies are
// removed after. The copies are made by the backups package (it restores
// backups), through Rehearser.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/moves"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Upgrade run kinds and states.
const (
	RunRehearsal = "rehearsal"
	RunUpgrade   = "upgrade"

	RunRunning = "running"
	RunPassed  = "passed"
	RunFailed  = "failed"
	RunSkipped = "skipped"
)

// Target is the version a database moves to: its image and data folder.
// Engine is set for MariaDB (#96); empty is PostgreSQL.
type Target struct {
	Version  string `json:"version"`
	Image    string `json:"image"` // with its tag, as a container runs it
	DataPath string `json:"dataPath"`
	Engine   string `json:"engine,omitempty"`
}

// TargetFor is d on another version, with the same extensions.
func TargetFor(d Settings, version string) Target {
	if MySQLLike(d.Engine) {
		return Target{Version: version, Image: d.Engine + ":" + version, DataPath: "/var/lib/mysql", Engine: d.Engine}
	}
	d.Version = version
	image, tag, path := postgresImage(d)
	return Target{Version: version, Image: image + ":" + tag, DataPath: path}
}

// Word is how the target's engine is named to people: "PostgreSQL",
// "MariaDB".
func (t Target) Word() string { return engineWord(t.Engine) }

func engineWord(engine string) string {
	if engine == "" {
		return "PostgreSQL"
	}
	return EngineName(engine)
}

// Rehearsal is how a try on a copy went. Differences name tables and counts,
// never a row.
type Rehearsal struct {
	State        string   `json:"state"`
	RowsMatch    bool     `json:"rowsMatch"`
	QueriesMatch bool     `json:"queriesMatch"`
	Tables       int      `json:"tables"`
	TookMs       int64    `json:"took"` // the restore into the new version
	Differences  []string `json:"differences"`
	Reason       string   `json:"reason"`
}

// Rehearser restores a database's newest backup into an old-version and a
// new-version copy, compares them (CompareChecks) and removes them.
type Rehearser interface {
	RehearseUpgrade(ctx context.Context, ws, id uuid.UUID, to Target) Rehearsal
}

// UpgradeRun is one try (or, from task 11, one real upgrade) as people see it.
type UpgradeRun struct {
	ID           uuid.UUID  `json:"id"`
	Kind         string     `json:"kind"`
	From         string     `json:"from"`
	To           string     `json:"to"`
	State        string     `json:"state"`
	RowsMatch    bool       `json:"rowsMatch"`
	QueriesMatch bool       `json:"queriesMatch"`
	Tables       int        `json:"tables"`
	TookMs       int64      `json:"took"`
	Differences  []string   `json:"differences"`
	Reason       string     `json:"reason"`
	StartedBy    string     `json:"startedBy"`
	StartedAt    time.Time  `json:"startedAt"`
	EndedAt      *time.Time `json:"endedAt"`
	// An upgrade's: until when the old data is kept, whether Go back is
	// open now, when it went back, and what else holds the data from before.
	KeptUntil  *time.Time `json:"keptUntil"`
	WentBackAt *time.Time `json:"wentBackAt"`
	CanGoBack  bool       `json:"canGoBack"`
	Safety     string     `json:"safety,omitempty"`
}

const upgradeRunCols = `id, kind, from_version, to_version, state, rows_match, queries_match, tables, took_ms, differences, reason, started_by, started_at, ended_at,
	kept_until, went_back_at, kind = 'upgrade' and state = 'passed' and went_back_at is null and cleaned_at is null and kept_until > now(),
	coalesce(detail->>'safety', '')`

func scanUpgradeRun(r pgx.Row) (UpgradeRun, error) {
	var u UpgradeRun
	var diffs []byte
	err := r.Scan(&u.ID, &u.Kind, &u.From, &u.To, &u.State, &u.RowsMatch, &u.QueriesMatch, &u.Tables, &u.TookMs, &diffs, &u.Reason,
		&u.StartedBy, &u.StartedAt, &u.EndedAt, &u.KeptUntil, &u.WentBackAt, &u.CanGoBack, &u.Safety)
	if err == nil {
		_ = json.Unmarshal(diffs, &u.Differences)
	}
	if u.Differences == nil {
		u.Differences = []string{}
	}
	return u, err
}

// LatestUpgrade is a database's latest try or upgrade, or nil.
func LatestUpgrade(ctx context.Context, q db.Querier, ws, id uuid.UUID) (*UpgradeRun, error) {
	u, err := scanUpgradeRun(q.QueryRow(ctx, `select `+upgradeRunCols+` from database_upgrade_runs
		where workspace_id = $1 and database_id = $2 order by started_at desc, id desc limit 1`, ws, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &u, nil
}

// RehearsalStart is a try the action recorded, for Upgrades.Rehearse to run
// once it is saved.
type RehearsalStart struct {
	RunID      uuid.UUID
	DatabaseID uuid.UUID
	Name       string
	From       string
	To         Target
	Call       actions.Call
}

// movableTo says why s, running d, cannot move to version, or nil.
// PostgreSQL moves between major versions; MariaDB up to a newer line (#96,
// decision 0020 section 5); MySQL runs one line, so it has none to move to.
func movableTo(s services.Service, d Settings, version string) error {
	switch d.Engine {
	case Postgres:
		if !slices.Contains(postgresVersions, version) {
			return actions.Invalid("PostgreSQL " + version + " is not offered. Choose " + strings.Join(postgresVersions, ", ") + ".")
		}
		if version == d.Version {
			return actions.Invalid(s.Name + " already runs version " + d.Version + ". Deploying it again gets the newest patch of that version.")
		}
		if versionNumber(version) < versionNumber(d.Version) {
			return actions.Invalid("PostgreSQL cannot move back to an older major version. " + s.Name + " runs " + d.Version + ".")
		}
		return nil
	case MariaDB:
		if !slices.Contains(proto.MariaDBVersions, version) {
			return actions.Invalid("MariaDB " + version + " is not offered. Choose " + strings.Join(proto.MariaDBVersions, ", ") + ".")
		}
		if version == d.Version {
			return actions.Invalid(s.Name + " already runs MariaDB " + d.Version + ". Its patches come as updates on its panel.")
		}
		if !NewerVersion(version, d.Version) {
			return actions.Invalid("MariaDB cannot move back to an older line: it does not read data files a newer version wrote. " + s.Name + " runs " + d.Version + ".")
		}
		return nil
	case MySQL:
		return actions.Invalid(s.Name + " runs MySQL " + d.Version + ", the one MySQL line Stackstead offers, so it has no newer line to move to.")
	}
	return actions.Invalid(s.Name + " runs " + EngineName(d.Engine) + "; only PostgreSQL and MariaDB have versions to move between.")
}

func versionNumber(v string) int {
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0
	}
	return n
}

// startRehearsal checks a major version move of s to version and records a
// try as running. Both database.upgrade (a new major version) and
// database.upgrade.rehearse come here.
func startRehearsal(ctx context.Context, tx pgx.Tx, c actions.Call, s services.Service, d Settings, version string) (actions.Result, error) {
	if err := moves.Refuse(ctx, tx, "Upgrades wait until the move ends.", s.ID); err != nil {
		return actions.Result{}, err
	}
	if err := movableTo(s, d, version); err != nil {
		return actions.Result{}, err
	}
	if s.LiveSettings == nil {
		return actions.Result{}, actions.Invalid(s.Name + " has not started yet, so it has nothing to move. Change its version in its settings instead.")
	}
	// A try left running by a control server that stopped never finishes.
	if _, err := tx.Exec(ctx, `update database_upgrade_runs set state = 'failed', reason = 'Stopped before it finished.', ended_at = now()
		where database_id = $1 and state = 'running' and started_at < now() - interval '6 hours'`, s.ID); err != nil {
		return actions.Result{}, err
	}
	id := uuid.Must(uuid.NewV7())
	if _, err := tx.Exec(ctx, `insert into database_upgrade_runs (id, workspace_id, database_id, kind, from_version, to_version, state, started_by)
		values ($1, $2, $3, 'rehearsal', $4, $5, 'running', $6)`, id, c.WorkspaceID, s.ID, d.Version, version, c.Actor.Label); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return actions.Result{}, actions.Invalid(s.Name + " is already being tried on a copy or upgraded. Wait for it to finish.")
		}
		return actions.Result{}, err
	}
	st := RehearsalStart{RunID: id, DatabaseID: s.ID, Name: s.Name, From: d.Version, To: TargetFor(d, version), Call: c}
	return actions.Result{
		Output: st,
		Activity: activity.Entry{TargetKind: "service", TargetID: s.ID.String(),
			Summary: fmt.Sprintf("Trying %s %s on a copy of %s: its newest backup restored on %s and on %s, then compared. Nothing live changes.",
				engineWord(st.To.Engine), version, s.Name, d.Version, version)},
	}, nil
}

func registerUpgradeActions(reg *actions.Registry) {
	registerUpgradeRunActions(reg)
	reg.Register(actions.Definition{
		Name: "database.upgrade.rehearse", Risk: actions.RiskMedium, MinRole: tenancy.RoleOwner,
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
			return startRehearsal(ctx, tx, c, s, d, in.Version)
		},
	})
}

// Upgrades runs tries, upgrades and going back in the background, records
// how they went, and removes what upgrades kept once 7 days have passed.
type Upgrades struct {
	Pool     db.Querier
	Rehearse Rehearser
	Upgrade  Upgrader
	Users    UserMaker
	Logf     func(string, ...any)
}

func (u *Upgrades) logf(format string, args ...any) {
	if u.Logf != nil {
		u.Logf(format, args...)
	}
}

// CleanLeftovers ends tries and upgrades a stopped control server left
// running. An upgrade it left is undone: the database goes back to its old
// volume, which the move never wrote to, and its parts start again.
func (u *Upgrades) CleanLeftovers(ctx context.Context) {
	if _, err := u.Pool.Exec(ctx, `update database_upgrade_runs set state = 'failed', reason = 'Stopped before it finished: the control server restarted. Try again.', ended_at = now()
		where state = 'running' and kind = 'rehearsal'`); err != nil {
		u.logf("database upgrades: could not end leftover tries: %v", err)
	}
	rows, err := u.Pool.Query(ctx, `select r.id, r.workspace_id, r.database_id, r.detail, s.name from database_upgrade_runs r
		join services s on s.id = r.database_id where r.state = 'running' and r.kind = 'upgrade'`)
	if err != nil {
		u.logf("database upgrades: could not look for leftover upgrades: %v", err)
		return
	}
	type left struct {
		id, ws, db uuid.UUID
		d          UpgradeDetail
		name       string
	}
	var all []left
	for rows.Next() {
		var x left
		var raw []byte
		if err := rows.Scan(&x.id, &x.ws, &x.db, &raw, &x.name); err == nil {
			_ = json.Unmarshal(raw, &x.d)
			all = append(all, x)
		}
	}
	rows.Close()
	for _, x := range all {
		if x.d.Started {
			u.keepStarted(ctx, x.id, x.ws, x.db, x.name, x.d)
			continue
		}
		reason := "The control server restarted during the upgrade, so it was undone: " + x.name + " is on its old data and version."
		if x.d.OldImage != "" && u.Upgrade != nil && u.Users != nil {
			if err := u.Upgrade.GoBack(ctx, x.ws, x.db, x.d, u.Users); err != nil {
				reason = "The control server restarted during the upgrade, and putting " + x.name + " back failed: " + err.Error()
			} else if x.d.NewOnServer != "" {
				if err := u.Upgrade.RemoveVolume(ctx, x.ws, x.d.Server, x.d.NewOnServer); err != nil {
					u.logf("database upgrades: could not remove a leftover upgrade's volume: %v", err)
				}
			}
		}
		if _, err := u.Pool.Exec(ctx, `update database_upgrade_runs set state = 'failed', reason = $2, ended_at = now() where id = $1`, x.id, reason); err != nil {
			u.logf("database upgrades: could not end a leftover upgrade: %v", err)
		}
		ws := x.ws
		_ = activity.Insert(ctx, u.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.upgrade.run",
			TargetKind: "service", TargetID: x.db.String(), Summary: reason})
	}
}

// keepStarted ends an upgrade the control server's restart left after its
// parts started on the new version: they may have written there, so it is
// not undone. It stands, its parts are started, and Go back stays open for
// the owner, as after any upgrade (#1507 review).
func (u *Upgrades) keepStarted(ctx context.Context, run, ws, db uuid.UUID, name string, d UpgradeDetail) {
	why := "the control server restarted at its end, after the parts started on it"
	if u.Upgrade != nil {
		if err := u.Upgrade.StartParts(ctx, d.Server, d.Apps); err != nil {
			why += ", and starting them again failed: " + strings.TrimSuffix(err.Error(), ".")
		}
	}
	res := UpgradeResult{State: RunPassed, Step: 5, Detail: d, Warning: why}
	if _, err := u.Pool.Exec(ctx, `update database_upgrade_runs set state = 'passed', rows_match = true, queries_match = true,
		reason = $2, kept_until = $3, ended_at = now() where id = $1`, run, why+".", time.Now().Add(KeepOldFor)); err != nil {
		u.logf("database upgrades: could not end a leftover upgrade: %v", err)
	}
	var tables int
	_ = u.Pool.QueryRow(ctx, `select coalesce(tables, 0) from database_upgrade_runs where id = $1`, run).Scan(&tables)
	res.Tables = tables
	_ = activity.Insert(ctx, u.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: "system", ActorLabel: "Stackstead", Action: "database.upgrade.run",
		TargetKind: "service", TargetID: db.String(), Summary: UpgradeSummary(name, d.OldVersion, d.NewVersion, res)})
}

// RunRehearsal runs a recorded try to its end.
func (u *Upgrades) RunRehearsal(ctx context.Context, st RehearsalStart) {
	bg := context.WithoutCancel(ctx)
	var res Rehearsal
	if u.Rehearse == nil {
		res = Rehearsal{State: RunSkipped, Reason: "Trying a version on a copy is not available on this control server."}
	} else {
		res = u.Rehearse.RehearseUpgrade(bg, st.Call.WorkspaceID, st.DatabaseID, st.To)
	}
	if res.Differences == nil {
		res.Differences = []string{}
	}
	diffs, _ := json.Marshal(res.Differences)
	if _, err := u.Pool.Exec(bg, `update database_upgrade_runs set state = $2, rows_match = $3, queries_match = $4, tables = $5, took_ms = $6,
		differences = $7, reason = $8, ended_at = now() where id = $1`,
		st.RunID, res.State, res.RowsMatch, res.QueriesMatch, res.Tables, res.TookMs, diffs, res.Reason); err != nil {
		u.logf("database upgrades: could not record a try: %v", err)
	}
	entry := actions.Followup("database.upgrade.rehearse", st.Call, activity.Entry{TargetKind: "service", TargetID: st.DatabaseID.String(),
		Summary: RehearsalSummary(st.Name, st.To.Word()+" "+st.To.Version, res)})
	if err := activity.Insert(bg, u.Pool, entry); err != nil {
		u.logf("database upgrades: could not record a try: %v", err)
	}
}

// RehearsalSummary is how a try reads in Activity. version names the
// engine too: "PostgreSQL 18", "MariaDB 12.3".
func RehearsalSummary(name, version string, r Rehearsal) string {
	switch r.State {
	case RunPassed:
		s := fmt.Sprintf("%s tried on a copy of %s: the same rows in all %d tables and the same answers. The move took %s. Nothing live changed.",
			version, name, r.Tables, tookWords(r.TookMs))
		if r.Reason != "" { // the copy lost its tables' owners (#1268)
			s += " " + r.Reason
		}
		return s
	case RunFailed:
		if len(r.Differences) == 0 {
			return fmt.Sprintf("Trying %s on a copy of %s failed: %s. Nothing live changed.", version, name, strings.TrimSuffix(r.Reason, "."))
		}
		d, more := r.Differences, ""
		if len(d) > 10 {
			d, more = d[:10], fmt.Sprintf("; and %d more", len(r.Differences)-10)
		}
		s := fmt.Sprintf("%s tried on a copy of %s did not match: %s%s. Nothing live changed.", version, name, strings.Join(d, "; "), more)
		if r.Reason != "" { // what the copies said about the owners (#1290)
			s += " " + r.Reason
		}
		return s
	default:
		return fmt.Sprintf("Could not try %s on a copy of %s: %s Nothing live changed.", version, name, r.Reason)
	}
}

func tookWords(ms int64) string {
	d := time.Duration(ms) * time.Millisecond
	switch {
	case d < time.Minute:
		return "under a minute"
	case d < 90*time.Second:
		return "about a minute"
	case d < time.Hour:
		return fmt.Sprintf("about %d minutes", int(d.Round(time.Minute).Minutes()))
	default:
		return fmt.Sprintf("about %.1f hours", d.Hours())
	}
}

// CompareChecks compares a database before a move with after. Rows match
// when the same tables have the same rows; the answers match when their
// columns, indexes, contents, sequences and views do too.
func CompareChecks(before, after *proto.DBCheck) (rowsMatch, queriesMatch bool, diffs []string) {
	rowsMatch, queriesMatch = true, true
	afterT := map[string]proto.DBCheckTable{}
	for _, t := range after.Tables {
		afterT[t.Name] = t
	}
	for _, b := range before.Tables {
		a, ok := afterT[b.Name]
		delete(afterT, b.Name)
		if !ok {
			rowsMatch = false
			diffs = append(diffs, fmt.Sprintf("table %s is missing after the move (%d rows before)", b.Name, b.Rows))
			continue
		}
		if a.Rows != b.Rows {
			rowsMatch = false
			diffs = append(diffs, fmt.Sprintf("table %s has %d rows after the move, %d before", b.Name, a.Rows, b.Rows))
		} else if a.Hash != b.Hash {
			queriesMatch = false
			diffs = append(diffs, fmt.Sprintf("table %s has the same %d rows, but their contents differ", b.Name, b.Rows))
		}
		if a.Columns != b.Columns {
			queriesMatch = false
			diffs = append(diffs, fmt.Sprintf("table %s has other columns after the move", b.Name))
		}
		if a.Indexes != b.Indexes {
			queriesMatch = false
			diffs = append(diffs, fmt.Sprintf("table %s has %d indexes after the move, %d before", b.Name, a.Indexes, b.Indexes))
		}
	}
	extra := make([]string, 0, len(afterT))
	for n := range afterT {
		extra = append(extra, n)
	}
	slices.Sort(extra)
	for _, n := range extra {
		rowsMatch = false
		diffs = append(diffs, fmt.Sprintf("table %s is only there after the move", n))
	}
	afterS := map[string]*int64{}
	for _, s := range after.Sequences {
		afterS[s.Name] = s.Last
	}
	for _, b := range before.Sequences {
		a, ok := afterS[b.Name]
		delete(afterS, b.Name)
		switch {
		case !ok:
			queriesMatch = false
			diffs = append(diffs, "sequence "+b.Name+" is missing after the move")
		case seqWords(a) != seqWords(b.Last):
			queriesMatch = false
			diffs = append(diffs, fmt.Sprintf("sequence %s is at %s after the move, %s before", b.Name, seqWords(a), seqWords(b.Last)))
		}
	}
	extra = extra[:0]
	for n := range afterS {
		extra = append(extra, n)
	}
	slices.Sort(extra)
	for _, n := range extra {
		queriesMatch = false
		diffs = append(diffs, "sequence "+n+" is only there after the move")
	}
	if before.Views != after.Views {
		queriesMatch = false
		diffs = append(diffs, fmt.Sprintf("%d views after the move, %d before", after.Views, before.Views))
	}
	return rowsMatch, queriesMatch, diffs
}

func seqWords(v *int64) string {
	if v == nil {
		return "unused"
	}
	return strconv.FormatInt(*v, 10)
}
