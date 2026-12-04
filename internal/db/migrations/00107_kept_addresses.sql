-- +goose Up
-- #1351 (owner, 2026-12-04): a part's bare Stackstead address follows the
-- copy marked production (projects.production_env_id), not the copy's name,
-- and a part's name carries its app's short id in every copy when an older
-- app of the workspace has a part of that name (so moving one app's mark
-- never changes another app's addresses). A kept address is an address a
-- part answered at before this upgrade and no longer would: its label (the
-- name before the domain, as web-main or web-4d728f-main) keeps answering
-- beside the part's own until an admin removes it, so the upgrade stops no
-- address.
create table kept_addresses (
    service_id   uuid not null references services (id) on delete cascade,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    label        text not null,
    created_at   timestamptz not null default now(),
    primary key (service_id, label)
);
create index kept_addresses_workspace on kept_addresses (workspace_id, label);

-- keep_old_addresses keeps, for every app part whose address label changes
-- with this upgrade, the label it had (the old rule: bare for a copy named
-- "production", else <part>-<copy>, with the short id when an older part of
-- another app had the same name and copy name). Not kept: an old label that
-- another part of the same app now has, which is the bare address moving
-- to the marked copy, as approved. It says so once per app in Activity.
-- Running it again adds nothing.
-- +goose StatementBegin
create function keep_old_addresses() returns void language plpgsql as $$
declare
    app record;
begin
    for app in
        with svc as (
            select s.id, s.workspace_id, s.name, s.created_at, e.project_id, e.name as env,
                e.id is not distinct from p.production_env_id as marked
            from services s
            join environments e on e.id = s.environment_id
            join projects p on p.id = e.project_id
            where s.kind = 'app'
        ), lab as (
            select v.id, v.workspace_id, v.project_id,
                v.name || case when exists (
                    select 1 from services o join environments oe on oe.id = o.environment_id
                    where o.workspace_id = v.workspace_id and o.name = v.name and o.id <> v.id
                      and oe.name = v.env and oe.project_id <> v.project_id and (o.created_at, o.id) < (v.created_at, v.id)
                ) then '-' || right(v.project_id::text, 6) else '' end
                || case when v.env = 'production' then '' else '-' || v.env end as old_label,
                v.name || case when exists (
                    select 1 from services o join environments oe on oe.id = o.environment_id
                    where o.workspace_id = v.workspace_id and o.name = v.name
                      and oe.project_id <> v.project_id and (o.created_at, o.id) < (v.created_at, v.id)
                ) then '-' || right(v.project_id::text, 6) else '' end
                || case when v.marked then '' else '-' || v.env end as new_label
            from svc v
        ), kept as (
            insert into kept_addresses (service_id, workspace_id, label)
            select l.id, l.workspace_id, l.old_label from lab l
            where l.old_label <> l.new_label
              and not exists (select 1 from lab m where m.project_id = l.project_id and m.id <> l.id and m.new_label = l.old_label)
            on conflict do nothing
            returning service_id, workspace_id, label
        )
        select p.id, p.workspace_id, p.name, string_agg(k.label, ', ' order by k.label) as labels
        from kept k join services s on s.id = k.service_id join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
        group by p.id, p.workspace_id, p.name
    loop
        insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary)
        values (app.workspace_id, 'system', 'Stackstead', 'address.kept', 'project', app.id::text,
            'Addresses now follow the production copy, so some of ' || app.name || '''s Stackstead addresses changed. ' ||
            'Its old ones (' || app.labels || ') keep working until an admin removes them on Addresses.');
    end loop;
end
$$;
-- +goose StatementEnd

select keep_old_addresses();

-- +goose Down
drop function if exists keep_old_addresses();
drop table if exists kept_addresses;
