package importer

// Switching services from Dokploy to Stackstead (design section 7), after
// the owner confirms. In order: stop the temporary copies here; stop the
// apps on Dokploy; take the last copy of the databases (their writers are
// stopped, the database still answers), then stop the databases on
// Dokploy; copy the files again (rsync --delete, so what the temporary
// copy wrote is replaced); check both sides, which gates; start here with
// domains, workers and schedules. A service whose check differs is failed
// with the differences: it stays stopped here and on Dokploy until the
// owner starts it on Dokploy again.

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	addresses "github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/domains"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/proto"
)

// Estimate is how long a switch's last copy is expected to take, from the
// first copies: their time, plus 30 seconds a service to stop and start, in
// whole minutes.
func Estimate(stats []proto.CopyStat) time.Duration {
	secs := 0.0
	for _, s := range stats {
		secs += s.Seconds + 30
	}
	return time.Duration(math.Ceil(secs/60)) * time.Minute
}

// Equal reports whether both sides of a check agree, with each difference
// in plain words.
func Equal(counts []proto.ImportCount) (bool, []string) {
	var diffs []string
	for _, c := range counts {
		if c.There != c.Here {
			diffs = append(diffs, fmt.Sprintf("%s: %d on Dokploy, %d here", c.What, c.There, c.Here))
		} else if c.NewestThere != c.NewestHere {
			diffs = append(diffs, fmt.Sprintf("%s: newest row %s on Dokploy, %s here", c.What, c.NewestThere, c.NewestHere))
		}
	}
	return len(diffs) == 0, diffs
}

// dokployKind is the Dokploy router of an item ("application", "postgres").
func dokployKind(it storedItem) string { return it.Kind }

// Switch switches the chosen items.
func (r *Runner) Switch(ctx context.Context, wsID, moveID uuid.UUID, itemIDs []uuid.UUID) error {
	unlock, err := r.lock(wsID)
	if err != nil {
		return err
	}
	defer unlock()
	s, err := r.open(ctx, wsID, moveID)
	if err != nil {
		return err
	}
	cl, err := Deps{Box: r.Box, HTTP: r.HTTP}.Dokploy(s.m)
	if err != nil {
		return err
	}
	// An app filled by the move switches as a whole: every paired item at
	// once, so neither its database nor its web part is left on the other
	// side of the switch.
	if s.m.IntoProjectID != nil {
		itemIDs = nil
		for _, it := range s.items {
			if it.ServiceID != nil && it.State != "stays" {
				itemIDs = append(itemIDs, it.ID)
			}
		}
	}
	switchable := func(it storedItem) bool {
		return containsID(itemIDs, it.ID) && it.ServiceID != nil && (it.State == "copied" || it.State == "failed")
	}
	envOf := map[uuid.UUID]uuid.UUID{} // item -> its Stackstead environment
	for _, it := range s.items {
		if it.ServiceID == nil {
			continue
		}
		var env uuid.UUID
		if err := r.Pool.QueryRow(ctx, `select environment_id from services where id = $1`, *it.ServiceID).Scan(&env); err == nil {
			envOf[it.ID] = env
		}
	}
	failed := map[uuid.UUID]string{}
	fail := func(it storedItem, why string) {
		if _, done := failed[it.ID]; !done {
			failed[it.ID] = why
		}
	}
	var picked []storedItem
	for _, it := range s.items {
		if switchable(it) {
			picked = append(picked, it)
		}
	}
	// Guards, before anything stops. A Compose stack's data is not copied
	// yet, so it is not switched here. An app switches with its
	// environment's databases, or after them, never ahead of them.
	for _, it := range picked {
		if it.Kind == "compose" {
			fail(it, "Compose stacks are not switched by Stackstead yet: their volumes are not copied. Switch it by hand, or start it on Dokploy again.")
			continue
		}
		if isDatabase(it) {
			continue
		}
		var behind []string
		for _, db := range s.items {
			if isDatabase(db) && db.ServiceID != nil && envOf[db.ID] == envOf[it.ID] && db.State != "switched" && db.State != "stays" && !switchable(db) {
				behind = append(behind, db.Name)
			}
		}
		if len(behind) > 0 {
			fail(it, "Switch it together with its database ("+strings.Join(behind, ", ")+"), so its writes are not lost.")
		}
	}
	// A database switches with every app of its environment that is not
	// switched yet: switched ahead of one, it loses what that app writes to
	// Dokploy's copy after the last copy (#574). An app whose database stays
	// back stays back too.
	pickedIDs := ids(picked)
	for _, db := range picked {
		if !isDatabase(db) {
			continue
		}
		var writers []string
		for _, a := range s.items {
			if isDatabase(a) || envOf[a.ID] != envOf[db.ID] || a.State == "switched" {
				continue
			}
			// A schedule runs inside its app on Dokploy: it writes only while
			// that app runs, which counts here itself, and it switches with
			// it (#2276).
			if a.Becomes.Kind == "scheduled" && slices.ContainsFunc(s.items, func(app storedItem) bool {
				return app.Becomes.Kind != "scheduled" && app.DokployID == a.Becomes.Of && envOf[app.ID] == envOf[db.ID]
			}) {
				continue
			}
			if _, bad := failed[a.ID]; containsID(pickedIDs, a.ID) && !bad {
				continue
			}
			writers = append(writers, a.Name)
		}
		if len(writers) > 0 {
			fail(db, "Switch it together with the apps that use it ("+strings.Join(writers, ", ")+"): switched ahead of them, it would lose what they write after its last copy.")
		}
	}
	for _, it := range picked {
		if isDatabase(it) {
			continue
		}
		for _, db := range picked {
			if _, bad := failed[db.ID]; bad && isDatabase(db) && envOf[db.ID] == envOf[it.ID] {
				fail(it, "Its database "+db.Name+" is not switching now, so it stays on Dokploy with it.")
			}
		}
	}
	var going []storedItem
	for _, it := range picked {
		if _, bad := failed[it.ID]; !bad {
			going = append(going, it)
			s.setState(it.ID, "switching", "", 0)
		}
	}
	ok := func(it storedItem) bool { _, bad := failed[it.ID]; return !bad }
	// end records how each chosen item ended.
	end := func() error {
		var errs error
		for _, it := range picked {
			if why, bad := failed[it.ID]; bad {
				s.setState(it.ID, "failed", why, 0)
				errs = errors.Join(errs, errors.New(it.Name+": "+why))
				continue
			}
			s.setState(it.ID, "switched", "", 0)
		}
		return errs
	}
	// Until here nothing was stopped: a switch that cannot start says so, and
	// can be tried again (#2300).
	giveUp := func(err error) error {
		for _, it := range going {
			fail(it, "The switch could not start: "+err.Error()+". Nothing was stopped: it still runs on Dokploy.")
		}
		return end()
	}
	p, err := s.plan(func(it storedItem) bool { return containsID(ids(going), it.ID) }, map[string]string{})
	if err != nil {
		return giveUp(err)
	}
	if len(p.dbs) > 0 {
		containers, err := s.containers(func(it storedItem) bool { return containsID(ids(going), it.ID) })
		if err != nil {
			return giveUp(err)
		}
		for i := range p.dbs {
			if b := p.dbs[i].item.Becomes; b.Alias != "" {
				p.dbs[i].parts[0].Container = containers[b.Alias]
			}
		}
	}
	stopDokploy := func(it storedItem) {
		if !ok(it) {
			return // its copy here may still run: Dokploy keeps serving
		}
		if err := cl.Stop(ctx, it.Kind, it.DokployID); err != nil {
			fail(it, "Could not stop it on Dokploy: "+err.Error())
		}
	}
	// 1. Stop the temporary copies here (Postgres keeps running: its last
	// copy loads into it).
	for _, it := range going {
		if !isDatabase(it) {
			if err := r.here().Stop(ctx, wsID, *it.ServiceID); err != nil {
				fail(it, "Could not stop its copy here, so Dokploy was left running: "+err.Error())
			}
		}
	}
	// 2. Stop the apps on Dokploy, so nothing writes any more.
	for _, it := range going {
		if !isDatabase(it) {
			stopDokploy(it)
		}
	}
	// 3. The databases' last copy while they still answer, and their check,
	// which gates; then stop them on Dokploy. Redis is stopped here first, so
	// it loads its file when it starts.
	for _, w := range p.dbs {
		if w.item.Becomes.Engine == "redis" {
			if err := r.here().Stop(ctx, wsID, *w.item.ServiceID); err != nil {
				fail(w.item, "Could not stop it here before its last copy: "+err.Error())
				continue
			}
		}
		if _, err := s.copyOne(w); err != nil {
			fail(w.item, "The last copy failed: "+err.Error())
			continue
		}
		s.gate(w, fail)
	}
	for _, it := range going {
		if isDatabase(it) {
			stopDokploy(it)
		}
	}
	// A database that failed holds back the apps of its environment.
	for _, db := range going {
		if isDatabase(db) && !ok(db) {
			for _, it := range going {
				if !isDatabase(it) && envOf[it.ID] == envOf[db.ID] {
					fail(it, "Its database "+db.Name+" did not pass its check, so it was not started.")
				}
			}
		}
	}
	// 4. The files again, now that nothing writes them, and their check.
	for _, w := range p.files {
		if !ok(w.item) {
			continue
		}
		if _, err := s.copyOne(w); err != nil {
			fail(w.item, "The last copy failed: "+err.Error())
			continue
		}
		s.gate(w, fail)
	}
	// 5. Start here, one environment at a time, with domains and schedules.
	byEnv := map[uuid.UUID][]storedItem{}
	for _, it := range going {
		if ok(it) {
			byEnv[envOf[it.ID]] = append(byEnv[envOf[it.ID]], it)
		}
	}
	for _, group := range byEnv {
		var start []uuid.UUID
		domains := map[uuid.UUID][]string{}
		var schedules []storedItem
		for _, it := range group {
			start = append(start, *it.ServiceID)
			for _, d := range it.Becomes.Domains {
				domains[*it.ServiceID] = append(domains[*it.ServiceID], d.Host)
			}
			for _, sch := range s.items {
				if sch.Becomes.Kind == "scheduled" && sch.Becomes.Of == it.DokployID && sch.ServiceID != nil {
					start = append(start, *sch.ServiceID)
					schedules = append(schedules, sch)
				}
			}
		}
		// An app filled by the move starts whole: every part of its, paired
		// or not (a worker with nothing on Dokploy, a part kept from its
		// Compose file), not only those switched.
		if s.m.IntoProjectID != nil {
			rows, err := r.Pool.Query(ctx, `select s.id from services s join environments e on e.id = s.environment_id
				where e.project_id = $1 and s.kind <> 'database'`, *s.m.IntoProjectID)
			if err == nil {
				ids, _ := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
				for _, id := range ids {
					if !containsID(start, id) {
						start = append(start, id)
					}
				}
			}
		}
		if err := r.here().Start(ctx, wsID, start, domains); err != nil {
			for _, it := range group {
				fail(it, "Could not start it here: "+err.Error())
			}
			continue
		}
		for _, sch := range schedules {
			s.setState(sch.ID, "switched", "", 0)
		}
	}
	return end()
}

// gate checks both sides of an item; a difference fails it.
func (s *session) gate(w work, fail func(storedItem, string)) {
	counts, err := s.check(w)
	if err != nil {
		fail(w.item, "The check could not run: "+err.Error())
		return
	}
	if same, diffs := Equal(counts); !same {
		fail(w.item, "The two sides differ, so it was not started: "+strings.Join(diffs, "; "))
	}
}

func ids(items []storedItem) []uuid.UUID {
	out := make([]uuid.UUID, 0, len(items))
	for _, it := range items {
		out = append(out, it.ID)
	}
	return out
}

// StartOnDokploy starts an item on Dokploy again: compose.deploy for a
// stack (a stopped stack has no services to start), its start otherwise.
func StartOnDokploy(ctx context.Context, cl *dokploy.Client, it storedItem) error {
	stack := it.Kind == "compose" && it.Becomes.ComposeType == "stack"
	return cl.Start(ctx, dokployKind(it), it.DokployID, stack)
}

// runnerHere stops and starts services here: stopping pauses a service
// (it leaves what its server runs, so its containers are removed); starting
// unpauses it and deploys it with its domains.
type runnerHere struct{ r *Runner }

func (h runnerHere) Stop(ctx context.Context, wsID, serviceID uuid.UUID) error {
	var server uuid.UUID
	var running bool
	if err := h.r.Pool.QueryRow(ctx, `update services s set settings = s.settings || '`+services.HeldJSON+`',
		live_settings = case when s.live_settings is null then null else s.live_settings || '`+services.HeldJSON+`' end
		from environments e where s.id = $1 and s.workspace_id = $2 and e.id = s.environment_id
		returning e.server_id, s.live_settings is not null`, serviceID, wsID).Scan(&server, &running); err != nil {
		return err
	}
	if !running || h.r.Push == nil {
		return nil // never deployed: nothing runs
	}
	return h.r.Push(ctx, server)
}

func (h runnerHere) Start(ctx context.Context, wsID uuid.UUID, serviceIDs []uuid.UUID, domains map[uuid.UUID][]string) error {
	group := map[uuid.UUID][]uuid.UUID{}
	for _, id := range serviceIDs {
		var env uuid.UUID
		if err := h.r.Pool.QueryRow(ctx, `update services set settings = (settings - 'paused') || jsonb_build_object('replicas',
			greatest(coalesce((select (i.becomes->>'Replicas')::int from import_items i join import_moves m on m.id = i.move_id
				where i.service_id = $1 and m.into_project_id is null limit 1), (settings ->> 'replicas')::int, 1), 1))
			where id = $1 and workspace_id = $2 returning environment_id`, id, wsID).Scan(&env); err != nil {
			return err
		}
		for _, host := range domains[id] {
			// The dashboard's own address is no app's (#104): it is not moved in.
			if own, err := addresses.DashboardHost(ctx, h.r.Pool, host); err != nil {
				return err
			} else if own {
				continue
			}
			// The first moved domain that is a single domain name is the app's
			// main address and the others keep serving, as they did before
			// the move (#1089).
			// A host already on any of the workspace's apps is left there, with
			// or without a path (#2062).
			if _, err := h.r.Pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host, role) select $1, $2, $3, lower($4),
				case when $5 and not exists (select 1 from domains where service_id = $3 and role = 'main') then 'main' else 'serves' end
				where not exists (select 1 from domains where workspace_id = $2 and lower(host) = lower($4))
				on conflict (workspace_id, lower(host), coalesce(path_prefix, '')) do nothing`, uuid.Must(uuid.NewV7()), wsID, id, host, addresses.ValidHost(strings.ToLower(host))); err != nil {
				return err
			}
		}
		group[env] = append(group[env], id)
	}
	return h.r.deploy(ctx, wsID, group, "services")
}
