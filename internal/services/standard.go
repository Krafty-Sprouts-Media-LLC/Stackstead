package services

// The variables every app part gets under the app standard
// (docs/superpowers/specs/2026-11-22-app-standard-design.md, section 5): the
// port to listen on, and who and what it is, so apps can rely on them and
// Stackstead's logs and the app's own say the same names. A variable set
// in Stackstead with the same name still wins.

import (
	"context"
	"strconv"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/variables"
)

// StandardVariables are PORT (when the part has one), STACKSTEAD_APP,
// STACKSTEAD_PART and STACKSTEAD_ENVIRONMENT. A database gets none.
func StandardVariables(ctx context.Context, q db.Querier, s Service) (map[string]variables.Automatic, error) {
	if s.Kind == "database" {
		return nil, nil
	}
	var project, env string
	if err := q.QueryRow(ctx, `select p.name, e.name from environments e join projects p on p.id = e.project_id where e.id = $1`,
		s.EnvironmentID).Scan(&project, &env); err != nil {
		return nil, err
	}
	out := map[string]variables.Automatic{
		"STACKSTEAD_APP":         {Value: project},
		"STACKSTEAD_PART":        {Value: s.Name},
		"STACKSTEAD_ENVIRONMENT": {Value: env},
	}
	if s.Settings.Port > 0 {
		out["PORT"] = variables.Automatic{Value: strconv.Itoa(s.Settings.Port)}
	}
	return out, nil
}
