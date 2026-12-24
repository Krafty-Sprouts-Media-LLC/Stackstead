-- #2185 Build on GitHub: the app's short name as it was when its images moved
-- to GitHub. The workflow's file and the images are named with it, and a
-- deploy call finds its app by it. The app's own short name follows its name
-- (00038), so a rename must not change this one. Null while the app builds on
-- its server.

-- +goose Up
alter table projects add column build_slug text;

-- An app renamed since keeps the name its images carry
-- (ghcr.io/<owner>/<app>/<part>).
update projects p set build_slug = coalesce((
    select split_part(s.image, '/', 3) from services s join environments e on e.id = s.environment_id
    where e.project_id = p.id and s.image like 'ghcr.io/%/%/%'
      and coalesce(s.source -> 'git' ->> 'fullName', '') <> ''
      and split_part(s.image, '/', 2) = lower(split_part(s.source -> 'git' ->> 'fullName', '/', 1))
    order by (e.id = p.production_env_id) desc nulls last, s.created_at limit 1), p.slug)
where p.build_where = 'github';

-- +goose Down
alter table projects drop column if exists build_slug;
