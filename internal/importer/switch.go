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
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/importer/dokploy"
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
	chosen := func(it storedItem) bool {
		return containsID(itemIDs, it.ID) && (it.State == "copied" || it.State == "failed")
	}
	containers, err := s.containers(chosen)
	if err != nil {
		return err
	}
	p, err := s.plan(chosen, containers)
	if err != nil {
		return err
	}
	var picked []storedItem
	for _, it := range s.items {
		if chosen(it) && it.ServiceID != nil {
			picked = append(picked, it)
			s.setState(it.ID, "switching", "", 0)
		}
	}
	failed := map[uuid.UUID]string{}
	fail := func(it storedItem, why string) {
		if _, done := failed[it.ID]; !done {
			failed[it.ID] = why
		}
	}
	// 1. Stop the temporary copies here (databases keep running: the last
	// copy loads into them).
	for _, it := range picked {
		if it.Becomes.Kind != "database" {
			if err := r.here().Stop(ctx, wsID, *it.ServiceID); err != nil {
				fail(it, "Could not stop its copy here: "+err.Error())
			}
		}
	}
	stop := func(it storedItem) {
		if err := cl.Stop(ctx, dokployKind(it), it.DokployID); err != nil {
			fail(it, "Could not stop it on Dokploy: "+err.Error())
		}
	}
	// 2. Stop the apps on Dokploy, so nothing writes any more.
	for _, it := range picked {
		if !isDatabase(it) {
			stop(it)
		}
	}
	// 3. The last copy of the databases, then stop them on Dokploy.
	for _, w := range p.dbs {
		if _, err := s.copyOne(w); err != nil {
			fail(w.item, "The last copy failed: "+err.Error())
		}
	}
	for _, it := range picked {
		if isDatabase(it) {
			stop(it)
		}
	}
	// The files again, now that nothing writes them.
	for _, w := range p.files {
		if _, err := s.copyOne(w); err != nil {
			fail(w.item, "The last copy failed: "+err.Error())
		}
	}
	// 4. The check, which gates.
	for _, group := range [][]work{p.dbs, p.files} {
		for _, w := range group {
			if _, bad := failed[w.item.ID]; bad {
				continue
			}
			counts, err := s.check(w)
			if err != nil {
				fail(w.item, "The check could not run: "+err.Error())
				continue
			}
			if ok, diffs := Equal(counts); !ok {
				fail(w.item, "The two sides differ, so it was not started: "+strings.Join(diffs, "; "))
			}
		}
	}
	// 5. Start here, with domains, workers and schedules.
	var start []uuid.UUID
	domains := map[uuid.UUID][]string{}
	for _, it := range picked {
		if _, bad := failed[it.ID]; bad {
			continue
		}
		start = append(start, *it.ServiceID)
		for _, d := range it.Becomes.Domains {
			domains[*it.ServiceID] = append(domains[*it.ServiceID], d.Host)
		}
		for _, sch := range s.items {
			if sch.Becomes.Kind == "scheduled" && sch.Becomes.Of == it.DokployID && sch.ServiceID != nil {
				start = append(start, *sch.ServiceID)
				s.setState(sch.ID, "switched", "", 0)
			}
		}
	}
	var errs error
	if len(start) > 0 {
		if err := r.here().Start(ctx, wsID, start, domains); err != nil {
			for _, it := range picked {
				fail(it, "Could not start it here: "+err.Error())
			}
		}
	}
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

// StartOnDokploy starts an item on Dokploy again: compose.deploy for a
// stack (a stopped stack has no services to start), its start otherwise.
func StartOnDokploy(ctx context.Context, cl *dokploy.Client, it storedItem) error {
	stack := it.Kind == "compose" && it.Becomes.ComposeType == "stack"
	return cl.Start(ctx, dokployKind(it), it.DokployID, stack)
}

// runnerHere stops and starts services with replicas and a deploy.
type runnerHere struct{ r *Runner }

func (h runnerHere) Stop(ctx context.Context, wsID, serviceID uuid.UUID) error {
	var env uuid.UUID
	if err := h.r.Pool.QueryRow(ctx, `update services set settings = jsonb_set(settings, '{replicas}', '0') where id = $1 and workspace_id = $2
		returning environment_id`, serviceID, wsID).Scan(&env); err != nil {
		return err
	}
	return h.r.deploy(ctx, wsID, map[uuid.UUID][]uuid.UUID{env: {serviceID}}, "service")
}

func (h runnerHere) Start(ctx context.Context, wsID uuid.UUID, serviceIDs []uuid.UUID, domains map[uuid.UUID][]string) error {
	group := map[uuid.UUID][]uuid.UUID{}
	for _, id := range serviceIDs {
		var env uuid.UUID
		if err := h.r.Pool.QueryRow(ctx, `update services set settings = jsonb_set(settings, '{replicas}',
			to_jsonb(greatest(coalesce((select (becomes->>'Replicas')::int from import_items where service_id = $1 limit 1), 1), 1)))
			where id = $1 and workspace_id = $2 and kind = 'app' returning environment_id`, id, wsID).Scan(&env); err != nil {
			if err := h.r.Pool.QueryRow(ctx, `select environment_id from services where id = $1`, id).Scan(&env); err != nil {
				return err
			}
		}
		for _, host := range domains[id] {
			if _, err := h.r.Pool.Exec(ctx, `insert into domains (id, workspace_id, service_id, host) values ($1, $2, $3, lower($4))
				on conflict do nothing`, uuid.Must(uuid.NewV7()), wsID, id, host); err != nil {
				return err
			}
		}
		group[env] = append(group[env], id)
	}
	return h.r.deploy(ctx, wsID, group, "services")
}
