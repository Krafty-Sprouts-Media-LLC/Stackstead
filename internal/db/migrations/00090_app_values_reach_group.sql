-- #1242: a part in an app's deploy group is one of the app's parts, so it
-- reads the values Add an app limited to the parts it made (00089). Joining
-- the group now adds a part to them; this does the same for parts that were
-- already in the group.
--
-- Only a value limited to exactly the parts Add an app made is widened: a
-- value the person limited by hand, a part's own value, and a value staged
-- for removal are left as they are.

-- +goose Up
with apps as (
    select distinct e.id as env_id, p.created_at
    from activity a
    join projects p on a.target_id = p.id::text
    join environments e on e.project_id = p.id and e.created_at = p.created_at
    where a.action = 'app.create' and a.target_kind = 'project'
), made as (
    select ap.env_id, jsonb_agg(s.id::text order by s.id::text) as ids,
        array_remove(array_agg(distinct s.group_id), null) as groups
    from apps ap
    join services s on s.environment_id = ap.env_id and s.kind = 'app' and s.created_at = ap.created_at
    group by ap.env_id
), joined as (
    select m.env_id, m.ids, jsonb_agg(s.id::text order by s.id::text) as extra
    from made m
    join services s on s.environment_id = m.env_id and s.group_id = any (m.groups)
    where not m.ids ? s.id::text
    group by m.env_id, m.ids
), targets as (
    select v.id, j.ids, j.extra
    from variables v
    join joined j on j.env_id = v.environment_id
    where v.service_id is null
      and v.next is not null
      and jsonb_typeof(v.next->'limitedTo') = 'array'
      and (select jsonb_agg(x order by x) from jsonb_array_elements_text(v.next->'limitedTo') as t(x)) = j.ids
)
update variables v
set next = jsonb_set(v.next, '{limitedTo}', (v.next->'limitedTo') || x.extra),
    live = case
        when jsonb_typeof(v.live->'limitedTo') = 'array'
             and (select jsonb_agg(y order by y) from jsonb_array_elements_text(v.live->'limitedTo') as u(y)) = x.ids
        then jsonb_set(v.live, '{limitedTo}', (v.live->'limitedTo') || x.extra)
        else v.live end
from targets x
where v.id = x.id;

-- +goose Down
-- The parts keep reading the values: removing them could empty a value a
-- running part uses.
select 1;
