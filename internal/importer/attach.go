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
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/databases"
	dbq "github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/secrets"
)

// AppPart is a part of the app a move fills.
type AppPart struct {
	ServiceID uuid.UUID `json:"serviceId"`
	Name      string    `json:"name"`
	Kind      string    `json:"kind"`   // app or database
	Engine    string    `json:"engine"` // postgres or redis, for a database
	// Volumes are the part's volumes by mount path, so a Dokploy volume
	// mounted at the same path fills it.
	Volumes map[string]string `json:"volumes,omitempty"`
}

// Pairing is a Dokploy item and the part it fills; ServiceID nil means it
// stays behind.
type Pairing struct {
	ItemKey   string     `json:"itemKey"`
	ItemName  string     `json:"itemName"`
	ItemKind  string     `json:"itemKind"`
	ServiceID *uuid.UUID `json:"serviceId"`
	Part      string     `json:"part"`
	// Of is, for a schedule, the item key of the Dokploy app or stack it
	// runs in; "" for one that runs on the Dokploy server itself (#440).
	Of string `json:"of,omitempty"`
}

// AppParts lists the parts of a project's production copy (#1306).
func AppParts(ctx context.Context, q dbq.Querier, ws, project uuid.UUID) ([]AppPart, error) {
	rows, err := q.Query(ctx, `select s.id, s.name, s.kind, coalesce(s.settings -> 'database' ->> 'engine', ''), coalesce(s.settings -> 'volumes', '[]')
		from services s join environments e on e.id = s.environment_id
		where s.workspace_id = $1 and e.project_id = $2
		  and e.id = (select production_env_id from projects where id = $2 and workspace_id = $1)
		order by s.created_at, s.name`, ws, project)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(r pgx.CollectableRow) (AppPart, error) {
		var p AppPart
		var raw []byte
		if err := r.Scan(&p.ServiceID, &p.Name, &p.Kind, &p.Engine, &raw); err != nil {
			return p, err
		}
		var vols []struct{ Name, Path string }
		_ = json.Unmarshal(raw, &vols)
		for _, v := range vols {
			if p.Volumes == nil {
				p.Volumes = map[string]string{}
			}
			p.Volumes[v.Path] = v.Name
		}
		return p, nil
	})
}

// takes reports whether a part can hold a Dokploy item: a PostgreSQL or a
// Redis into the database of its engine, an application into an app part.
// A Compose stack is never paired: the importer cannot switch stacks.
func takes(p AppPart, it Item) bool {
	switch it.Kind {
	case "postgres", "redis":
		// Only a Dokploy database that comes over as one Stackstead runs
		// (not postgis, timescale, a newer version than offered...), of the
		// part's engine: its copy goes into the part's own database.
		return p.Kind == "database" && p.Engine == it.Kind && it.Becomes.Kind == "database" && it.Becomes.Engine == it.Kind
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
		if it.Becomes.Off {
			continue // turned off on Dokploy: nothing of it stops or goes on
		}
		if it.Kind == "schedule" && it.Becomes.Of != "" {
			for _, x := range rep.Items {
				if (x.Kind == "application" || x.Kind == "compose") && x.DokployID == it.Becomes.Of {
					p.Of = x.Key
				}
			}
		}
		if pairable(it) {
			best, bestScore, candidates := -1, -1, 0
			for i, part := range parts {
				if used[part.ServiceID] || !takes(part, it) {
					continue
				}
				candidates++
				if s := closeness(it.Name, part.Name); s > bestScore {
					best, bestScore = i, s
				}
			}
			// With several parts it could fill, a pair needs a name in
			// common; the only part of its kind needs none.
			if candidates > 1 && bestScore <= 0 {
				best = -1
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
		join projects p on p.id = e.project_id and p.production_env_id = e.id
		where e.workspace_id = $1 and e.project_id = $2`, ws, project).Scan(&server, &name)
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
// missing names the variables Dokploy has that the app does not
// (MissingVariables); the report keeps them as one line, names only.
func attachTo(ctx context.Context, tx pgx.Tx, box *secrets.Box, m Move, rep Report, choice map[string]string, missing []string) error {
	if m.IntoProjectID == nil {
		return actions.Invalid("This move makes a project of its own; it does not fill an app.")
	}
	// One move fills an app: the app is locked while this one pairs, and any
	// other move already paired with it (copying or not) refuses this one.
	if _, err := tx.Exec(ctx, `select 1 from projects where id = $1 for update`, *m.IntoProjectID); err != nil {
		return err
	}
	var open bool
	if err := tx.QueryRow(ctx, `select exists (select 1 from import_moves where workspace_id = $1 and project_id = $2 and id <> $3
		and state in ('planned', 'copying', 'done', 'finished'))`, m.WorkspaceID, *m.IntoProjectID, m.ID).Scan(&open); err != nil {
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
	if len(missing) > 0 {
		rep.Items = append(rep.Items, missingItem(missing))
	}
	if err := storeReport(ctx, tx, box, m.ID, rep); err != nil {
		return err
	}
	for _, it := range rep.Items {
		id, ok := pairs[it.Key]
		if !ok {
			note := "Left behind: the app has its own."
			switch {
			case it.Key == missingKey, it.Becomes.Off:
				note = it.Note
			case it.Kind == "schedule":
				switched, ok := switchedApp(it, items, pairs)
				note = scheduleLine(it, switched, ok)
			case it.Kind == "variable":
				note = strings.TrimSpace(it.Note + " The move does not bring it: set it in the app's Variables if it needs it.")
			case it.Note != "":
				note = it.Note + " " + note
			}
			if _, err := tx.Exec(ctx, `update import_items set state = 'stays', note = $3 where move_id = $1 and key = $2`,
				m.ID, it.Key, note); err != nil {
				return err
			}
			continue
		}
		b := it.Becomes
		// A database is reshaped before its first start to take the copy:
		// Dokploy's user and database name (the dump is restored into
		// them, and the app's address follows), its version when newer, and
		// its extensions. Its memory and password stay the app's.
		if it.Kind == "postgres" || it.Kind == "redis" {
			d := databases.Settings{Engine: b.Engine, Extensions: b.Extensions, User: b.User, DBName: b.DBName}
			var cur string
			_ = tx.QueryRow(ctx, `select coalesce(settings -> 'database' ->> 'version', '') from services where id = $1`, id).Scan(&cur)
			d.Version = cur
			if b.Version > cur {
				d.Version = b.Version
			}
			if err := databases.Reshape(ctx, tx, box, m.WorkspaceID, id, d); err != nil {
				return err
			}
		}
		// An application paired with a part built from its repository
		// copies nothing: the part builds its own image. Its volumes fill
		// the part's volumes mounted at the same path; one with no such
		// volume is left behind and said.
		b.FromLastBuild, b.Image, b.Tag = false, "", ""
		b.Password, b.ComposeFile, b.Vars, b.Files = "", "", nil, nil
		var vols []VolumePlan
		var lost []string
		for _, v := range b.Volumes {
			if name, ok := byID[id].Volumes[v.MountPath]; ok {
				v.Name = name
				vols = append(vols, v)
			} else {
				lost = append(lost, v.MountPath)
			}
		}
		b.Volumes = vols
		if len(lost) > 0 {
			if _, err := tx.Exec(ctx, `update import_items set note = note || $3 where move_id = $1 and key = $2`, m.ID, it.Key,
				" Not copied: "+strings.Join(lost, ", ")+" (the part mounts no volume there)."); err != nil {
				return err
			}
		}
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

// missingKey is the report's line for the variables the app does not have.
const missingKey = "variables:missing"

// missingItem is the report's line naming the variables Dokploy has that the
// app does not (#440). Their values are never copied or shown.
func missingItem(names []string) Item {
	return Item{Key: missingKey, Kind: "variable", Name: "Variables only Dokploy has", Grade: Stays,
		Note: "Dokploy has " + strings.Join(names, ", ") + ", which the app does not. Their values are not copied: set the ones the app needs in its Variables before the switch."}
}

// switchedApp is the Dokploy app a schedule runs in, and whether the move
// switches it: paired with a part of the app, so it stops on Dokploy at the
// switch. A server's schedule runs in none; a Compose stack is never
// switched.
func switchedApp(sch Item, items map[string]Item, pairs map[string]uuid.UUID) (string, bool) {
	if sch.Becomes.Of == "" {
		return "", false
	}
	app, ok := items["application:"+sch.Becomes.Of]
	if !ok {
		return "", false
	}
	_, paired := pairs[app.Key]
	return app.Name, paired
}

// scheduleLine is a Dokploy schedule's line in a move into an app (#440).
// The move never turns a schedule off on Dokploy and does not make it
// again here. One in an app the switch stops keeps firing there against a
// stopped app, so its runs fail; any other (a server's, a Compose stack's,
// an app left unpaired) keeps running on Dokploy as before.
func scheduleLine(it Item, app string, switched bool) string {
	ran := ""
	if it.Becomes.Schedule != "" {
		ran = "It runs " + it.Becomes.Command + " at " + it.Becomes.Schedule + " UTC on Dokploy. "
	} else if it.Note != "" {
		ran = it.Note + " "
	}
	if switched {
		return ran + ScheduleFails(app)
	}
	return ran + ScheduleKeepsRunning
}

// ScheduleFails and ScheduleKeepsRunning are the words for a schedule; the
// pairing screen and the guide say the same.
func ScheduleFails(app string) string {
	return "Its runs on Dokploy fail once " + app + " stops there at the switch: remove it on Dokploy and add it here, as a scheduled part or in the app's own scheduler with a check-in."
}

// ScheduleKeepsRunning is the words for any other schedule; see ScheduleFails.
const ScheduleKeepsRunning = "It keeps running on Dokploy: the move does not stop it."
