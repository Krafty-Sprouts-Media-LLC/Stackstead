-- Review of #1221: what Add an app saved for the whole environment of an app
-- it made is read only by the parts it made, as Add an app now saves it. A
-- part added beside them later (New service, a cron) no longer reads it, so
-- it is never held for BETTER_AUTH_URL=${PUBLIC_URL} it does not use.
--
-- Add an app made the project, its environment, its parts and these values
-- in one transaction: the environment and the parts share the project's
-- created_at, and each value's id (version 7) was made within moments of it.
-- A value the person added later, a part's own value, a value already
-- limited, and a value staged for removal are left as they are.

-- +goose Up
with apps as (
    select p.created_at, e.id as env_id
    from projects p
    join environments e on e.project_id = p.id and e.created_at = p.created_at
    where exists (select 1 from activity a where a.action = 'app.create' and a.target_kind = 'project' and a.target_id = p.id::text)
), parts as (
    select a.env_id, a.created_at, jsonb_agg(s.id::text order by s.name) as ids
    from apps a
    join services s on s.environment_id = a.env_id and s.kind = 'app' and s.created_at = a.created_at
    group by a.env_id, a.created_at
), made as (
    select v.id, pt.ids
    from variables v
    join parts pt on pt.env_id = v.environment_id
    where v.service_id is null
      and v.next is not null
      and not v.next ? 'limitedTo'
      and to_timestamp(('x' || lpad(substr(replace(v.id::text, '-', ''), 1, 12), 16, '0'))::bit(64)::bigint / 1000.0)
          between pt.created_at - interval '1 minute' and pt.created_at + interval '10 minutes'
)
update variables v
set next = v.next || jsonb_build_object('limitedTo', m.ids),
    live = case when v.live is null or v.live ? 'limitedTo' then v.live else v.live || jsonb_build_object('limitedTo', m.ids) end
from made m
where v.id = m.id;

-- +goose Down
-- The limit stays: removing it would let parts read values they never used.
select 1;
