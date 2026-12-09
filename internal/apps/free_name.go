package apps

import (
	"context"
	"strconv"
	"strings"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
)

// FreeName is name if no app in the workspace has it (names are unique in a
// workspace, ignoring case: the projects_name index), else the first of
// name-2, name-3 and so on that is free, so Add an app does not fail on
// create when the repository's name is taken (#1611).
func FreeName(ctx context.Context, q db.Querier, ws uuid.UUID, name string) (string, error) {
	if name == "" {
		return name, nil
	}
	rows, err := q.Query(ctx, `select lower(name) from projects where workspace_id = $1 and lower(name) like lower($2) || '%'`, ws, name)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	taken := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return "", err
		}
		taken[n] = true
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	if !taken[strings.ToLower(name)] {
		return name, nil
	}
	for i := 2; ; i++ {
		c := name + "-" + strconv.Itoa(i)
		if !taken[strings.ToLower(c)] {
			return c, nil
		}
	}
}
