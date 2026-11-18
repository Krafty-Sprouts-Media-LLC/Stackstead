package importer

// Copying a move's data (design section 7): the databases are started
// first so their copies can load, then each item's data is copied by the
// target server's helper (databases, then files, then images), then only
// the web services (those with a domain) are deployed, on their temporary
// addresses. Workers and scheduled services stay staged until their
// switch. Last, both sides are counted; that check informs and does not
// block.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Jobs runs a job on a server's helper (deploys.Engine).
type Jobs interface {
	RunJob(ctx context.Context, server uuid.UUID, j proto.Job, logs func(proto.JobLog)) (proto.JobResult, error)
}

// Deployer starts a deploy (deploys.Engine).
type Deployer interface {
	Deploy(ctx context.Context, req deploys.Request) (uuid.UUID, error)
}

// Runner copies moves, one at a time per workspace.
type Runner struct {
	Pool   *pgxpool.Pool
	Jobs   Jobs
	Engine Deployer
	Box    *secrets.Box
	Logf   func(string, ...any)
	// Wait waits for a deploy to finish; nil polls the deployments table.
	Wait func(ctx context.Context, id uuid.UUID) error

	mu   sync.Mutex
	busy map[uuid.UUID]bool
}

// copyTimeout bounds one item's copy.
const copyTimeout = 12 * time.Hour

func (r *Runner) wait(ctx context.Context, id uuid.UUID) error {
	if r.Wait != nil {
		return r.Wait(ctx, id)
	}
	for {
		var status, reason string
		if err := r.Pool.QueryRow(ctx, `select status, coalesce(reason, '') from deployments where id = $1`, id).Scan(&status, &reason); err != nil {
			return err
		}
		switch status {
		case "succeeded":
			return nil
		case "failed", "cancelled":
			return fmt.Errorf("the deploy %s: %s", status, reason)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(2 * time.Second):
		}
	}
}

// work is one item's copy: the stored item and the helper items it needs.
type work struct {
	item   storedItem
	env    uuid.UUID
	server uuid.UUID
	parts  []proto.ImportItem
}

// Copy copies the move's items (all planned ones, or only those given).
func (r *Runner) Copy(ctx context.Context, wsID, moveID uuid.UUID, only []uuid.UUID) error {
	r.mu.Lock()
	if r.busy == nil {
		r.busy = map[uuid.UUID]bool{}
	}
	if r.busy[wsID] {
		r.mu.Unlock()
		return actions.Invalid("Another move in this workspace is copying. Wait for it to finish.")
	}
	r.busy[wsID] = true
	r.mu.Unlock()
	defer func() { r.mu.Lock(); delete(r.busy, wsID); r.mu.Unlock() }()

	m, err := GetMove(ctx, r.Pool, wsID, moveID)
	if err != nil {
		return err
	}
	hosts, err := Hosts(ctx, r.Pool, moveID)
	if err != nil {
		return err
	}
	byServer := map[string]Host{}
	for _, h := range hosts {
		if h.ConfirmedAt == nil || h.Fingerprint == nil {
			return actions.Invalid("Confirm the host key of " + h.Name + " first.")
		}
		byServer[h.DokployServerID] = h
	}
	if m.SSHPrivateSealed == nil {
		return actions.Invalid("This move no longer has its key.")
	}
	key, err := r.Box.Open(m.SSHPrivateSealed, keyAAD(m.ID))
	if err != nil {
		return err
	}
	items, err := loadItems(ctx, r.Pool, moveID)
	if err != nil {
		return err
	}
	chosen := map[uuid.UUID]bool{}
	for _, id := range only {
		chosen[id] = true
	}
	job := func(h Host, kind proto.JobKind, server uuid.UUID, parts []proto.ImportItem, itemID *uuid.UUID) (proto.JobResult, error) {
		port := h.Port
		if port == 0 {
			port = 22
		}
		j := proto.Job{ID: uuid.NewString(), Kind: kind, Timeout: copyTimeout, Import: &proto.ImportJob{
			Address: net.JoinHostPort(h.Address, strconv.Itoa(port)), PrivateKey: key, Fingerprint: *h.Fingerprint, MoveID: m.ID.String(), Items: parts}}
		res, err := r.Jobs.RunJob(ctx, server, j, func(l proto.JobLog) {
			if itemID == nil {
				return
			}
			for _, line := range l.Lines {
				_, _ = r.Pool.Exec(context.WithoutCancel(ctx), `insert into import_logs (item_id, line) values ($1, $2)`, *itemID, line)
			}
		})
		if err == nil && !res.OK {
			err = errors.New(res.Message)
		}
		return res, err
	}

	// Each service item: its environment, server and Stackstead name.
	type placed struct {
		env, server uuid.UUID
		name        string
	}
	place := func(id uuid.UUID) (placed, error) {
		var p placed
		err := r.Pool.QueryRow(ctx, `select s.environment_id, e.server_id, s.name from services s join environments e on e.id = s.environment_id where s.id = $1`, id).Scan(&p.env, &p.server, &p.name)
		return p, err
	}

	// The databases' running containers on the Dokploy side.
	containers := map[string]string{}
	for sid, h := range byServer {
		var ask []proto.ImportItem
		for _, it := range items {
			if it.Becomes.Kind == "database" && it.DokployServerID == sid && it.Becomes.Alias != "" {
				ask = append(ask, proto.ImportItem{ID: it.Becomes.Alias, Kind: "service", Name: it.Becomes.Alias})
			}
		}
		if len(ask) == 0 || m.TargetServerID == nil {
			continue
		}
		res, err := job(h, proto.JobImportSurvey, *m.TargetServerID, ask, nil)
		if err != nil {
			return fmt.Errorf("finding the running databases on %s: %w", h.Name, err)
		}
		for _, s := range res.Import.Survey {
			containers[s.ID] = s.Container
		}
	}

	var dbs, files, images []work
	dbServices := map[uuid.UUID][]uuid.UUID{}  // env -> database services
	webServices := map[uuid.UUID][]uuid.UUID{} // env -> services with a domain
	for _, it := range items {
		if it.ServiceID == nil || it.State == "stays" || (len(chosen) > 0 && !chosen[it.ID]) {
			continue
		}
		p, err := place(*it.ServiceID)
		if err != nil {
			return err
		}
		b := it.Becomes
		w := work{item: it, env: p.env, server: p.server}
		switch {
		case b.Kind == "database" && b.Engine == "postgres":
			dbServices[p.env] = append(dbServices[p.env], *it.ServiceID)
			w.parts = []proto.ImportItem{{ID: it.ID.String(), Kind: "postgres", Container: containers[b.Alias], User: b.User, DBName: b.DBName, Into: it.ServiceID.String()}}
			dbs = append(dbs, w)
			continue
		case b.Kind == "database" && b.Engine == "redis":
			dbServices[p.env] = append(dbServices[p.env], *it.ServiceID)
			w.parts = []proto.ImportItem{{ID: it.ID.String(), Kind: "redis", Container: containers[b.Alias], Name: b.Alias + "-data",
				Password: b.Password, Into: deploys.VolumeName(p.env, "db-"+p.name)}}
			dbs = append(dbs, w)
			continue
		}
		for _, v := range b.Volumes {
			into := deploys.VolumeName(p.env, stacksteadName(v.Name, 63))
			if v.FromHost != "" {
				w.parts = append(w.parts, proto.ImportItem{ID: it.ID.String(), Kind: "bind", Name: v.FromHost, Into: into})
			} else if v.FromName != "" {
				w.parts = append(w.parts, proto.ImportItem{ID: it.ID.String(), Kind: "volume", Name: v.FromName, Into: into})
			}
		}
		if len(w.parts) > 0 {
			files = append(files, w)
		}
		if (b.FromLastBuild || b.Repo != "") && b.Image != "" { // built by Dokploy: its image is copied
			images = append(images, work{item: it, env: p.env, server: p.server,
				parts: []proto.ImportItem{{ID: it.ID.String(), Kind: "image", Name: b.Image + ":" + cmpOr(b.Tag, "latest")}}})
		}
		if b.Kind == "app" && len(b.Domains) > 0 {
			webServices[p.env] = append(webServices[p.env], *it.ServiceID)
		}
	}

	deploy := func(group map[uuid.UUID][]uuid.UUID, what string) error {
		for _, ids := range group {
			id, err := r.Engine.Deploy(ctx, deploys.Request{WorkspaceID: wsID, ServiceIDs: ids, IncludeStaged: true, Trigger: deploys.TriggerDashboard,
				Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead (move from Dokploy)"}})
			if err != nil {
				return fmt.Errorf("starting the %s: %w", what, err)
			}
			if err := r.wait(ctx, id); err != nil {
				return fmt.Errorf("starting the %s: %w", what, err)
			}
		}
		return nil
	}
	if err := deploy(dbServices, "databases"); err != nil {
		return err
	}
	setState := func(id uuid.UUID, state, detail string, size int64) {
		_, _ = r.Pool.Exec(context.WithoutCancel(ctx), `update import_items set state = $2, detail = $3,
			size_bytes = case when $4 > 0 then $4 else size_bytes end, copied_at = case when $2 = 'copied' then now() else copied_at end where id = $1`, id, state, detail, size)
	}
	var failed error
	for _, group := range [][]work{dbs, files, images} {
		for _, w := range group {
			h, ok := byServer[w.item.DokployServerID]
			if !ok {
				setState(w.item.ID, "failed", "Its Dokploy server is not part of this move.", 0)
				continue
			}
			setState(w.item.ID, "copying", "", 0)
			res, err := job(h, proto.JobImportCopy, w.server, w.parts, &w.item.ID)
			if err != nil {
				setState(w.item.ID, "failed", err.Error(), 0)
				failed = errors.Join(failed, err)
				continue
			}
			var size int64
			for _, c := range res.Import.Copied {
				size += c.Bytes
			}
			setState(w.item.ID, "copied", "", size)
		}
	}
	if err := deploy(webServices, "web services"); err != nil {
		failed = errors.Join(failed, err)
	}
	// The information check: stored with its time, never blocking.
	for _, group := range [][]work{dbs, files} {
		for _, w := range group {
			h := byServer[w.item.DokployServerID]
			if h.Fingerprint == nil {
				continue
			}
			res, err := job(h, proto.JobImportCheck, w.server, w.parts, nil)
			if err != nil {
				r.logf("import: checking %s: %v", w.item.Name, err)
				continue
			}
			raw, _ := json.Marshal(res.Import.Counts)
			_, _ = r.Pool.Exec(context.WithoutCancel(ctx), `update import_items set counts = $2, checked_at = now() where id = $1`, w.item.ID, raw)
		}
	}
	return failed
}

func (r *Runner) logf(format string, args ...any) {
	if r.Logf != nil {
		r.Logf(format, args...)
	}
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
