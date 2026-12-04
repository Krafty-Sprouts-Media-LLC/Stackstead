-- +goose Up
-- #1351 (owner, 2026-12-04): a part's bare Stackstead address follows the
-- copy marked production (projects.production_env_id), not the copy's name.
--
-- address_labels holds every Stackstead address name in a workspace (the
-- label before the domain: web, web-staging, web-4d728f-staging), one row
-- each, so no two parts ever answer at one. A part's own label is given
-- once and kept while it still fits its copy (bare for the marked copy,
-- else -<copy>): another app's move, a new app or a removed address never
-- changes it. A kept label (kept) is an address a part answered at before
-- this upgrade and no longer would: it keeps answering beside the part's
-- own until an admin removes it, so the upgrade stops no address.
create table address_labels (
    workspace_id uuid not null references workspaces (id) on delete cascade,
    label        text not null,
    service_id   uuid not null references services (id) on delete cascade,
    kept         boolean not null default false,
    created_at   timestamptz not null default now(),
    primary key (workspace_id, label)
);
create unique index address_labels_own on address_labels (service_id) where not kept;

-- keep_old_addresses fills address_labels with every app part's label by
-- the rule until now (bare for a copy named "production", else -<copy>,
-- with the project's short id when an older part of another app had the
-- same name and copy name). A part whose copy's place changes (a marked copy
-- not named production, or an unmarked one named production) keeps its old
-- label as a kept one, and gets a new own label when first shown. Not kept:
-- the old bare label of an unmarked copy named production whose app's
-- marked copy has a part of that name: that part takes it as its own, since
-- the bare address moves there, as approved. It says so once per app in Activity. Running it again adds
-- nothing.
-- +goose StatementBegin
create function keep_old_addresses() returns void language plpgsql as $$
declare
    app record;
begin
    insert into address_labels (workspace_id, label, service_id, kept)
    with svc as (
        select s.id, s.workspace_id, s.name, s.created_at, e.project_id, e.name as env,
            e.id is not distinct from p.production_env_id as marked, p.production_env_id
        from services s
        join environments e on e.id = s.environment_id
        join projects p on p.id = e.project_id
        where s.kind = 'app'
    ), old as (
        select v.*,
            v.name || case when exists (
                select 1 from services o join environments oe on oe.id = o.environment_id
                where o.workspace_id = v.workspace_id and o.name = v.name and o.id <> v.id
                  and oe.name = v.env and oe.project_id <> v.project_id and (o.created_at, o.id) < (v.created_at, v.id)
            ) then '-' || right(v.project_id::text, 6) else '' end
            || case when v.env = 'production' then '' else '-' || v.env end as label,
            v.marked <> (v.env = 'production') as moved
        from svc v
    )
    select o.workspace_id, o.label, o.id, o.moved from old o
    where not (o.moved and not o.marked and exists (
        select 1 from svc m where m.project_id = o.project_id and m.marked and m.name = o.name))
    union all
    -- The bare address moving to the marked copy: its part of that name
    -- takes it as its own, so it never reaches another app.
    select o.workspace_id, o.label, m.id, false from old o
    join svc m on m.project_id = o.project_id and m.marked and m.name = o.name
    where o.moved and not o.marked
    on conflict do nothing;

    for app in
        select p.id, p.workspace_id, p.name, string_agg(a.label, ', ' order by a.label) as labels
        from address_labels a join services s on s.id = a.service_id join environments e on e.id = s.environment_id
        join projects p on p.id = e.project_id
        where a.kept and not exists (
            select 1 from activity x where x.action = 'address.kept' and x.target_kind = 'project' and x.target_id = p.id::text)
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

-- When the marked copy is deleted, the mark moves to the oldest copy left
-- (00106): its parts' own addresses then change, so their old names stay
-- as kept ones, as at the upgrade.
-- +goose StatementBegin
create or replace function production_copy_gone() returns trigger language plpgsql as $$
declare
    moved int;
begin
    update projects p set production_env_id = (
        select e.id from environments e where e.project_id = old.project_id order by e.created_at, e.id limit 1)
    where p.id = old.project_id and p.production_env_id is null;
    get diagnostics moved = row_count;
    if moved > 0 then
        update address_labels set kept = true
        where not kept and service_id in (
            select s.id from services s join projects p on p.production_env_id = s.environment_id where p.id = old.project_id);
    end if;
    return null;
end
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
create or replace function production_copy_gone() returns trigger language plpgsql as $$
begin
    update projects p set production_env_id = (
        select e.id from environments e where e.project_id = old.project_id order by e.created_at, e.id limit 1)
    where p.id = old.project_id and p.production_env_id is null;
    return null;
end
$$;
-- +goose StatementEnd
drop function if exists keep_old_addresses();
drop table if exists address_labels;
