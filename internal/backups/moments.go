package backups

// Named moments (Phase 9 point-in-time, task 4; design 5.4). Name this
// moment makes a restore point in the database, switches the WAL file it is
// in, and waits until the storage confirmed that file (up to 2 minutes); only
// then is the moment stored, so a moment never says it exists before it is
// safely sent. Stackstead names one before each deploy's release step. A
// moment stays reachable for 7 days, as long as a base backup before it is
// kept; it is shown as no longer reachable for a day after that, then gone.

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Moments' limits.
const (
	// MomentReachable is how long a moment can be gone back to.
	MomentReachable = PITRWindow
	// momentShownAfter is how long it is still listed, as no longer reachable.
	momentShownAfter = 24 * time.Hour
	// momentNameMax is how long a name may be.
	momentNameMax = 60
	// ReservedMomentPrefix starts the names Stackstead keeps for its own.
	ReservedMomentPrefix = "stackstead-"
)

// MomentWait is how long naming a moment waits for its WAL file to be
// confirmed sent; momentPoll is how often it looks. Variables for tests.
var (
	MomentWait = 2 * time.Minute
	momentPoll = time.Second
)

// Moment is a named moment of a database.
type Moment struct {
	ID             uuid.UUID `json:"id"`
	Name           string    `json:"name"`
	At             time.Time `json:"at"`
	By             string    `json:"by"`
	Automatic      bool      `json:"automatic"`
	ReachableUntil time.Time `json:"reachableUntil"`
	Reachable      bool      `json:"reachable"`
	GenerationID   uuid.UUID `json:"-"`
	LSN            string    `json:"-"`
}

// Moments are database svc's moments at now, newest first: those still
// reachable, and for a day those no longer.
func Moments(ctx context.Context, q db.Querier, ws, svc uuid.UUID, now time.Time) ([]Moment, error) {
	rows, err := q.Query(ctx, `select m.id, m.name, m.at, case when m.automatic then 'Stackstead' else m.by_label end, m.automatic,
			m.generation_id, m.lsn, g.removed_at is null
		from pitr_moments m join pitr_generations g on g.id = m.generation_id
		where m.workspace_id = $1 and m.service_id = $2 and m.at > $3
		order by m.at desc, m.id desc`, ws, svc, now.Add(-MomentReachable-momentShownAfter))
	if err != nil {
		return nil, err
	}
	list, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Moment, error) {
		var m Moment
		var kept bool
		err := r.Scan(&m.ID, &m.Name, &m.At, &m.By, &m.Automatic, &m.GenerationID, &m.LSN, &kept)
		m.ReachableUntil = m.At.Add(MomentReachable)
		m.Reachable = kept && now.Before(m.ReachableUntil)
		return m, err
	})
	if list == nil {
		list = []Moment{}
	}
	return list, err
}

// checkMomentName is a name a person may give, trimmed.
func checkMomentName(name string, automatic bool) (string, error) {
	name = strings.TrimSpace(name)
	switch {
	case name == "":
		return "", actions.Invalid("Give the moment a name.")
	case utf8.RuneCountInString(name) > momentNameMax:
		return "", actions.Invalid(fmt.Sprintf("A moment's name may be at most %d characters.", momentNameMax))
	case strings.ContainsFunc(name, unicode.IsControl):
		return "", actions.Invalid("A moment's name may not hold line breaks or tabs.")
	case !automatic && strings.HasPrefix(strings.ToLower(name), ReservedMomentPrefix):
		return "", actions.Invalid("Names that start with " + ReservedMomentPrefix + " are kept for Stackstead's own.")
	}
	return name, nil
}

// NameMoment names this moment of database svc: a restore point in it, then
// its WAL file switched and waited for until the storage confirmed it, up
// to MomentWait. Only then is the moment stored, through q. automatic is
// Stackstead's own (before a release step), whose name is made unique.
func (d *Deps) NameMoment(ctx context.Context, q db.Querier, actor actions.Actor, ws, svc uuid.UUID, name string, automatic bool) (Moment, error) {
	name, err := checkMomentName(name, automatic)
	if err != nil {
		return Moment{}, err
	}
	s, err := services.Get(ctx, q, actor, ws, svc)
	if err != nil {
		return Moment{}, err
	}
	_, set, ok := databases.Running(s)
	if s.Kind != services.KindDatabase || !ok || set.Engine != databases.Postgres {
		return Moment{}, actions.Invalid(s.Name + " is not a PostgreSQL database, so it has no moments to go back to.")
	}
	if !databases.ArchiveOn(s) {
		return Moment{}, actions.Invalid(s.Name + " does not keep every change. Turn on going back to any second first.")
	}
	if automatic {
		if name, err = uniqueMomentName(ctx, q, svc, name); err != nil {
			return Moment{}, err
		}
	} else {
		var taken bool
		if err := q.QueryRow(ctx, `select exists (select 1 from pitr_moments where service_id = $1 and lower(name) = lower($2))`, svc, name).Scan(&taken); err != nil {
			return Moment{}, err
		}
		if taken {
			return Moment{}, actions.Invalid(s.Name + " already has a moment named “" + name + "”. Choose another name.")
		}
	}
	g, err := scanGen(q.QueryRow(ctx, `select `+genCols+` from pitr_generations
		where workspace_id = $1 and service_id = $2 and ended_at is null and timeline = $3`, ws, svc, set.Timeline))
	if errors.Is(err, pgx.ErrNoRows) {
		return Moment{}, actions.Invalid(s.Name + " has nowhere to send its changes yet: a backup policy with a storage must cover it.")
	}
	if err != nil {
		return Moment{}, err
	}
	var based bool
	if err := q.QueryRow(ctx, `select exists (select 1 from pitr_base_backups where generation_id = $1 and status = 'succeeded')`, g.ID).Scan(&based); err != nil {
		return Moment{}, err
	}
	if !based {
		return Moment{}, actions.Invalid(s.Name + " cannot go back to any second until its first base backup, tonight. Name a moment after that.")
	}
	var server *uuid.UUID
	if err := q.QueryRow(ctx, `select e.server_id from services s join environments e on e.id = s.environment_id where s.id = $1`, svc).Scan(&server); err != nil {
		return Moment{}, err
	}
	if server == nil || d.Jobs == nil {
		return Moment{}, actions.Invalid(s.Name + " is on no server that is connected, so no moment was named.")
	}

	id := uuid.Must(uuid.NewV7())
	res, err := d.Jobs.RunJob(ctx, *server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBQuery, Timeout: time.Minute,
		DBQuery: &proto.DBQueryJob{Database: *databases.Ref(svc.String(), set), Mode: proto.DBQueryMoment, Point: ReservedMomentPrefix + id.String()}}, nil)
	switch {
	case err != nil:
		return Moment{}, actions.Invalid("Could not reach " + s.Name + "'s server, so no moment was named.")
	case !res.OK || res.DBQuery == nil || res.DBQuery.Moment == nil:
		msg := strings.TrimSpace(res.Message)
		if msg == "" {
			msg = "The database did not say where the moment is."
		}
		return Moment{}, actions.Invalid(msg)
	}
	pt := *res.DBQuery.Moment
	if err := d.waitSent(ctx, g.ID, pt.WALFile); err != nil {
		return Moment{}, err
	}

	m := Moment{ID: id, Name: name, At: pt.At.UTC(), Automatic: automatic, GenerationID: g.ID, LSN: pt.LSN,
		ReachableUntil: pt.At.UTC().Add(MomentReachable), Reachable: true, By: actor.Label}
	var by *uuid.UUID
	if !automatic && actor.UserID != uuid.Nil {
		u := actor.UserID
		by = &u
	}
	if automatic {
		m.By = "Stackstead"
	}
	if _, err := q.Exec(ctx, `insert into pitr_moments (id, workspace_id, service_id, generation_id, name, lsn, wal_file, at, by_user, by_label, automatic)
		values ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)`,
		m.ID, ws, svc, g.ID, m.Name, m.LSN, pt.WALFile, m.At, by, m.By, automatic); err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && pe.Code == "23505" {
			return Moment{}, actions.Invalid(s.Name + " already has a moment named “" + name + "”. Choose another name.")
		}
		return Moment{}, err
	}
	return m, nil
}

// uniqueMomentName is name, or name with " (2)", " (3)"... when taken.
func uniqueMomentName(ctx context.Context, q db.Querier, svc uuid.UUID, name string) (string, error) {
	try := name
	for i := 2; ; i++ {
		var taken bool
		if err := q.QueryRow(ctx, `select exists (select 1 from pitr_moments where service_id = $1 and lower(name) = lower($2))`, svc, try).Scan(&taken); err != nil {
			return "", err
		}
		if !taken {
			return try, nil
		}
		try = fmt.Sprintf("%s (%d)", name, i)
	}
}

// waitSent waits until generation gen's helper confirmed WAL file file (or
// one after it) sent, up to MomentWait.
func (d *Deps) waitSent(ctx context.Context, gen uuid.UUID, file string) error {
	deadline := time.Now().Add(MomentWait)
	t := time.NewTicker(momentPoll)
	defer t.Stop()
	for {
		var last, lastErr string
		var ended *time.Time
		if err := d.Pool.QueryRow(ctx, `select last_sent_file, last_error, ended_at from pitr_generations where id = $1`, gen).Scan(&last, &lastErr, &ended); err != nil {
			return err
		}
		if len(last) == len(file) && last >= file {
			return nil
		}
		if ended != nil {
			return actions.Invalid("Its changes started going to a new place while waiting, so the moment was not named. Try again.")
		}
		if time.Now().After(deadline) {
			msg := fmt.Sprintf("Its changes were not confirmed sent within %d minutes, so the moment was not named.", int(MomentWait/time.Minute))
			if MomentWait < time.Minute {
				msg = "Its changes were not confirmed sent in time, so the moment was not named."
			}
			if lastErr != "" {
				msg += " The last send failed: " + lastErr
			}
			return actions.Invalid(msg)
		}
		select {
		case <-ctx.Done():
			return context.Cause(ctx)
		case <-t.C:
		}
	}
}

// dropOldMoments removes moments no longer listed.
func (s *Scheduler) dropOldMoments(ctx context.Context, now time.Time) error {
	_, err := s.d.Pool.Exec(ctx, `delete from pitr_moments where at <= $1`, now.Add(-MomentReachable-momentShownAfter))
	return err
}

// momentNamedSummary is the Activity line for a named moment. The time is converted to UTC before
// it says "UTC": the database hands a time back in the control server's own zone (#1806).
func momentNamedSummary(moment, service string, at time.Time) string {
	return fmt.Sprintf("Named the moment “%s” of %s, at %s", moment, service, at.UTC().Format("2 Jan 15:04:05 UTC"))
}

// registerMomentActions adds database.moment.name.
func registerMomentActions(reg *actions.Registry, d *Deps) {
	reg.Register(actions.Definition{
		Name: "database.moment.name", Risk: actions.RiskLow, MinRole: tenancy.RoleDeveloper,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID `json:"databaseId"`
				Name       string    `json:"name"`
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			m, err := d.NameMoment(ctx, tx, c.Actor, c.WorkspaceID, in.DatabaseID, in.Name, false)
			if err != nil {
				return actions.Result{}, err
			}
			name, _, _ := serviceOf(ctx, tx, c, in.DatabaseID)
			return actions.Result{Output: m,
				Activity: activity.Entry{Summary: momentNamedSummary(m.Name, name, m.At),
					TargetKind: "service", TargetID: in.DatabaseID.String()}}, nil
		},
	})
}
