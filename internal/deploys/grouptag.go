package deploys

import (
	"context"

	"github.com/google/uuid"

	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/actions"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/db"
	"github.com/Krafty-Sprouts-Media-LLC/Stackstead/internal/services"
)

// takesTag says which parts of a deploy take the tag it was asked for
// (#2063). A deploy group can hold a ready-made part (ClickHouse, MinIO)
// beside the images the app's CI builds, and that tag is only theirs: the
// ready-made part keeps the tag it runs. The app's own images are those kept
// where the group's image repository is; without one, those of the owner of
// the app's Git repository; without that either, those that are not software
// Stackstead knows. A group where no part is told apart as the app's own
// gives the tag to every part, and so does a part in no group.
func (e *Engine) takesTag(ctx context.Context, q db.Querier, svcs []services.Service) (func(id uuid.UUID, image string) bool, error) {
	rules := map[uuid.UUID]func(string) bool{}
	groupOf := map[uuid.UUID]uuid.UUID{}
	for _, s := range svcs {
		if s.GroupID == nil {
			continue
		}
		groupOf[s.ID] = *s.GroupID
		if _, done := rules[*s.GroupID]; done {
			continue
		}
		own, err := e.ownImages(ctx, q, s)
		if err != nil {
			return nil, err
		}
		rules[*s.GroupID] = own
	}
	return func(id uuid.UUID, image string) bool {
		own := rules[groupOf[id]]
		return own == nil || own(image)
	}, nil
}

// ownImages is the first rule that finds an image of the app's own in s's
// deploy group, or nil when none does. The whole group is read, not only the
// parts deployed: a retry can hold the ready-made part alone.
func (e *Engine) ownImages(ctx context.Context, q db.Querier, s services.Service) (func(image string) bool, error) {
	members, err := services.InGroup(ctx, q, s.WorkspaceID, *s.GroupID)
	if err != nil {
		return nil, err
	}
	g, err := services.GetGroup(ctx, q, actions.Actor{Kind: actions.ActorSystem}, s.WorkspaceID, *s.GroupID)
	if err != nil {
		return nil, err
	}
	var repo string
	if err := q.QueryRow(ctx, `select coalesce(
		(select r.full_name from projects p join github_repositories r on r.repo_id = p.build_repo_id where p.id = $1 limit 1),
		(select s.source -> 'git' ->> 'fullName' from services s join environments e on e.id = s.environment_id
			where e.project_id = $1 and coalesce(s.source -> 'git' ->> 'fullName', '') <> '' order by s.created_at limit 1), '')`, s.ProjectID).Scan(&repo); err != nil {
		return nil, err
	}
	var rules []func(string) bool
	if g.ImageRepo != "" {
		rules = append(rules, func(image string) bool { return services.SameOwner(image, g.ImageRepo) })
	}
	if repo != "" {
		rules = append(rules, func(image string) bool { return services.OwnImage(image, repo) })
	}
	if e.d.AppImage != nil {
		rules = append(rules, e.d.AppImage)
	}
	for _, own := range rules {
		for _, m := range members {
			if m.Image != "" && own(m.Image) {
				return own, nil
			}
		}
	}
	return nil, nil
}
