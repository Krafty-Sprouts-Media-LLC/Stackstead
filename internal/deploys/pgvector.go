// pgvector on a database that runs without it (#1453): a tick on the
// database for owners and admins, never a line an app writes. The database
// is deployed on pgvector's image (built on the official one, on the Debian
// release it runs on now) with its live settings as they are: staged
// changes wait, a snapshot is taken first, and if the new image does not
// start, the deploy fails and the server runs the image it ran, on the same
// data. Once it runs, the helper makes the extension in the app's database
// as its main user (agent/dbvector.go).
package deploys

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/activity"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/tenancy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// aboutTimeout bounds reading a database's version().
const aboutTimeout = 20 * time.Second

// registerPGVectorAction adds database.pgvector.on.
func (e *Engine) registerPGVectorAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.pgvector.on", Risk: actions.RiskHigh, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct{ DatabaseID uuid.UUID }
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, d, err := databases.PGVectorCheck(ctx, tx, c, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			if s.LiveSettings == nil || s.LiveTag == "" {
				if err := databases.PGVectorBeforeStart(ctx, tx, c, s, d); err != nil {
					return actions.Result{}, err
				}
				return actions.Result{
					Output:   map[string]any{"ok": true},
					Activity: activityEntry("Turned on pgvector in "+s.Name+". It runs with it from its first start.", "service", s.ID),
				}, nil
			}
			var live databases.Settings
			if err := json.Unmarshal(s.LiveSettings.Database, &live); err != nil {
				return actions.Result{}, err
			}
			var server uuid.UUID
			if err := tx.QueryRow(ctx, `select server_id from environments where id = $1`, s.EnvironmentID).Scan(&server); err != nil {
				return actions.Result{}, err
			}
			if e.d.PGVector == nil || !e.d.PGVector(server) {
				return actions.Result{}, actions.Invalid("Update this server's helper first: it is older than pgvector here, or it is not connected.")
			}
			// The Debian release it runs on now, read from the database
			// itself: pgvector's image on the same one sorts text the same.
			jctx, cancel := context.WithTimeout(ctx, aboutTimeout)
			res, err := e.RunJob(jctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobDBQuery, Timeout: aboutTimeout,
				Service: proto.DesiredService{ID: s.ID.String()},
				DBQuery: &proto.DBQueryJob{Database: *databases.Ref(s.ID.String(), live), Mode: proto.DBQueryAbout}}, nil)
			cancel()
			switch {
			case err != nil:
				return actions.Result{}, actions.Invalid("Could not reach " + s.Name + "'s server, so pgvector was not turned on. Try again when it is connected.")
			case !res.OK:
				return actions.Result{}, actions.Invalid(res.Message)
			case res.DBQuery == nil || res.DBQuery.Version == "":
				return actions.Result{}, actions.Invalid("Update this server's helper first: it is older than pgvector here.")
			}
			base, err := databases.BaseOf(res.DBQuery.Version)
			if err != nil {
				return actions.Result{}, err
			}
			// A newer version found for the official image names its digest,
			// not pgvector's: forgotten, until the daily check looks again.
			if _, err := tx.Exec(ctx, `update database_versions set newest = '', newest_ref = '' where service_id = $1`, s.ID); err != nil {
				return actions.Result{}, err
			}
			on, image, tag := databases.WithPGVector(live, base)
			st := *s.LiveSettings
			st.Database, _ = json.Marshal(on)
			dep, err := e.Create(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: &s.ID, Trigger: TriggerDashboard, Actor: c.Actor,
				rollback: map[uuid.UUID]ServiceSnapshot{s.ID: {Image: image, Tag: tag, Settings: st}}, setImage: true, snapshotSelf: true,
				label: "Turned on pgvector"})
			if err != nil {
				return actions.Result{}, err
			}
			ws, actor := c.WorkspaceID, c.Actor
			return actions.Result{
				Output: map[string]any{"deploymentId": dep},
				Activity: activityEntry("Started turning on pgvector in "+s.Name+". It restarts once on pgvector's image of PostgreSQL "+live.Version+"; its data stays as it is.",
					"service", s.ID),
				AfterCommit: func() {
					e.Start(dep)
					go e.sayPGVectorEnded(ws, actor, s, dep)
				},
			}, nil
		},
	})
}

// sayPGVectorEnded waits for the deploy and says in Activity how it ended.
func (e *Engine) sayPGVectorEnded(ws uuid.UUID, actor actions.Actor, s services.Service, dep uuid.UUID) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Hour)
	defer cancel()
	d, err := e.Wait(ctx, dep)
	if err != nil {
		return
	}
	var summary string
	switch d.Status {
	case StatusSucceeded:
		summary = "Turned on pgvector in " + s.Name + ". Its app can use the vector type now."
	case StatusFailed:
		why := strings.TrimSuffix(strings.TrimSpace(d.Reason), ".")
		if why == "" {
			why = "it did not start"
		}
		summary = "pgvector was not turned on in " + s.Name + " (" + why + "), so it runs as it did, on the same data. Nothing was lost."
	default:
		summary = "pgvector was not turned on in " + s.Name + ": it was stopped before it changed anything."
	}
	_ = activity.Insert(context.Background(), e.d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: string(actor.Kind), ActorID: personBehind(actor),
		ActorLabel: actor.Label, Action: "database.pgvector.on", TargetKind: "service", TargetID: s.ID.String(), Summary: summary})
}
