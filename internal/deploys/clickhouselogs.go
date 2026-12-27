package deploys

// Turning a running ClickHouse's own heavy logs off (#2509): its settings
// file is changed and it is deployed again, after a backup, on the newest
// build of its long-term line, which restarts it once. What those logs wrote
// is deleted afterwards only when the person said so. New databases start
// with them off (databases.clickHouseConfig).

import (
	"context"
	"fmt"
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

// ClickHouseLogs is what a ClickHouse's heavy logs are doing.
type ClickHouseLogs struct {
	Off bool `json:"off"`
	// Bytes is what their tables take on the disk; nil when it could not be
	// read, and Why says why.
	Bytes *int64 `json:"bytes"`
	Why   string `json:"why,omitempty"`
}

// ClickHouseLogsOf looks at a ClickHouse part's heavy logs.
func (e *Engine) ClickHouseLogsOf(ctx context.Context, s services.Service) (ClickHouseLogs, error) {
	conf, err := databases.ClickHouseOf(ctx, e.d.Pool, e.d.Box, s)
	if err != nil {
		return ClickHouseLogs{}, err
	}
	out := ClickHouseLogs{Off: databases.ClickHouseLogsOff(conf)}
	if s.LiveSettings == nil {
		return out, nil
	}
	r, err := e.clickHouseLogs(ctx, s, false)
	if err != nil {
		out.Why = err.Error()
		return out, nil
	}
	out.Bytes = &r.Bytes
	return out, nil
}

// clickHouseLogs asks the part's server to measure or delete the tables.
func (e *Engine) clickHouseLogs(ctx context.Context, s services.Service, drop bool) (proto.ClickHouseLogsResult, error) {
	var server uuid.UUID
	if err := e.d.Pool.QueryRow(ctx, `select server_id from environments where workspace_id = $1 and id = $2`, s.WorkspaceID, s.EnvironmentID).Scan(&server); err != nil {
		return proto.ClickHouseLogsResult{}, err
	}
	timeout := 30 * time.Second
	if drop {
		timeout = 5 * time.Minute
	}
	res, err := e.job(ctx, server, proto.Job{ID: uuid.NewString(), Kind: proto.JobClickHouseLogs, Timeout: timeout,
		ClickHouseLogs: &proto.ClickHouseLogsJob{ServiceID: s.ID.String(), Drop: drop}})
	switch {
	case err != nil:
		return proto.ClickHouseLogsResult{}, actions.Invalid("The server running " + s.Name + " did not answer. Try again when it is back.")
	case !res.OK || res.ClickHouseLogs == nil:
		return proto.ClickHouseLogsResult{}, actions.Invalid(res.Message)
	}
	return *res.ClickHouseLogs, nil
}

// registerClickHouseLogsAction adds database.clickhouse.logs_off.
func (e *Engine) registerClickHouseLogsAction(reg *actions.Registry) {
	reg.Register(actions.Definition{
		Name: "database.clickhouse.logs_off", Risk: actions.RiskMedium, MinRole: tenancy.RoleAdmin,
		Run: func(ctx context.Context, tx pgx.Tx, c actions.Call) (actions.Result, error) {
			var in struct {
				DatabaseID uuid.UUID
				// DeleteOld deletes what the logs wrote, once they are off.
				DeleteOld bool
			}
			if err := c.Decode(&in); err != nil {
				return actions.Result{}, err
			}
			s, err := services.Get(ctx, tx, c.Actor, c.WorkspaceID, in.DatabaseID)
			if err != nil {
				return actions.Result{}, err
			}
			conf, err := databases.ClickHouseOf(ctx, tx, e.d.Box, s)
			if err != nil {
				return actions.Result{}, err
			}
			if s.LiveSettings == nil {
				return actions.Result{}, actions.Invalid(s.Name + " has not been deployed yet. It starts with these logs off.")
			}
			if Stopped(s) {
				return actions.Result{}, actions.Invalid(s.Name + " is stopped. Start it, then turn its logs off.")
			}
			if databases.ClickHouseLogsOff(conf) {
				if !in.DeleteOld {
					return actions.Result{}, actions.Invalid("Those logs are off already.")
				}
				return actions.Result{Output: map[string]any{"ok": true},
					Activity:    activityEntry("Started deleting "+s.Name+"'s old logs about itself. Its apps' data is not touched.", "service", s.ID),
					AfterCommit: func() { go e.deleteClickHouseLogs(c.WorkspaceID, c.Actor, s) }}, nil
			}
			if err := databases.TurnClickHouseLogsOff(ctx, tx, e.d.Box, s, conf); err != nil {
				return actions.Result{}, err
			}
			dep, err := e.Create(ctx, tx, Request{WorkspaceID: c.WorkspaceID, ServiceID: &s.ID, Tag: s.LiveTag, Trigger: TriggerDashboard, Actor: c.Actor,
				IncludeStaged: true, keepTag: true, snapshotSelf: true, label: "Turned its heavy logs off"})
			if err != nil {
				return actions.Result{}, err
			}
			return actions.Result{
				Output: map[string]any{"deploymentId": dep},
				Activity: activityEntry("Turning "+s.Name+"'s heavy logs about itself off. It is backed up, then restarts once on the newest build of its version; its apps' data stays.",
					"service", s.ID),
				AfterCommit: func() {
					e.Start(dep)
					if in.DeleteOld {
						go func() {
							wctx, cancel := context.WithTimeout(context.Background(), 6*time.Hour)
							defer cancel()
							// Only once it runs with them off: a running log makes its table again.
							if d, err := e.Wait(wctx, dep); err == nil && d.Status == StatusSucceeded {
								e.deleteClickHouseLogs(c.WorkspaceID, c.Actor, s)
							}
						}()
					}
				},
			}, nil
		},
	})
}

// deleteClickHouseLogs deletes what the logs wrote, and says how it went.
func (e *Engine) deleteClickHouseLogs(ws uuid.UUID, actor actions.Actor, s services.Service) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
	defer cancel()
	words := ""
	if r, err := e.clickHouseLogs(ctx, s, true); err != nil {
		words = "Could not delete " + s.Name + "'s old logs about itself: " + err.Error() + " They are off; delete them later in its Settings."
	} else {
		words = fmt.Sprintf("Deleted %s of %s's old logs about itself.", sizeWords(r.Bytes), s.Name)
	}
	_ = activity.Insert(context.WithoutCancel(ctx), e.d.Pool, activity.Entry{WorkspaceID: &ws, ActorKind: string(actor.Kind), ActorID: personBehind(actor),
		ActorLabel: actor.Label, Action: "database.clickhouse.logs_off", TargetKind: "service", TargetID: s.ID.String(), Summary: words})
}
