-- #1244: the values Add an app saved for its parts are marked as the app's
-- (forApp). A part that joins the app's deploy group reads only these; one
-- that leaves stops reading them. Any other value limited to some parts, a
-- secret above all, is widened only when a person says so.
--
-- Matched as 00090 matched them: in an environment Add an app made, a value
-- limited to every part it made, and otherwise only to parts in those parts'
-- deploy groups. A value limited by hand to some of them, or to a part
-- outside the groups, a part's own value and a value staged for removal are
-- left as they are.

-- +goose Up
with apps as (
    select distinct e.id as env_id, p.created_at
    from activity a
    join projects p on a.target_id = p.id::text
    join environments e on e.project_id = p.id and e.created_at = p.created_at
    where a.action = 'app.create' and a.target_kind = 'project'
), made as (
    select ap.env_id, jsonb_agg(s.id::text) as ids,
        array_remove(array_agg(distinct s.group_id), null) as groups
    from apps ap
    join services s on s.environment_id = ap.env_id and s.kind = 'app' and s.created_at = ap.created_at
    group by ap.env_id
), reach as (
    select m.env_id, m.ids,
        m.ids || coalesce((select jsonb_agg(s.id::text) from services s
                           where s.environment_id = m.env_id and s.group_id = any (m.groups)), '[]'::jsonb) as allowed
    from made m
), targets as (
    select v.id
    from variables v
    join reach r on r.env_id = v.environment_id
    where v.service_id is null
      and v.next is not null
      and jsonb_typeof(v.next->'limitedTo') = 'array'
      and (v.next->'limitedTo') @> r.ids
      and r.allowed @> (v.next->'limitedTo')
)
update variables v
set next = v.next || '{"forApp": true}'::jsonb,
    live = case when v.live is null then null else v.live || '{"forApp": true}'::jsonb end
from targets t
where v.id = t.id;

-- +goose Down
-- The mark stays: without it a part joining the app's group would read none
-- of the app's values.
select 1;
