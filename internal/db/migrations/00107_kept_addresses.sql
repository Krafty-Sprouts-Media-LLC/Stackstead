-- +goose Up
-- #1351 (owner, 2026-12-04): a part's bare Stackstead address follows the
-- copy marked production (projects.production_env_id), not the copy's name.
-- A kept address is an address a part answers at beside its own: the one it
-- had as <part>-<as_copy> before the bare address moved to it. It keeps
-- answering until an admin removes it, so the upgrade stops no address.
create table kept_addresses (
    service_id   uuid not null references services (id) on delete cascade,
    workspace_id uuid not null references workspaces (id) on delete cascade,
    as_copy      text not null,
    created_at   timestamptz not null default now(),
    primary key (service_id, as_copy)
);

-- keep_marked_copy_addresses keeps, for every app part of a copy marked
-- production whose name is not exactly "production" (until now it answered
-- at <part>-<copy>), that old address, and says so once per app in
-- Activity. Running it again adds nothing.
-- +goose StatementBegin
create function keep_marked_copy_addresses() returns void language plpgsql as $$
declare
    app record;
begin
    for app in
        with kept as (
            insert into kept_addresses (service_id, workspace_id, as_copy)
            select s.id, s.workspace_id, e.name
            from projects p
            join environments e on e.id = p.production_env_id
            join services s on s.environment_id = e.id
            where e.name <> 'production' and s.kind = 'app'
            on conflict do nothing
            returning service_id, workspace_id, as_copy
        )
        select p.id, p.workspace_id, p.name, k.as_copy
        from kept k join services s on s.id = k.service_id join environments e on e.id = s.environment_id join projects p on p.id = e.project_id
        group by p.id, p.workspace_id, p.name, k.as_copy
    loop
        insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary)
        values (app.workspace_id, 'system', 'Stackstead', 'address.kept', 'project', app.id::text,
            'Addresses now follow the production copy: ' || app.name || '''s ' || app.as_copy ||
            ' copy also answers at its parts'' bare addresses, and their old <part>-' || app.as_copy ||
            ' addresses keep working until an admin removes them on Addresses.');
    end loop;
end
$$;
-- +goose StatementEnd

select keep_marked_copy_addresses();

-- +goose Down
drop function if exists keep_marked_copy_addresses();
drop table if exists kept_addresses;
