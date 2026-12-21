package databases

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// linkKey is the name a linked database's address takes in a part: the
// plain base (DATABASE_URL, REDIS_URL) for the first of its kind, and the
// database's name as a suffix for the others (DATABASE_URL_ANALYTICS).
// Automatic and VariableNames both use it, so the read says what a deploy
// fills in.
func linkKey(seen map[string]bool, base, dbName string) string {
	if !seen[base] {
		return base
	}
	return base + "_" + strings.ToUpper(strings.ReplaceAll(dbName, "-", "_"))
}

// baseVariable is the variable an engine's address goes in, or "" for an
// engine that gives none.
func baseVariable(engine string) string {
	switch engine {
	case Postgres, MariaDB, MySQL:
		return "DATABASE_URL"
	case Redis, Valkey:
		return "REDIS_URL"
	case ClickHouse:
		return "CLICKHOUSE_URL"
	}
	return ""
}

// VariableNames is, for each database linked to a part, the variable its
// address goes in at the part's next deploy: the names Automatic gives, in
// its order, without reading any value.
func VariableNames(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID) (map[uuid.UUID]string, error) {
	rows, err := q.Query(ctx, `select d.id from database_links l join services d on d.id = l.database_id
		where l.service_id = $1 and d.workspace_id = $2 order by l.created_at, d.name`, serviceID, wsID)
	if err != nil {
		return nil, err
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[uuid.UUID])
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]string{}
	seen := map[string]bool{}
	for _, id := range ids {
		d, err := services.Get(ctx, q, actions.Actor{Kind: actions.ActorSystem}, wsID, id)
		if err != nil {
			continue
		}
		ds, err := Of(d)
		if err != nil {
			continue
		}
		base := baseVariable(ds.Engine)
		if base == "" {
			continue
		}
		key := linkKey(seen, base, d.Name)
		seen[base] = true
		seen[key] = true
		out[id] = key
	}
	return out, nil
}

// Link is a part a database is linked to (#115).
type Link struct {
	ServiceID uuid.UUID `json:"serviceId"`
	Name      string    `json:"name"`
	// Variable is the name the database's address goes in at the part's
	// next deploy; Plain says it is the unsuffixed one (DATABASE_URL).
	Variable string `json:"variable"`
	Plain    bool   `json:"plain"`
	// Deployed says the part has deployed since the link was made, so the
	// link reaches the running part; until then it changes nothing live.
	// Live says the part's last deploy gave it Variable: false as well when
	// the name changed since (another database was linked or unlinked).
	Deployed bool      `json:"deployed"`
	Live     bool      `json:"live"`
	LinkedAt time.Time `json:"linkedAt"`
	// Databases are the MariaDB or MySQL databases the part's user is
	// granted on, the first the one its address names; none until its user
	// is recorded (#2010).
	Databases []string `json:"databases"`
}

// Linked returns the parts a database is linked to, by name. The caller has
// already checked the person may see the database.
func Linked(ctx context.Context, q db.Querier, wsID, dbID uuid.UUID) ([]Link, error) {
	rows, err := q.Query(ctx, `select l.service_id, s.name, l.created_at, l.databases from database_links l join services s on s.id = l.service_id
		where l.database_id = $1 and s.workspace_id = $2 and s.restore_of is null order by lower(s.name)`, dbID, wsID)
	if err != nil {
		return nil, err
	}
	links, err := pgx.CollectRows(rows, func(r pgx.CollectableRow) (Link, error) {
		var l Link
		err := r.Scan(&l.ServiceID, &l.Name, &l.LinkedAt, &l.Databases)
		if l.Databases == nil {
			l.Databases = []string{}
		}
		return l, err
	})
	if err != nil {
		return nil, err
	}
	out := []Link{}
	for _, l := range links {
		names, err := VariableNames(ctx, q, wsID, l.ServiceID)
		if err != nil {
			return nil, err
		}
		v, ok := names[dbID]
		if !ok {
			continue // an engine that gives no address
		}
		l.Variable = v
		l.Plain = v == "DATABASE_URL" || v == "REDIS_URL"
		if l.Deployed, l.Live, err = deployedWith(ctx, q, wsID, l.ServiceID, v, l.LinkedAt); err != nil {
			return nil, err
		}
		out = append(out, l)
	}
	return out, nil
}

// deployedWith reports whether a part's last deploy that worked came after
// the link, and whether it filled in variable. A deploy from before 1.6.1
// names none: there it counts as filled when it came after the link.
func deployedWith(ctx context.Context, q db.Querier, wsID, serviceID uuid.UUID, variable string, linked time.Time) (since, live bool, err error) {
	var auto []byte
	var at time.Time
	err = q.QueryRow(ctx, `select d.snapshot->($2::text)->'automatic', d.created_at from deployments d
		where d.workspace_id = $1 and d.status = 'succeeded' and $2::uuid = any(d.service_ids)
		order by d.created_at desc limit 1`, wsID, serviceID).Scan(&auto, &at)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, false, nil
	}
	if err != nil {
		return false, false, err
	}
	since = at.After(linked)
	var names []string
	if len(auto) == 0 || string(auto) == "null" || json.Unmarshal(auto, &names) != nil {
		return since, since, nil
	}
	return since, slices.Contains(names, variable), nil
}
