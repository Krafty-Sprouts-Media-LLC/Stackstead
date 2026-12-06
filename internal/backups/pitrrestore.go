package backups

// Restore to a second or a named moment (Phase 9 point-in-time, task 5;
// design 5.3). Two new kinds of point beside the nightly backup: a second
// ({point: "second", at}) or a named moment ({point: "moment", moment}). A
// PostgreSQL database that keeps every change is built by WAL-G in its
// copy's new volumes before the copies start: the newest base backup at or
// before the second, then its changes replayed up to it, and promoted. The
// second is checked against the window first, so PostgreSQL never quietly
// stops somewhere else. Files and Redis still come from the nightly backup
// before the second. A copy never archives (deploys.TestCopy).

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Restore point kinds.
const (
	PointBackup = "backup" // a nightly backup (the default)
	PointSecond = "second" // any second in the window
	PointMoment = "moment" // a named moment
)

// memberPITR is how a database member is built from its changes.
type memberPITR struct {
	Generation uuid.UUID `json:"generation"`
	Storage    uuid.UUID `json:"storage"`
	Prefix     string    `json:"prefix"`
	Base       string    `json:"base"`
	LastFile   string    `json:"lastFile"`         // the last WAL file replayed, fixed now
	At         time.Time `json:"at"`               // the second it goes back to
	Point      string    `json:"point,omitempty"`  // the moment's restore point, when it is one
	Moment     string    `json:"moment,omitempty"` // the moment's name, for the words
	// What the helper said after building it.
	ReachedEnd bool       `json:"reachedEnd,omitempty"`
	LastChange *time.Time `json:"lastChange,omitempty"`
	// Later is the places the database's changes went on to after a key
	// change, each written with a later key generation, oldest first
	// (#251). The base and the changes before the switch are in Prefix.
	Later []string `json:"later,omitempty"`
}

// Prefixes is every place the restore reads, oldest first.
func (p *memberPITR) Prefixes() []string { return append([]string{p.Prefix}, p.Later...) }

// restoreParts is each place with the workspace key of the generation it
// was written with, wrapped to server: one PITRPart per key generation.
func (d *Deps) restoreParts(ctx context.Context, ws, server uuid.UUID, prefixes []string) ([]proto.PITRPart, error) {
	parts := make([]proto.PITRPart, 0, len(prefixes))
	for _, prefix := range prefixes {
		w, err := d.WrappedFor(ctx, ws, server, proto.KeyGenOf(prefix))
		if err != nil {
			return nil, err
		}
		parts = append(parts, proto.PITRPart{Prefix: prefix, Wrapped: w})
	}
	return parts, nil
}

// dayAndTime is how a second outside the window is named ("Thu 19 Nov 02:00 UTC").
func dayAndTime(t time.Time) string { return t.UTC().Format("Mon 2 Jan 15:04 UTC") }

// secondOf is a second with its seconds ("14:02:11").
func secondOf(t time.Time) string { return t.UTC().Format("15:04:05") }

// pitrMoment is the named moment a restore goes back to, checked.
type pitrMoment struct {
	Moment
	ServiceID uuid.UUID
	WALFile   string // the WAL file its restore point is in
}

// restoreMoment reads the named moment a restore asked for.
func (d *Deps) restoreMoment(ctx context.Context, q db.Querier, ws, id uuid.UUID) (pitrMoment, error) {
	var m pitrMoment
	var removed bool
	err := q.QueryRow(ctx, `select m.id, m.name, m.at, m.automatic, m.generation_id, m.lsn, m.wal_file, m.service_id, g.removed_at is not null
		from pitr_moments m join pitr_generations g on g.id = m.generation_id where m.workspace_id = $1 and m.id = $2`, ws, id).
		Scan(&m.ID, &m.Name, &m.At, &m.Automatic, &m.GenerationID, &m.LSN, &m.WALFile, &m.ServiceID, &removed)
	if errors.Is(err, pgx.ErrNoRows) {
		return m, actions.Invalid("That moment is not there any more.")
	}
	if err != nil {
		return m, err
	}
	m.ReachableUntil = m.At.Add(MomentReachable)
	m.Reachable = !removed && d.now().Before(m.ReachableUntil)
	if !m.Reachable {
		return m, actions.Invalid(fmt.Sprintf("The moment “%s” can no longer be reached: going back keeps 7 days.", m.Name))
	}
	return m, nil
}

// pitrPoint checks that database svc can go back to second at, and says
// which generation and base backup it is built from. moment is set when
// this database is the one the named moment was made in.
func (d *Deps) pitrPoint(ctx context.Context, q db.Querier, ws, svc uuid.UUID, name string, at time.Time, moment *pitrMoment) (*memberPITR, error) {
	gens, err := Generations(ctx, q, ws, svc)
	if err != nil {
		return nil, err
	}
	if len(gens) == 0 {
		return nil, actions.Invalid(name + " does not keep every change, so it cannot go back to a second. Restore it from a nightly backup, or leave it out.")
	}
	w, err := WindowOf(ctx, q, ws, svc, d.now())
	if err != nil {
		return nil, err
	}
	if w.From == nil || w.To == nil {
		return nil, actions.Invalid(name + " cannot go back to any second until its first base backup, tonight.")
	}
	// The generation that was live at that second: the newest started at
	// or before it whose kept changes reach it. An ended generation's
	// changes count only up to its end, so a copy swapped out never stands
	// in for live.
	var found *GenerationWindow
	var before, after *time.Time
	for i := range w.Generations {
		g := w.Generations[i]
		if g.From == nil || g.To == nil {
			continue
		}
		to := *g.To
		// A key change's end is no end of its changes: they go on in the
		// next place (#251).
		if g.EndedAt != nil && g.EndedAt.Before(to) && g.EndReason != GenEndKey {
			to = *g.EndedAt
		}
		switch {
		case at.Before(*g.From):
			if after == nil || g.From.Before(*after) {
				f := *g.From
				after = &f
			}
		case at.After(to):
			if before == nil || to.After(*before) {
				before = &to
			}
		default:
			if found == nil {
				found = &g
			}
		}
	}
	switch {
	case found != nil:
	case at.Before(*w.From):
		return nil, actions.Invalid(fmt.Sprintf("That is before the oldest second you can reach (%s).", dayAndTime(*w.From)))
	case at.After(*w.To):
		return nil, actions.Invalid(fmt.Sprintf("That is after the newest second sent (%s).", wallClock(*w.To)))
	default:
		msg := "That second is in a gap in " + name + "'s changes, so it cannot be reached."
		if before != nil && after != nil {
			msg = fmt.Sprintf("That second is in a gap in %s's changes: they reach %s, then start again at %s.", name, dayAndTime(*before), dayAndTime(*after))
		}
		return nil, actions.Invalid(msg)
	}
	g, err := scanGen(q.QueryRow(ctx, `select `+genCols+` from pitr_generations where id = $1`, found.ID))
	if err != nil {
		return nil, err
	}
	// Past its own last send, a generation a key change ended goes on in
	// the places that followed it (#251): the base is its own, the changes
	// are read from each place with that place's key.
	later, last, err := keyChainTo(ctx, q, g, at)
	if err != nil {
		return nil, err
	}
	if moment != nil && moment.GenerationID != found.ID && moment.GenerationID != last.ID {
		return nil, actions.Invalid(fmt.Sprintf("The moment “%s” can no longer be reached: its changes were replaced.", moment.Name))
	}
	p := &memberPITR{Generation: g.ID, Storage: g.StorageID, Prefix: g.Prefix, At: at}
	for _, l := range later {
		p.Later = append(p.Later, l.Prefix)
	}
	if err := q.QueryRow(ctx, `select name from pitr_base_backups where generation_id = $1 and status = 'succeeded' and name <> ''
		and finished_at <= $2 order by finished_at desc limit 1`, g.ID, at).Scan(&p.Base); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, actions.Invalid(fmt.Sprintf("That is before the oldest second you can reach (%s).", dayAndTime(*w.From)))
		}
		return nil, err
	}
	if moment != nil {
		p.Point, p.Moment = "stackstead-"+moment.ID.String(), moment.Name
	}
	if p.LastFile, err = pitrLastFile(ctx, q, last.ID, at, moment); err != nil {
		return nil, err
	}
	return p, nil
}

// keyChainTo is what a restore of generation g to second at reads after
// g's own place: when a key change ended g before at was sent, the
// generations that followed it on its timeline, each started by a key
// change, up to the first whose sends reach at. last is the generation
// the restore's last change is in (g itself when later is empty).
func keyChainTo(ctx context.Context, q db.Querier, g Generation, at time.Time) (later []Generation, last Generation, err error) {
	last = g
	for last.EndReason == GenEndKey && last.EndedAt != nil {
		var sent *time.Time
		if err := q.QueryRow(ctx, `select last_sent_at from pitr_generations where id = $1`, last.ID).Scan(&sent); err != nil {
			return nil, last, err
		}
		if sent != nil && !sent.Before(at) {
			break
		}
		next, err := scanGen(q.QueryRow(ctx, `select `+genCols+` from pitr_generations where service_id = $1 and timeline = $2
			and start_reason = $3 and started_at >= $4 and id <> $5 order by started_at, id limit 1`,
			last.ServiceID, last.Timeline, GenStartKey, *last.EndedAt, last.ID))
		if errors.Is(err, pgx.ErrNoRows) {
			break
		}
		if err != nil {
			return nil, last, err
		}
		later = append(later, next)
		last = next
	}
	return later, last, nil
}

// pitrLastFile is the last WAL file a restore replays, fixed before it
// starts, so a copy never replays a change the window did not promise. For
// a named moment it is the file its restore point is in. For a second it is
// the generation's newest confirmed send, or, when a later base backup of
// the same generation began after the second, the file that one began in:
// everything up to that file reaches past the second already, so a copy
// that replays it all and finds nothing after the second is the same as at
// the second.
func pitrLastFile(ctx context.Context, q db.Querier, gen uuid.UUID, at time.Time, moment *pitrMoment) (string, error) {
	if moment != nil {
		if !proto.ValidWALSegment(moment.WALFile) {
			return "", fmt.Errorf("the moment “%s” does not say which change file it is in", moment.Name)
		}
		return moment.WALFile, nil
	}
	var sent string
	if err := q.QueryRow(ctx, `select last_sent_file from pitr_generations where id = $1`, gen).Scan(&sent); err != nil {
		return "", err
	}
	last := proto.WALSegmentOf(sent)
	if last == "" {
		return "", actions.Invalid("No change file was sent after its base backup yet, so it cannot go back to that second.")
	}
	var later string
	err := q.QueryRow(ctx, `select name from pitr_base_backups where generation_id = $1 and status = 'succeeded' and name <> ''
		and started_at > $2 order by started_at limit 1`, gen, at).Scan(&later)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return "", err
	}
	if len(later) >= len("base_")+24 {
		if s := later[len("base_") : len("base_")+24]; proto.ValidWALSegment(s) && s[:8] == last[:8] && s < last {
			last = s
		}
	}
	return last, nil
}

// pitrRestoreJob builds member m's database in its copy's new volumes, on
// the restore's server, and keeps what the helper said.
func (d *Deps) pitrRestoreJob(ctx context.Context, x Restore, m *member) error {
	p := m.PITR
	st, err := GetStorage(ctx, d.Pool, x.WorkspaceID, p.Storage)
	if err != nil {
		return err
	}
	secret, err := d.secretOf(st)
	if err != nil {
		return err
	}
	// Each place is read with the key generation it was written with (#251).
	parts, err := d.restoreParts(ctx, x.WorkspaceID, x.detail.Server, p.Prefixes())
	if err != nil {
		return err
	}
	wrapped := parts[0].Wrapped
	job := &proto.PITRJob{ServiceID: m.Live.String(), Prefix: p.Prefix, Base: p.Base, Into: m.Volumes, LastFile: p.LastFile, Parts: parts}
	if p.Point != "" {
		job.TargetName = p.Point
	} else {
		job.TargetTime = p.At
	}
	b := &proto.BackupJob{Repo: RepoFor(st, x.WorkspaceID, secret), Wrapped: wrapped, PITR: job,
		Database: databases.Ref(m.Live.String(), databases.Settings{Engine: m.Engine, User: m.User, DBName: m.DBName, Databases: m.Also})}
	jid := uuid.NewString()
	defer d.trackJob(x.ID, jid)()
	if err := ctx.Err(); err != nil {
		return err // stopped: never sent
	}
	res, err := d.Jobs.RunJob(ctx, x.detail.Server, proto.Job{ID: jid, Kind: proto.JobPITRRestore, Timeout: backupTimeout, Backup: b}, nil)
	if err != nil {
		return fmt.Errorf("could not reach the server: %w", err)
	}
	if !res.OK {
		return errors.New(res.Message)
	}
	if res.Backup != nil && res.Backup.Restored != nil {
		p.ReachedEnd = res.Backup.Restored.ReachedEnd
		if t := res.Backup.Restored.LastChange; !t.IsZero() {
			// A copy that holds a change after the second asked for is
			// not that second, whatever built it.
			if p.Point == "" && t.After(p.At) {
				return fmt.Errorf("the copy holds a change from %s UTC, after the second asked for, so it was not used", t.UTC().Format("15:04:05.000000"))
			}
			p.LastChange = &t
		}
	}
	return nil
}

// pitrCheck is the check of a database built from its changes: its tables'
// rows, and where it went back to.
func (d *Deps) pitrCheck(ctx context.Context, x Restore, m member) Check {
	c := Check{Name: m.Name + " restored without errors"}
	chk, err := d.checkDB(ctx, x.detail.Server, *m.ref())
	if err != nil {
		c.Detail = sentence(err)
		return c
	}
	tables := make([]proto.Count, 0, len(chk.Tables))
	for _, t := range chk.Tables {
		tables = append(tables, proto.Count{Name: t.Name, N: t.Rows})
	}
	c.OK, c.Detail = true, counts(tables)+" "+pitrWords(m.PITR)
	return c
}

// pitrWords says where a copy went back to (design 5.2: an idle tail is
// said plainly).
func pitrWords(p *memberPITR) string {
	at := secondOf(p.At) + " UTC"
	switch {
	case p.Moment != "":
		return fmt.Sprintf("As at the moment “%s” (%s).", p.Moment, at)
	case p.ReachedEnd && p.LastChange != nil:
		return fmt.Sprintf("Nothing changed after %s, so the copy is the same as at %s.", secondOf(*p.LastChange), at)
	case p.ReachedEnd:
		return "Nothing changed after its base backup, so the copy is the same as at " + at + "."
	}
	return "As at " + at + "."
}
