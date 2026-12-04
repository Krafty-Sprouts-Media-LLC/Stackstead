package domains

// Address labels (#1351): every Stackstead address name in a workspace is
// one row of address_labels, so no two parts answer at one. A part's own
// label is given when it is first shown and kept while it still fits its
// copy (bare for the copy marked production, else -<copy>): another app's
// move, a new part or a removed kept address never changes it. Only the
// part's own copy changing place (its app's move) gives it a new one.

import (
	"context"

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

// holderFits, in SQL over a (address_labels) joined to its part h, h's
// environment e and project p, is true while a's label is one h may have
// as its own now: a label that no longer fits (its copy changed place out
// of band) holds nothing.
const holderFits = `(a.label = h.name || ` + copySuffix + ` or a.label = h.name || '-' || right(p.id::text, 6) || ` + copySuffix + `)`

const copySuffix = `(case when e.id is not distinct from p.production_env_id then '' else '-' || e.name end)`

// labelTaken tells whether label is held by a part other than s: a kept
// label always, an own one while it still fits. release are parts whose own
// labels are about to be given up (a move), so they hold nothing.
func labelTaken(ctx context.Context, q db.Querier, s services.Service, label string, release []uuid.UUID) bool {
	if release == nil {
		release = []uuid.UUID{}
	}
	var taken bool
	_ = q.QueryRow(ctx, `select exists (
		select 1 from address_labels a join services h on h.id = a.service_id
		join environments e on e.id = h.environment_id join projects p on p.id = e.project_id
		where a.workspace_id = $1 and a.label = $2 and a.service_id <> $3
		  and (a.kept or (`+holderFits+` and not a.service_id = any($4))))`,
		s.WorkspaceID, label, s.ID, release).Scan(&taken)
	return taken
}

// ownLabel is s's own label as stored, or "".
func ownLabel(ctx context.Context, q db.Querier, s services.Service) string {
	var l string
	_ = q.QueryRow(ctx, `select label from address_labels where workspace_id = $1 and service_id = $2 and not kept`, s.WorkspaceID, s.ID).Scan(&l)
	return l
}

// planLabel is the label s would have in the copy place slot, without
// giving it: its stored one while it fits, else its name if free, else its
// name and short id. claimed are labels already given in the same plan.
func planLabel(ctx context.Context, q db.Querier, s services.Service, slot string, release []uuid.UUID, claimed map[string]bool) string {
	sfx := suffix(slot)
	if own := ownLabel(ctx, q, s); own != "" && !uuidIn(s.ID, release) && (own == s.Name+sfx || own == withID(s)+sfx) {
		return own
	}
	if plain := s.Name + sfx; !claimed[plain] && !labelTaken(ctx, q, s, plain, release) {
		return plain
	}
	return withID(s) + sfx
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
// longer fits gives it up. It says whether s holds it now.
func giveLabel(ctx context.Context, q db.Querier, s services.Service, label string) bool {
	_, _ = q.Exec(ctx, `delete from address_labels where workspace_id = $1 and service_id = $2 and (not kept or label = $3)`, s.WorkspaceID, s.ID, label)
	_, _ = q.Exec(ctx, `delete from address_labels a using services h, environments e, projects p
		where a.workspace_id = $1 and a.label = $2 and not a.kept and h.id = a.service_id and e.id = h.environment_id and p.id = e.project_id
		  and not `+holderFits, s.WorkspaceID, label)
	_, _ = q.Exec(ctx, `insert into address_labels (workspace_id, label, service_id) values ($1, $2, $3) on conflict do nothing`, s.WorkspaceID, label, s.ID)
	var holder uuid.UUID
	_ = q.QueryRow(ctx, `select service_id from address_labels where workspace_id = $1 and label = $2`, s.WorkspaceID, label).Scan(&holder)
	return holder == s.ID
}

// temporaryLabel is the name part of s's temporary address in the copy
// place slot (copyKey, s's own now), less the copy: its name, or its name
// and project short id when another part holds the plain one. It gives s
// that label if s has none that fits yet.
func temporaryLabel(ctx context.Context, q db.Querier, s services.Service, slot string) string {
	sfx := suffix(slot)
	label := planLabel(ctx, q, s, slot, nil, nil)
	if ownLabel(ctx, q, s) != label && !giveLabel(ctx, q, s, label) && label == s.Name+sfx {
		// Another part took the plain one meanwhile.
		label = withID(s) + sfx
		giveLabel(ctx, q, s, label)
	}
	if label == s.Name+sfx {
		return s.Name
	}
	return withID(s)
}

// TakenLabels are every address label of the workspace, each app part's
// given first, so a new app's page can say which of its parts' names are
// taken (#1005).
func TakenLabels(ctx context.Context, q db.Querier, ws uuid.UUID) ([]string, error) {
	rows, err := q.Query(ctx, `select s.id from services s where s.workspace_id = $1 and s.kind = 'app'
		and not exists (select 1 from address_labels a where a.service_id = s.id and not a.kept) order by s.created_at, s.id`, ws)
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
