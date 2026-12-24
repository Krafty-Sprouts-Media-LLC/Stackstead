package domains

// Address labels (#1351): every Stackstead address name in a workspace is
// one row of address_labels, so no two parts answer at one. A part's own
// label is given when it is first shown and kept while it still fits its
// copy (bare for the copy marked production, else -<copy>): another app's
// move, a new part or a removed kept address never changes it. Only the
// part's own copy changing place (its app's move) gives it a new one.

import (
	"context"
	"slices"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// suffix is a copy's part of a label: "" for the marked copy, else -<copy>.
func suffix(slot string) string {
	if slot == "" {
		return ""
	}
	return "-" + slot
}

// withID is s's name with its project's short id (web-4d728f).
func withID(s services.Service) string {
	pid := s.ProjectID.String()
	return s.Name + "-" + pid[len(pid)-6:]
}

// withPartID is s's name with its own short id (web-1a2b3c4d), for when
// the project's is held too (a kept address of another copy).
func withPartID(s services.Service) string {
	id := s.ID.String()
	return s.Name + "-" + id[len(id)-8:]
}

// labelForms are the labels s may have in the copy place slot, in the
// order they are given.
func labelForms(s services.Service, slot string) []string {
	sfx := suffix(slot)
	return []string{s.Name + sfx, withID(s) + sfx, withPartID(s) + sfx}
}

// holderFits, in SQL over a (address_labels) joined to its part h, h's
// environment e and project p, is true while a's label is one h may have
// as its own now: a label that no longer fits (its copy changed place out
// of band) holds nothing.
// A part with no port, or a scheduled job, has no address, so it holds no
// name (owner's review of #1370).
var holderFits = `(` + addressedSQL + ` and (a.label = h.name || ` + copySuffix + ` or a.label = h.name || '-' || right(p.id::text, 6) || ` + copySuffix +
	` or a.label = h.name || '-' || right(h.id::text, 8) || ` + copySuffix + `))`

// hasAddress says whether s has a Stackstead address: an app part with a port
// that is not a scheduled job, in what runs or in what is saved. A port
// taken away or a schedule set, and not deployed, leaves what runs its
// address (#1763); one just given shows its address before the deploy.
func hasAddress(s services.Service) bool {
	has := func(st *services.Settings) bool { return st != nil && st.Port > 0 && st.Schedule == "" }
	return s.Kind == services.KindApp && (has(&s.Settings) || has(s.LiveSettings))
}

// addressedIn is hasAddress in SQL, over the services row named part.
func addressedIn(part string) string {
	has := func(col string) string {
		col = part + "." + col
		return `(coalesce((` + col + `->>'port')::int, 0) > 0 and coalesce(` + col + `->>'schedule', '') = '')`
	}
	return `(` + part + `.kind = 'app' and (` + has("settings") + ` or ` + has("live_settings") + `))`
}

// addressedSQL is addressedIn for a part h.
var addressedSQL = addressedIn("h")

const copySuffix = `(case when e.id is not distinct from p.production_env_id then '' else '-' || e.name end)`

// labelTaken tells whether label is held by a part other than s: a kept
// label always, an own one while it still fits. release are parts whose own
// labels are about to be given up (a move), so they hold nothing. A plain
// name is also taken while an older app's part, with an address and no name
// yet, would have it: names go oldest app first, however the parts happen
// to be shown (owner's review of #1370).
func labelTaken(ctx context.Context, q db.Querier, s services.Service, label string, release []uuid.UUID) bool {
	if release == nil {
		release = []uuid.UUID{}
	}
	var taken bool
	_ = q.QueryRow(ctx, `select exists (
		select 1 from address_labels a join services h on h.id = a.service_id
		join environments e on e.id = h.environment_id join projects p on p.id = e.project_id
		where a.workspace_id = $1 and a.label = $2 and a.service_id <> $3
		  and (a.kept or (`+holderFits+` and not a.service_id = any($4)))
	) or exists (
		select 1 from services h join environments e on e.id = h.environment_id join projects p on p.id = e.project_id
		where h.workspace_id = $1 and h.id <> $3 and `+addressedSQL+` and h.name || `+copySuffix+` = $2
		  and (p.created_at, p.id) < (select created_at, id from projects where id = $5)
		  and not exists (select 1 from address_labels a where a.service_id = h.id and not a.kept and `+holderFits+`))`,
		s.WorkspaceID, label, s.ID, release, s.ProjectID).Scan(&taken)
	return taken
}

// ownLabel is s's own label as stored, or "".
func ownLabel(ctx context.Context, q db.Querier, s services.Service) string {
	var l string
	_ = q.QueryRow(ctx, `select label from address_labels where workspace_id = $1 and service_id = $2 and not kept`, s.WorkspaceID, s.ID).Scan(&l)
	return l
}

// planLabel is the label s would have in the copy place slot, without
// giving it: its stored one while it fits, else the first of its forms
// (labelForms) no other part holds. claimed are labels already given in the
// same plan.
// It is "" when every form is held: s then has no address, and never one
// another part holds (owner's review of #1370).
func planLabel(ctx context.Context, q db.Querier, s services.Service, slot string, release []uuid.UUID, claimed map[string]bool) string {
	forms := labelForms(s, slot)
	if own := ownLabel(ctx, q, s); own != "" && !uuidIn(s.ID, release) && slices.Contains(forms, own) {
		return own
	}
	for _, l := range forms {
		if !claimed[l] && !labelTaken(ctx, q, s, l, release) {
			return l
		}
	}
	return ""
}

func uuidIn(id uuid.UUID, ids []uuid.UUID) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

// giveLabel stores label as s's own: its old own label goes, a kept label
// of its own with that name becomes its own, and a holder whose label no
// longer fits gives it up. It says whether s holds it now. It runs in its
// own (sub)transaction, so a failure never aborts a caller's transaction.
func giveLabel(ctx context.Context, q db.Querier, s services.Service, label string) bool {
	b, ok := q.(interface {
		Begin(context.Context) (pgx.Tx, error)
	})
	if !ok {
		return false
	}
	tx, err := b.Begin(ctx)
	if err != nil {
		return false
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `delete from address_labels where workspace_id = $1 and service_id = $2 and (not kept or label = $3)`, s.WorkspaceID, s.ID, label); err != nil {
		return false
	}
	if _, err := tx.Exec(ctx, `delete from address_labels a using services h, environments e, projects p
		where a.workspace_id = $1 and a.label = $2 and not a.kept and h.id = a.service_id and e.id = h.environment_id and p.id = e.project_id
		  and not `+holderFits, s.WorkspaceID, label); err != nil {
		return false
	}
	tag, err := tx.Exec(ctx, `insert into address_labels (workspace_id, label, service_id) values ($1, $2, $3) on conflict do nothing`, s.WorkspaceID, label, s.ID)
	if err != nil || tag.RowsAffected() != 1 {
		return false
	}
	return tx.Commit(ctx) == nil
}

// temporaryLabel is the name part of s's temporary address in the copy
// place slot (copyKey, s's own now), less the copy: its name, or its name
// with its project's (or its own) short id when another part holds the
// plain one. It gives s that label if s has none that fits yet; when that
// cannot be stored now, the address shown is the one it would be given.
// ok is false only when every form is held: s then has no name of its
// own. A label that could not be stored just now is still the one shown,
// and is tried again the next time.
func temporaryLabel(ctx context.Context, q db.Querier, s services.Service, slot string) (base string, ok bool) {
	label := planLabel(ctx, q, s, slot, nil, nil)
	if label == "" {
		return "", false
	}
	if ownLabel(ctx, q, s) != label && !giveLabel(ctx, q, s, label) {
		// Another part may have taken it meanwhile: once more, from what
		// is held now.
		again := planLabel(ctx, q, s, slot, nil, nil)
		if again == "" {
			return "", false
		}
		giveLabel(ctx, q, s, again)
		label = again
	}
	return strings.TrimSuffix(label, suffix(slot)), true
}

// TakenLabels are every address label of the workspace, each app part's
// given first, so a new app's page can say which of its parts' names are
// taken (#1005).
func TakenLabels(ctx context.Context, q db.Querier, ws uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `select h.id from services h join environments e on e.id = h.environment_id join projects p on p.id = e.project_id
		where h.workspace_id = $1 and `+addressedSQL+`
		and not exists (select 1 from address_labels a where a.service_id = h.id and not a.kept) order by p.created_at, p.id, h.created_at, h.id`, ws)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	for _, id := range ids {
		s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, id)
		if err != nil {
			continue
		}
		slot, _, _ := where(ctx, q, s)
		temporaryLabel(ctx, q, s, slot)
	}
	rows, err = q.Query(ctx, `select label from address_labels where workspace_id = $1 order by 1`, ws)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}
