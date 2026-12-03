-- #1249 item 4: 00093 marked as Add an app's (forApp) a value limited to
-- exactly the parts Add an app made. A value a person made by hand later and
-- limited the same way was marked too, so a part joining the app's group read
-- it without being asked. Add an app makes its values with the app, in one
-- transaction, and a value's id is a UUIDv7 that holds when it was made: a
-- value made more than ten minutes after the app, or before it, or with an id
-- that holds no time, is not Add an app's, and loses the mark. Only the
-- environment Add an app made is looked at; a copy's values are made later
-- and keep their mark (#1225).

-- +goose Up
with apps as (
    select distinct e.id as env_id, p.created_at
    from activity a
    join projects p on a.target_id = p.id::text
    join environments e on e.project_id = p.id and e.created_at = p.created_at
    where a.action = 'app.create' and a.target_kind = 'project'
), targets as (
    select v.id
    from variables v
    join apps ap on ap.env_id = v.environment_id
    where coalesce((v.next->>'forApp')::boolean, false) or coalesce((v.live->>'forApp')::boolean, false)
), dated as (
    select t.id,
        case when substr(v.id::text, 15, 1) = '7'
             then to_timestamp((('x' || lpad(substr(replace(v.id::text, '-', ''), 1, 12), 16, '0'))::bit(64)::bigint) / 1000.0)
        end as made_at,
        ap.created_at
    from targets t
    join variables v on v.id = t.id
    join apps ap on ap.env_id = v.environment_id
)
update variables v
set next = case when v.next is null then null else v.next - 'forApp' end,
    live = case when v.live is null then null else v.live - 'forApp' end
from dated d
where v.id = d.id
  and (d.made_at is null or d.made_at < d.created_at - interval '1 minute' or d.made_at > d.created_at + interval '10 minutes');

-- +goose Down
-- A mark taken off is not put back: a part joining the app is asked instead.
select 1;
