// What each service runs (#133). A deploy records the exact desired form it
// switched to, and every later push sends that record, so a running service
// changes only with a deploy: a shared variable that goes live with another
// service's deploy, a new address or a new database link waits for the
// service's own deploy, and shows as a change waiting for it.
package deploys

import (
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// KindWaiting is a value that changed since a service's last deploy without
// being staged for it (a shared variable another deploy made live, an
// automatic value such as its address). Its next deploy brings it in.
const KindWaiting = "waiting"

func runningAAD(id uuid.UUID) string { return "running-spec:" + id.String() }

// saveRunning records what s runs now. The registry login is left out: it
// is looked up again at every push, so a new token needs no deploy.
func (e *Engine) saveRunning(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID, ds proto.DesiredService) error {
	if e.d.Box == nil {
		return nil
	}
	ds.Auth = nil
	b, err := json.Marshal(ds)
	if err != nil {
		return err
	}
	sealed, err := e.d.Box.Seal(b, runningAAD(serviceID))
	if err != nil {
		return err
	}
	_, err = q.Exec(ctx, `update services set running_spec = $3 where workspace_id = $1 and id = $2`, wsID, serviceID, sealed)
	return err
}

// RunningOf is what one service runs, as its last deploy sent it, or nil
// when it has not been deployed since these records existed. Backups keep it
// as the service's settings part.
func RunningOf(ctx context.Context, q db.Querier, box *secrets.Box, serviceID uuid.UUID) (*proto.DesiredService, error) {
	var sealed []byte
	if err := q.QueryRow(ctx, `select running_spec from services where id = $1`, serviceID).Scan(&sealed); err != nil || sealed == nil {
		return nil, err
	}
	b, err := box.Open(sealed, runningAAD(serviceID))
	if err != nil {
		return nil, err
	}
	var ds proto.DesiredService
	if err := json.Unmarshal(b, &ds); err != nil {
		return nil, err
	}
	ds.Auth = nil
	return &ds, nil
}

// running reads what each service of an environment runs, by service.
// Services deployed before these records existed have none.
func (e *Engine) running(ctx context.Context, q db.Querier, envID uuid.UUID) (map[uuid.UUID]proto.DesiredService, error) {
	out := map[uuid.UUID]proto.DesiredService{}
	if e.d.Box == nil {
		return out, nil
	}
	rows, err := q.Query(ctx, `select id, running_spec from services where environment_id = $1 and running_spec is not null`, envID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var sealed []byte
		if err := rows.Scan(&id, &sealed); err != nil {
			return nil, err
		}
		b, err := e.d.Box.Open(sealed, runningAAD(id))
		if err != nil {
			return nil, err
		}
		var ds proto.DesiredService
		if err := json.Unmarshal(b, &ds); err != nil {
			return nil, err
		}
		out[id] = ds
	}
	return out, rows.Err()
}

// runningService is what s runs: its record with a fresh registry login, or,
// for a service deployed before records existed, its live form, which is
// recorded from now on.
func (e *Engine) runningService(ctx context.Context, q db.Querier, s services.Service, rec map[uuid.UUID]proto.DesiredService) (proto.DesiredService, error) {
	if ds, ok := rec[s.ID]; ok {
		auth, err := e.auth(ctx, q, s.WorkspaceID, ds.Image)
		if err != nil {
			return ds, err
		}
		ds.Auth = auth
		return ds, nil
	}
	ds, _, err := e.liveService(ctx, q, s)
	if err != nil {
		return ds, err
	}
	return ds, e.saveRunning(ctx, q, s.WorkspaceID, s.ID, ds)
}

// Waiting lists, per deployed service of an environment, the values that
// changed since its last deploy and that its next deploy brings in. Values
// are never shown, only names.
func (e *Engine) Waiting(ctx context.Context, wsID, envID uuid.UUID) ([]StagedChange, error) {
	rec, err := e.running(ctx, e.d.Pool, envID)
	if err != nil || len(rec) == 0 {
		return nil, err
	}
	svcs, err := services.InEnvironment(ctx, e.d.Pool, wsID, envID)
	if err != nil {
		return nil, err
	}
	var out []StagedChange
	for _, s := range svcs {
		was, ok := rec[s.ID]
		if !ok || s.LiveSettings == nil {
			continue
		}
		now, _, err := e.liveService(ctx, e.d.Pool, s)
		if err != nil {
			return nil, err
		}
		// STACKSTEAD_VERSION says what runs; it is never a change waiting
		// for a deploy (it would mark every part as changed, v1.1.1).
		if v, ok := was.Env["STACKSTEAD_VERSION"]; ok && now.Env != nil {
			now.Env = maps.Clone(now.Env)
			now.Env["STACKSTEAD_VERSION"] = v
		} else if now.Env != nil {
			now.Env = maps.Clone(now.Env)
			delete(now.Env, "STACKSTEAD_VERSION")
		}
		// A part deployed before Stackstead gave the panel's address (#1689)
		// gets it at its next deploy; that alone is not a change waiting, or
		// an upgrade would mark every app part as changed. A change of the
		// address it was given is one.
		if _, had := was.Env[variables.PanelURL]; !had && now.Env != nil {
			if _, has := now.Env[variables.PanelURL]; has {
				now.Env = maps.Clone(now.Env)
				delete(now.Env, variables.PanelURL)
			}
		}
		// Its names on the server are its last deploy's, or none from before
		// 4.0.0 (#2493): never a change waiting.
		was.Labels = maps.Clone(was.Labels)
		delete(was.Labels, proto.LabelApp)
		delete(was.Labels, proto.LabelPart)
		if proto.SpecHash(now) == proto.SpecHash(was) {
			continue
		}
		id := s.ID
		out = append(out, StagedChange{ID: "waiting:" + id.String(), Kind: KindWaiting, ServiceID: &id, ServiceName: s.Name,
			Target: changedNames(was, now), Change: "changed"})
	}
	return out, nil
}

// changedNames names the variables and files that differ, or says what else did.
func changedNames(was, now proto.DesiredService) string {
	var names []string
	for _, k := range slices.Sorted(maps.Keys(merge(was.Env, now.Env))) {
		if was.Env[k] != now.Env[k] {
			names = append(names, k)
		}
	}
	files := func(fs []proto.File) map[string]string {
		m := map[string]string{}
		for _, f := range fs {
			m[f.Path] = string(f.Content) + "|" + strconv.FormatUint(uint64(f.Mode), 8)
		}
		return m
	}
	wf, nf := files(was.Files), files(now.Files)
	for _, k := range slices.Sorted(maps.Keys(merge(wf, nf))) {
		if wf[k] != nf[k] {
			names = append(names, k)
		}
	}
	if len(names) == 0 {
		return "settings"
	}
	return strings.Join(names, ", ")
}

func merge(a, b map[string]string) map[string]string {
	out := maps.Clone(a)
	if out == nil {
		out = map[string]string{}
	}
	maps.Copy(out, b)
	return out
}
