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
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/deploys"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/projects"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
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

// Here stops and starts the new services during a switch; nil is the
// Runner's own (replicas and a deploy).
type Here interface {
	// Stop stops a service's temporary copy here.
	Stop(ctx context.Context, wsID, serviceID uuid.UUID) error
	// Start starts services here, with their domains (by service).
	Start(ctx context.Context, wsID uuid.UUID, serviceIDs []uuid.UUID, domains map[uuid.UUID][]string) error
}

// Runner copies and switches moves, one at a time per workspace.
type Runner struct {
	Pool   *pgxpool.Pool
	Jobs   Jobs
	Engine Deployer
	Box    *secrets.Box
	Logf   func(string, ...any)
	// HTTP reaches Dokploy (Deps.HTTP); nil reaches public addresses only.
	HTTP *http.Client
	// Here stops and starts services here; nil is the Runner itself.
	Here Here
	// Push sends a server its desired state again (deploys.Engine.PushDesired).
	Push func(ctx context.Context, server uuid.UUID) error
	// Wait waits for a deploy to finish; nil polls the deployments table.
	Wait func(ctx context.Context, id uuid.UUID) error
	// MoveRecord moves a Cloudflare record Stackstead made and tracks to the
	// new server after a switch (domains.Certs.MoveRecord); nil moves none.
	MoveRecord RecordMover

	mu   sync.Mutex
	busy map[uuid.UUID]bool
}

// copyTimeout bounds one item's copy.
const copyTimeout = 12 * time.Hour

var errBusy = actions.Invalid("Another move in this workspace is copying or switching. Wait for it to finish.")

// lock takes the workspace's one move at a time.
func (r *Runner) lock(wsID uuid.UUID) (func(), error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.busy == nil {
		r.busy = map[uuid.UUID]bool{}
	}
	if r.busy[wsID] {
		return nil, errBusy
	}
	r.busy[wsID] = true
	return func() { r.mu.Lock(); delete(r.busy, wsID); r.mu.Unlock() }, nil
}

func (r *Runner) here() Here {
	if r.Here != nil {
		return r.Here
	}
	return runnerHere{r}
}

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

// deploy deploys services, one deploy per environment, and waits.
func (r *Runner) deploy(ctx context.Context, wsID uuid.UUID, group map[uuid.UUID][]uuid.UUID, what string) error {
	for _, ids := range group {
		id, err := r.Engine.Deploy(ctx, deploys.Request{WorkspaceID: wsID, ServiceIDs: ids, IncludeStaged: true, Trigger: deploys.TriggerDashboard,
			Actor: actions.Actor{Kind: actions.ActorSystem, Label: "Stackstead (move from Dokploy)"}})
		if err == nil {
			err = r.wait(ctx, id)
		}
		if err != nil {
			return fmt.Errorf("starting the %s: %w", what, err)
		}
	}
	return nil
}

func (r *Runner) logf(format string, args ...any) {
	if r.Logf != nil {
		r.Logf(format, args...)
	}
}

// session is one run over a move: its hosts, key and items.
type session struct {
	r        *Runner
	ctx      context.Context
	m        Move
	byServer map[string]Host
	key      []byte
	items    []storedItem
}

// open loads a move for a run; every host must be confirmed.
func (r *Runner) open(ctx context.Context, wsID, moveID uuid.UUID) (*session, error) {
	m, err := GetMove(ctx, r.Pool, wsID, moveID)
	if err != nil {
		return nil, err
	}
	if m.TargetServerID == nil {
		return nil, actions.Invalid("Choose the server this move goes to first.")
	}
	hosts, err := Hosts(ctx, r.Pool, moveID)
	if err != nil {
		return nil, err
	}
	s := &session{r: r, ctx: ctx, m: m, byServer: map[string]Host{}}
	for _, h := range hosts {
		if h.ConfirmedAt == nil || h.Fingerprint == nil {
			return nil, actions.Invalid("Confirm the host key of " + h.Name + " first.")
		}
		s.byServer[h.DokployServerID] = h
	}
	if m.SSHPrivateSealed == nil {
		return nil, actions.Invalid("This move no longer has its key.")
	}
	if s.key, err = r.Box.Open(m.SSHPrivateSealed, keyAAD(m.ID)); err != nil {
		return nil, err
	}
	if s.items, err = loadItems(ctx, r.Pool, r.Box, moveID); err != nil {
		return nil, err
	}
	return s, nil
}

// job runs an import job on server against the Dokploy host h; its log
// lines go to the item's log when itemID is set.
func (s *session) job(h Host, kind proto.JobKind, server uuid.UUID, parts []proto.ImportItem, itemID *uuid.UUID) (proto.JobResult, error) {
	port := h.Port
	if port == 0 {
		port = 22
	}
	j := proto.Job{ID: uuid.NewString(), Kind: kind, Timeout: copyTimeout, Import: &proto.ImportJob{
		Address: net.JoinHostPort(h.Address, strconv.Itoa(port)), PrivateKey: s.key, Fingerprint: *h.Fingerprint, MoveID: s.m.ID.String(), Items: parts}}
	res, err := s.r.Jobs.RunJob(s.ctx, server, j, func(l proto.JobLog) {
		if itemID == nil {
			return
		}
		for _, line := range l.Lines {
			_, _ = s.r.Pool.Exec(context.WithoutCancel(s.ctx), `insert into import_logs (item_id, line) values ($1, $2)`, *itemID, line)
		}
	})
	if err == nil && !res.OK {
		err = errors.New(res.Message)
	}
	if err == nil && res.Import == nil {
		res.Import = &proto.ImportResult{}
	}
	return res, err
}

// containers finds the running Dokploy containers of the database items
// keep accepts, by appName.
func (s *session) containers(keep func(storedItem) bool) (map[string]string, error) {
	out := map[string]string{}
	for sid, h := range s.byServer {
		var ask []proto.ImportItem
		for _, it := range s.items {
			if it.Becomes.Kind == "database" && it.DokployServerID == sid && it.Becomes.Alias != "" && keep(it) {
				ask = append(ask, proto.ImportItem{ID: it.Becomes.Alias, Kind: "service", Name: it.Becomes.Alias})
			}
		}
		if len(ask) == 0 {
			continue
		}
		res, err := s.job(h, proto.JobImportSurvey, *s.m.TargetServerID, ask, nil)
		if err != nil {
			return nil, fmt.Errorf("finding the running databases on %s: %w", h.Name, err)
		}
		for _, sv := range res.Import.Survey {
			out[sv.ID] = sv.Container
		}
	}
	return out, nil
}

// work is one item's copy: the stored item and the helper items it needs.
type work struct {
	item   storedItem
	env    uuid.UUID
	server uuid.UUID
	parts  []proto.ImportItem
}

// plan is the copies and deploys of the chosen items.
type plan struct {
	dbs, files, images []work
	dbServices         map[uuid.UUID][]uuid.UUID // env -> Postgres databases, started before their copy
	webServices        map[uuid.UUID][]uuid.UUID // env -> services with a domain, and Redis after its copy
}

// isDatabase reports an item that holds a database, managed or as an app.
func isDatabase(it storedItem) bool {
	switch it.Kind {
	case "postgres", "mysql", "mariadb", "mongo", "redis", "libsql":
		return true
	}
	return false
}

func (s *session) plan(chosen func(storedItem) bool, containers map[string]string) (plan, error) {
	p := plan{dbServices: map[uuid.UUID][]uuid.UUID{}, webServices: map[uuid.UUID][]uuid.UUID{}}
	for _, it := range s.items {
		if it.ServiceID == nil || it.State == "stays" || !chosen(it) {
			continue
		}
		var env, server uuid.UUID
		var name string
		if err := s.r.Pool.QueryRow(s.ctx, `select s.environment_id, e.server_id, s.name from services s join environments e on e.id = s.environment_id
			where s.id = $1`, *it.ServiceID).Scan(&env, &server, &name); err != nil {
			return p, err
		}
		b := it.Becomes
		w := work{item: it, env: env, server: server}
		switch {
		case b.Kind == "database" && b.Engine == "postgres":
			p.dbServices[env] = append(p.dbServices[env], *it.ServiceID)
			w.parts = []proto.ImportItem{{ID: it.ID.String(), Kind: "postgres", Container: containers[b.Alias], User: b.User, DBName: b.DBName, Into: it.ServiceID.String()}}
			p.dbs = append(p.dbs, w)
			continue
		case b.Kind == "database" && b.Engine == "redis":
			// Redis loads its file when it starts, so it starts after its copy.
			p.webServices[env] = append(p.webServices[env], *it.ServiceID)
			// Its volume as its settings name it (fixed when it was made, so a
			// renamed database still gets its copy).
			vol := "db-" + name
			var set string
			if err := s.r.Pool.QueryRow(s.ctx, `select coalesce(settings -> 'volumes' -> 0 ->> 'name', '') from services where id = $1`, *it.ServiceID).Scan(&set); err == nil && set != "" {
				vol = set
			}
			w.parts = []proto.ImportItem{{ID: it.ID.String(), Kind: "redis", Container: containers[b.Alias], Name: b.Alias + "-data",
				Password: b.Password, Into: deploys.VolumeName(env, vol)}}
			p.dbs = append(p.dbs, w)
			continue
		}
		if b.Kind == "compose" {
			// A stack's volumes are read by their Compose labels (#748).
			w.parts = append(w.parts, composeVolumeParts(it.ID.String(), b.Alias, b.Volumes, env)...)
		} else {
			mounts, err := s.r.mountedVolumes(s.ctx, *it.ServiceID, env)
			if err != nil {
				return p, err
			}
			for _, v := range b.Volumes {
				into, ok := mounts[v.MountPath]
				if !ok {
					into = deploys.VolumeName(env, stacksteadName(v.Name, 63))
				}
				if v.FromHost != "" {
					w.parts = append(w.parts, proto.ImportItem{ID: it.ID.String(), Kind: "bind", Name: v.FromHost, Into: into})
				} else if v.FromName != "" {
					w.parts = append(w.parts, proto.ImportItem{ID: it.ID.String(), Kind: "volume", Name: v.FromName, Into: into})
				}
			}
		}
		if len(w.parts) > 0 {
			p.files = append(p.files, w)
		}
		// The image it runs on Dokploy is copied, whether Dokploy built it or
		// pulled it: pulling a tag again can bring a newer version (mysql:8,
		// postgres:latest) that upgrades the copied data files (#578).
		if b.Image != "" {
			p.images = append(p.images, work{item: it, env: env, server: server,
				parts: []proto.ImportItem{{ID: it.ID.String(), Kind: "image", Name: b.Image + ":" + cmpOr(b.Tag, "latest")}}})
		}
		// A web app starts on its temporary address after the copy, except
		// in an app filled by the move: its parts wait for the switch, so
		// nothing writes here and no job runs twice.
		if b.Kind == "app" && len(b.Domains) > 0 && s.m.IntoProjectID == nil {
			p.webServices[env] = append(p.webServices[env], *it.ServiceID)
		}
	}
	return p, nil
}

func (s *session) setState(id uuid.UUID, state, detail string, size int64) {
	_, _ = s.r.Pool.Exec(context.WithoutCancel(s.ctx), `update import_items set state = $2, detail = $3,
		size_bytes = case when $4 > 0 then $4 else size_bytes end, copied_at = case when $2 = 'copied' then now() else copied_at end where id = $1`, id, state, detail, size)
}

// copyOne copies one item's parts; it reports the bytes copied and keeps
// the copy's time on the item.
func (s *session) copyOne(w work) (int64, error) {
	h, ok := s.byServer[w.item.DokployServerID]
	if !ok {
		return 0, errors.New("its Dokploy server is not part of this move")
	}
	res, err := s.job(h, proto.JobImportCopy, w.server, w.parts, &w.item.ID)
	if err != nil {
		return 0, err
	}
	var size int64
	var secs float64
	for _, c := range res.Import.Copied {
		size, secs = size+c.Bytes, secs+c.Seconds
	}
	_, _ = s.r.Pool.Exec(context.WithoutCancel(s.ctx), `update import_items set copy_seconds = $2 where id = $1 and copy_seconds = 0`, w.item.ID, secs)
	return size, nil
}

// check counts both sides of an item's parts.
func (s *session) check(w work) ([]proto.ImportCount, error) {
	h, ok := s.byServer[w.item.DokployServerID]
	if !ok {
		return nil, errors.New("its Dokploy server is not part of this move")
	}
	res, err := s.job(h, proto.JobImportCheck, w.server, w.parts, nil)
	if err != nil {
		return nil, err
	}
	raw, _ := json.Marshal(res.Import.Counts)
	_, _ = s.r.Pool.Exec(context.WithoutCancel(s.ctx), `update import_items set counts = $2, checked_at = now() where id = $1`, w.item.ID, raw)
	return res.Import.Counts, nil
}

// Copy copies the move's items (all planned ones, or only those given).
func (r *Runner) Copy(ctx context.Context, wsID, moveID uuid.UUID, only []uuid.UUID) error {
	unlock, err := r.lock(wsID)
	if err != nil {
		return err
	}
	defer unlock()
	started, err := r.copy(ctx, wsID, moveID, only)
	if err != nil && !started {
		r.notCopied(context.WithoutCancel(ctx), moveID, err.Error())
	}
	return err
}

// notCopied records a copy that ended before it began (#2299). A move with
// nothing copied yet goes back to the step before, where it is tried again or
// cancelled; otherwise what still waited is failed with the reason. Without
// it the page said "Copying" for ever.
func (r *Runner) notCopied(ctx context.Context, moveID uuid.UUID, why string) {
	tag, err := r.Pool.Exec(ctx, `update import_moves set state = 'planned', error = $2 where id = $1 and state = 'copying'
		and not exists (select 1 from import_items where move_id = $1 and state not in ('planned', 'stays'))`, moveID, why)
	if err == nil && tag.RowsAffected() == 0 {
		_, err = r.Pool.Exec(ctx, `update import_items set state = 'failed', detail = $2
			where move_id = $1 and state = 'planned' and service_id is not null and becomes ->> 'Kind' is distinct from 'scheduled'`, moveID, "It was not copied: "+why)
	}
	if err != nil {
		r.logf("import: recording why move %s was not copied: %v", moveID, err)
	}
}

// copy does Copy's work; started says whether any item's copy began, after
// which each item holds its own result.
func (r *Runner) copy(ctx context.Context, wsID, moveID uuid.UUID, only []uuid.UUID) (started bool, err error) {
	s, err := r.open(ctx, wsID, moveID)
	if err != nil {
		return false, err
	}
	chosen := func(it storedItem) bool {
		return it.State != "switching" && it.State != "switched" && (len(only) == 0 || containsID(only, it.ID))
	}
	containers, err := s.containers(chosen)
	if err != nil {
		return false, err
	}
	p, err := s.plan(chosen, containers)
	if err != nil {
		return false, err
	}
	if err := r.deploy(ctx, wsID, p.dbServices, "databases"); err != nil {
		return false, err
	}
	var failed error
	bad, done := map[uuid.UUID]bool{}, map[uuid.UUID]bool{}
	for _, group := range [][]work{p.dbs, p.files, p.images} {
		for _, w := range group {
			done[w.item.ID] = true
			if bad[w.item.ID] {
				continue // its files did not come: its image would say it is ready
			}
			s.setState(w.item.ID, "copying", "", 0)
			size, err := s.copyOne(w)
			if err != nil {
				bad[w.item.ID] = true
				s.setState(w.item.ID, "failed", err.Error(), 0)
				failed = errors.Join(failed, err)
				continue
			}
			s.setState(w.item.ID, "copied", "", size)
		}
	}
	// What has nothing to copy is ready as it is (#2302). A schedule goes
	// with its app.
	for _, it := range s.items {
		if it.ServiceID != nil && it.State == "planned" && it.Becomes.Kind != "scheduled" && chosen(it) && !done[it.ID] {
			s.setState(it.ID, "copied", "There was nothing to copy.", 0)
		}
	}
	p.webServices = s.holdLive(wsID, p.webServices)
	if err := r.deploy(ctx, wsID, p.webServices, "web services"); err != nil {
		failed = errors.Join(failed, err)
	}
	// The information check: stored with its time, never blocking.
	for _, group := range [][]work{p.dbs, p.files} {
		for _, w := range group {
			if _, err := s.check(w); err != nil {
				r.logf("import: checking %s: %v", w.item.Name, err)
			}
		}
	}
	return true, failed
}

func containsID(ids []uuid.UUID, id uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// ReadHostKey has the target server's helper read a Dokploy server's host
// key fingerprint, without logging in, and keeps it for the owner to
// confirm. A key different from the one kept undoes its confirmation.
func (r *Runner) ReadHostKey(ctx context.Context, wsID, moveID uuid.UUID, dokployServerID string) (string, error) {
	m, err := GetMove(ctx, r.Pool, wsID, moveID)
	if err != nil {
		return "", err
	}
	if m.TargetServerID == nil {
		return "", actions.Invalid("Choose the server this move goes to first.")
	}
	var addr string
	var port int
	if err := r.Pool.QueryRow(ctx, `select address, port from import_hosts where move_id = $1 and dokploy_server_id = $2`, moveID, dokployServerID).Scan(&addr, &port); err != nil {
		return "", projects.ErrNotFound
	}
	res, err := r.Jobs.RunJob(ctx, *m.TargetServerID, proto.Job{ID: uuid.NewString(), Kind: proto.JobImportHostKey, Timeout: time.Minute,
		Import: &proto.ImportJob{Address: net.JoinHostPort(addr, strconv.Itoa(port)), MoveID: moveID.String()}}, nil)
	if err == nil && !res.OK {
		err = errors.New(res.Message)
	}
	if err != nil {
		return "", actions.Invalid("Could not read the host key: " + err.Error())
	}
	fp := res.Import.Fingerprint
	if _, err := r.Pool.Exec(ctx, `update import_hosts set confirmed_at = case when fingerprint = $3 then confirmed_at end, fingerprint = $3
		where move_id = $1 and dokploy_server_id = $2`, moveID, dokployServerID, fp); err != nil {
		return "", err
	}
	return fp, nil
}

// Busy reports whether a move of the workspace is copying or switching.
func (r *Runner) Busy(wsID uuid.UUID) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.busy[wsID]
}

// Recover marks the items a restart of the control server interrupted as
// failed, so the owner sees them and can switch them again or start them
// on Dokploy again. Call it once at start, before any move runs.
func (r *Runner) Recover(ctx context.Context) {
	if _, err := r.Pool.Exec(ctx, `update import_items set state = 'failed',
		detail = 'The control server restarted during its copy or switch. Check it, then switch it again or start it on Dokploy again.'
		where state in ('copying', 'switching')`); err != nil {
		r.logf("import: recovering interrupted moves: %v", err)
	}
	// One that stopped before its first item, or between two (#2299).
	rows, err := r.Pool.Query(ctx, `select id from import_moves m where state = 'copying' and exists (select 1 from import_items
		where move_id = m.id and state = 'planned' and service_id is not null and becomes ->> 'Kind' is distinct from 'scheduled')`)
	if err != nil {
		r.logf("import: recovering interrupted moves: %v", err)
		return
	}
	moves, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		r.logf("import: recovering interrupted moves: %v", err)
	}
	for _, id := range moves {
		r.notCopied(ctx, id, "the control server restarted.")
	}
}

// sideEffectName is a variable that makes an app act on the outside world:
// send real email, take payments, call webhooks.
var sideEffectName = regexp.MustCompile(`(?i)smtp|mail|stripe|paystack|flutterwave|twilio|webhook`)

// LiveRefs names the variables whose value points at one of hosts (the
// Dokploy server): a temporary copy started with them would read and write
// the live data there (#576).
func LiveRefs(vars map[string]string, hosts []string) []string {
	var out []string
	for name, v := range vars {
		for _, h := range hosts {
			if h == "" {
				continue
			}
			if regexp.MustCompile(`(^|[^0-9A-Za-z.-])` + regexp.QuoteMeta(h) + `($|[^0-9A-Za-z-])`).MatchString(v) {
				out = append(out, name)
				break
			}
		}
	}
	slices.Sort(out)
	return out
}

// SideEffects names the variables that would make a temporary copy act on
// the outside world.
func SideEffects(vars map[string]string) []string {
	var out []string
	for name, v := range vars {
		if v != "" && sideEffectName.MatchString(name) {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return out
}

// holdLive keeps back the temporary copies whose variables point at a
// Dokploy server, and notes on the others the variables that would make
// them send email, take payments or call webhooks from here.
func (s *session) holdLive(wsID uuid.UUID, web map[uuid.UUID][]uuid.UUID) map[uuid.UUID][]uuid.UUID {
	var hosts []string
	for _, h := range s.byServer {
		hosts = append(hosts, h.Address)
	}
	if u, err := url.Parse(s.m.DokployURL); err == nil && u.Hostname() != "" {
		hosts = append(hosts, u.Hostname())
	}
	itemOf := map[uuid.UUID]storedItem{}
	for _, it := range s.items {
		if it.ServiceID != nil {
			itemOf[*it.ServiceID] = it
		}
	}
	out := map[uuid.UUID][]uuid.UUID{}
	for env, svcs := range web {
		for _, svc := range svcs {
			res, err := variables.Resolve(s.ctx, s.r.Pool, s.r.Box, wsID, svc, nil, variables.Next)
			it, known := itemOf[svc]
			if err != nil {
				out[env] = append(out[env], svc)
				continue
			}
			if live := LiveRefs(res.Env, hosts); len(live) > 0 {
				if known {
					s.setState(it.ID, "copied", "Not started here: "+strings.Join(live, ", ")+" point at the Dokploy server, so this copy would read and write the live data. Change them in its Variables, then start it.", 0)
				}
				continue
			}
			if fx := SideEffects(res.Env); len(fx) > 0 && known {
				s.setState(it.ID, "copied", "Started with "+strings.Join(fx, ", ")+" as on Dokploy: this copy can send real email, take payments or call webhooks.", 0)
			}
			out[env] = append(out[env], svc)
		}
	}
	return out
}

// mountedVolumes are the Docker volumes a part mounts, by path: files are
// copied into those, whatever their names are (#2275).
func (r *Runner) mountedVolumes(ctx context.Context, service, env uuid.UUID) (map[string]string, error) {
	var raw []byte
	if err := r.Pool.QueryRow(ctx, `select coalesce(settings->'volumes', '[]') from services where id = $1`, service).Scan(&raw); err != nil {
		return nil, err
	}
	var list []services.Volume
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, err
	}
	out := map[string]string{}
	for _, v := range list {
		out[v.Path] = deploys.PartVolume(env, v)
	}
	return out, nil
}
