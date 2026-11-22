package importer

// A move into an app (docs/superpowers/specs/2026-11-21-add-an-app-data-
// from-dokploy-design.md): instead of making a project from Dokploy's
// settings, the move fills an app Add an app made from its repository. Its
// Dokploy items are paired with the app's parts; copy, check and switch
// then work on those parts as they work on a project the move made.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	dbq "github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// AppPart is a part of the app a move fills.
type AppPart struct {
	ServiceID uuid.UUID `json:"serviceId"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`   // app or database
	Engine    string    `json:"engine"` // postgres or redis, for a database
}

// Pairing is a Dokploy item and the part it fills; ServiceID nil means it
// stays behind.
type Pairing struct {
	ItemKey   string     `json:"itemKey"`
	ItemName  string     `json:"itemName"`
	ItemKind  string     `json:"itemKind"`
	ServiceID *uuid.UUID `json:"serviceId"`
	Part      string     `json:"part"`
}

// AppParts lists the parts of a project's production environment (its
// first, for an app Add an app made).
func AppParts(ctx context.Context, q dbq.Querier, ws, project uuid.UUID) ([]AppPart, error) {
	rows, err := q.Query(ctx, `select s.id, s.name, s.kind, coalesce(s.settings -> 'database' ->> 'engine', '')
		from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and e.project_id = $2
		  and e.id = (select id from environments where project_id = $2 order by created_at limit 1)
		order by s.created_at, s.name`, ws, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AppPart, error) {
		var p AppPart
		return p, r.Scan(&p.ServiceID, &p.Name, &p.Kind, &p.Engine)
	})
}

// takes reports whether a part can hold a Dokploy item: a PostgreSQL or a
// Redis into the database of its engine, an application into an app part.
// A Compose stack is never paired: the importer cannot switch stacks.
func takes(p AppPart, it Item) bool {
	switch it.Kind {
	case "postgres", "redis":
		return p.Kind == "database" && p.Engine == it.Kind
	case "application":
		return p.Kind == "app"
	}
	return false
}

// pairable is whether an item can be paired with anything.
func pairable(it Item) bool {
	return it.Kind == "postgres" || it.Kind == "redis" || it.Kind == "application"
}

// closeness scores how alike two names are: a shared word counts, and one
// name inside the other counts most ("telema-web" and "web").
func closeness(item, part string) int {
	a, b := strings.ToLower(item), strings.ToLower(part)
	score := 0
	if strings.Contains(a, b) || strings.Contains(b, a) {
		score += 10
	}
	for _, w := range strings.FieldsFunc(a, func(r rune) bool { return r == '-' || r == '_' || r == ' ' }) {
		if len(w) > 2 && strings.Contains(b, w) {
			score++
		}
	}
	return score
}

// Match proposes a part for each Dokploy item: one of the kind it can fill,
// the closest by name, each part once.
func Match(rep Report, parts []AppPart) []Pairing {
	used := map[uuid.UUID]bool{}
	var out []Pairing
	for _, it := range rep.Items {
		p := Pairing{ItemKey: it.Key, ItemName: it.Name, ItemKind: it.Kind}
		if pairable(it) {
			best, bestScore := -1, -1
			for i, part := range parts {
				if used[part.ServiceID] || !takes(part, it) {
					continue
				}
				if s := closeness(it.Name, part.Name); s > bestScore {
					best, bestScore = i, s
				}
			}
			if best >= 0 {
				id := parts[best].ServiceID
				p.ServiceID, p.Part = &id, parts[best].Name
				used[id] = true
			}
		}
		out = append(out, p)
	}
	return out
}

// intoTarget is the server a move into an app copies to: the app's own. A
// different one given is refused.
func intoTarget(ctx context.Context, q dbq.Querier, ws, project, given uuid.UUID) (uuid.UUID, error) {
	var server uuid.UUID
	var name string
	err := q.QueryRow(ctx, `select v.id, v.name from environments e join servers v on v.id = e.server_id
		where e.workspace_id = $1 and e.project_id = $2 order by e.created_at limit 1`, ws, project).Scan(&server, &name)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, actions.Invalid("That app has no environment to fill.")
	}
	if err != nil {
		return uuid.Nil, err
	}
	if given != uuid.Nil && given != server {
		return uuid.Nil, actions.Invalid("The app runs on " + name + ", so its data is copied there.")
	}
	return server, nil
}

// attachTo stores the move's report with each item paired as chosen (item
// key to service id; "" or absent: it stays behind), and makes the app the
// move's project, so copy and switch fill its parts.
func attachTo(ctx context.Context, tx pgx.Tx, box *secrets.Box, m Move, rep Report, choice map[string]string) error {
	if m.IntoProjectID == nil {
		return actions.Invalid("This move makes a project of its own; it does not fill an app.")
	}
	var open bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from import_moves where workspace_id = $1 and project_id = $2 and id <> $3
		and state in ('copying', 'done', 'finished'))`, m.WorkspaceID, *m.IntoProjectID, m.ID).Scan(&open); err != nil {
		return err
	}
	if open {
		return actions.Invalid("Another move already fills this app. Finish or cancel it first.")
	}
	parts, err := AppParts(ctx, tx, m.WorkspaceID, *m.IntoProjectID)
	if err != nil {
		return err
	}
	byID := map[uuid.UUID]AppPart{}
	for _, p := range parts {
		byID[p.ServiceID] = p
	}
	items := map[string]Item{}
	for _, it := range rep.Items {
		items[it.Key] = it
	}
	taken := map[uuid.UUID]string{}
	pairs := map[string]uuid.UUID{}
	for key, raw := range choice {
		if raw == "" {
			continue
		}
		it, ok := items[key]
		id, err := uuid.Parse(raw)
		part, known := byID[id]
		if !ok || err != nil || !known {
			return actions.Invalid("A pairing names something that is not in the report or the app. Read the report again.")
		}
		if !takes(part, it) {
			return actions.Invalid(fmt.Sprintf("%s cannot take %s: pair a %s with a part of its kind.", part.Name, it.Name, it.Kind))
		}
		if other, dup := taken[id]; dup {
			return actions.Invalid(fmt.Sprintf("%s takes one item; %s and %s are both paired with it.", part.Name, other, it.Name))
		}
		taken[id] = it.Name
		pairs[key] = id
	}
	if err := storeReport(ctx, tx, box, m.ID, rep); err != nil {
		return err
	}
	for _, it := range rep.Items {
		id, ok := pairs[it.Key]
		if !ok {
			if _, err := tx.Exec(ctx, `update import_items set state = 'stays', note = $3 where move_id = $1 and key = $2`,
				m.ID, it.Key, "Left behind: the app has its own."); err != nil {
				return err
			}
			continue
		}
		// An application paired with a part built from its repository
		// copies nothing: the part builds its own image.
		b := it.Becomes
		b.FromLastBuild, b.Image, b.Tag = false, "", ""
		b.Password, b.ComposeFile, b.Vars, b.Files = "", "", nil, nil
		raw, err := json.Marshal(b)
		if err != nil {
			return err
		}
		set := `update import_items set service_id = $3 where move_id = $1 and key = $2`
		args := []any{m.ID, it.Key, id}
		if it.Kind == "application" {
			set = `update import_items set service_id = $3, becomes = $4 where move_id = $1 and key = $2`
			args = append(args, raw)
		}
		if _, err := tx.Exec(ctx, set, args...); err != nil {
			return err
		}
	}
	_, err = tx.Exec(ctx, `update import_moves set project_id = $2 where id = $1`, m.ID, *m.IntoProjectID)
	return err
}
