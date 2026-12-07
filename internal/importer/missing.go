package importer

import (
	"context"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	dbq "github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// Automatic gives a part the variables Stackstead fills in at its deploy
// (a linked database's address, its public address, PORT and the rest).
type Automatic func(ctx context.Context, q dbq.Querier, s services.Service) (map[string]variables.Automatic, error)

// dokployNames are the variable names Dokploy gives the project's apps and
// stacks, the vault's included, each once, in the report's order.
func dokployNames(rep Report) []string {
	var out []string
	add := func(n string) {
		if n != "" && !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	for _, it := range rep.Items {
		switch it.Kind {
		case "application", "compose":
			for _, v := range it.Becomes.Vars {
				add(v.Name)
			}
		case "variable":
			add(it.Name)
		}
	}
	return out
}

// MissingVariables names the variables Dokploy has that the app a move
// fills does not (#440): set on any of its parts or for its whole
// environment, or filled in by Stackstead at a deploy. Names only: no value
// is read or returned.
func MissingVariables(ctx context.Context, q dbq.Querier, auto Automatic, ws, project uuid.UUID, rep Report) ([]string, error) {
	want := dokployNames(rep)
	if len(want) == 0 {
		return []string{}, nil
	}
	rows, err := q.Query(ctx, `select distinct v.name from variables v
		join projects p on p.production_env_id = v.environment_id and p.id = $2
		where v.workspace_id = $1 and v.next is not null`, ws, project)
	if err != nil {
		return nil, err
	}
	names, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, err
	}
	has := map[string]bool{}
	for _, n := range names {
		has[n] = true
	}
	if auto != nil {
		parts, err := AppParts(ctx, q, ws, project)
		if err != nil {
			return nil, err
		}
		for _, p := range parts {
			s, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, ws, p.ServiceID)
			if err != nil {
				return nil, err
			}
			// What a part cannot work out now (a linked database's
			// password unreadable) is not counted, rather than holding the
			// pairing up: the list is a reminder, not a check.
			filled, err := auto(ctx, q, s)
			if err != nil {
				continue
			}
			for n := range filled {
				has[n] = true
			}
		}
	}
	out := []string{}
	for _, n := range want {
		if !has[n] {
			out = append(out, n)
		}
	}
	return out, nil
}
