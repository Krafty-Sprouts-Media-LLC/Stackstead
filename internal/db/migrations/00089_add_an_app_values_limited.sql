-- Review of #1221: what Add an app saved for the whole environment of an app
-- it made is read only by the parts it made, as Add an app now saves it. A
-- part added beside them later (New service, a cron) no longer reads it, so
-- it is never held for BETTER_AUTH_URL=${PUBLIC_URL} it does not use.
--
-- Add an app made the project, its environment, its parts and these values
-- in one transaction: the environment and the parts share the project's
-- created_at, and each value's id (version 7) was made within moments of it,
-- before the app's first deploy. Its Activity line names every part it made
-- ("...: web, worker, postgres"); an app where one of them is gone (deleted,
-- or made again by hand) is left as it is, so a part that replaced one never
-- loses a value. A value the person added later, a part's own value, a value
-- already limited, and a value staged for removal are left as they are.

-- +goose Up
with created as (
    select distinct target_id, summary from activity
    where action = 'app.create' and target_kind = 'project'
), apps as (
    select p.created_at, e.id as env_id, string_to_array(regexp_replace(c.summary, '^.*: ', ''), ', ') as made
    from projects p
    join created c on c.target_id = p.id::text
    join environments e on e.project_id = p.id and e.created_at = p.created_at
), whole as (
    select a.* from apps a
    where not exists (
        select 1 from unnest(a.made) as m(name)
        where not exists (select 1 from services s where s.environment_id = a.env_id and s.name = m.name and s.created_at = a.created_at)
    )
), parts as (
    select w.env_id, w.created_at, jsonb_agg(s.id::text order by s.name) as ids,
        coalesce((select min(d.created_at) from deployments d where d.environment_id = w.env_id), 'infinity') as first_deploy
    from whole w
    join services s on s.environment_id = w.env_id and s.kind = 'app' and s.created_at = w.created_at
    group by w.env_id, w.created_at
), made as (
    select v.id, pt.ids
    from variables v
    join parts pt on pt.env_id = v.environment_id
    where v.service_id is null
      and v.next is not null
      and not v.next ? 'limitedTo'
      and to_timestamp(('x' || lpad(substr(replace(v.id::text, '-', ''), 1, 12), 16, '0'))::bit(64)::bigint / 1000.0)
          between pt.created_at - interval '1 minute' and least(pt.created_at + interval '10 minutes', pt.first_deploy)
)
update variables v
set next = v.next || jsonb_build_object('limitedTo', m.ids),
    live = case when v.live is null or v.live ? 'limitedTo' then v.live else v.live || jsonb_build_object('limitedTo', m.ids) end
from made m
where v.id = m.id;

-- +goose Down
-- The limit stays: removing it would let parts read values they never used.
select 1;
