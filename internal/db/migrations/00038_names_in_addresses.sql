-- Names in the dashboard's addresses (issue 453, the owner's go-ahead
-- 2026-11-24): /<workspace>/apps/<app>, /<workspace>/servers/<server>.
-- A workspace's short name is unique on the installation and is never one of
-- the dashboard's own words; an app's is unique in its workspace; a server's
-- name is unique among the workspace's servers that are not removed. The
-- database keeps them so, whatever creates or renames them: a short name
-- follows its name, and a server that joins with a name in use gets -2, -3.
-- No address is kept for an old name (the owner, 2026-11-24: no redirects).

-- +goose Up
-- +goose StatementBegin
create function short_name(name text, fallback text) returns text language sql immutable as $$
    select coalesce(nullif(left(trim(both '-' from regexp_replace(lower(name), '[^a-z0-9]+', '-', 'g')), 40), ''), fallback)
$$;
-- +goose StatementEnd

-- Words the dashboard's addresses use at the top: a workspace cannot be called them.
-- +goose StatementBegin
create function reserved_name(s text) returns boolean language sql immutable as $$
    select s in ('w', 'api', 'hooks', 'setup', 'signin', 'signout', 'invite', 'reset', 'github', 'settings',
                 'apps', 'servers', 'new', 'static', 'assets', 'admin', 'control', 'in', 'c', 'join', 'install',
                 'health', 'healthz', 'metrics', 'mcp', 'docs', 'help', 'login', 'logout')
$$;
-- +goose StatementEnd

alter table workspaces add column slug text;
alter table projects add column slug text;

-- +goose StatementBegin
create function workspaces_slug() returns trigger language plpgsql as $$
declare base text; candidate text; n int := 1;
begin
    if tg_op = 'UPDATE' and new.name is not distinct from old.name and new.slug is not null then
        return new;
    end if;
    base := short_name(new.name, 'workspace');
    if reserved_name(base) then base := base || '-team'; end if;
    candidate := base;
    while exists (select 1 from workspaces where slug = candidate and id <> new.id) loop
        n := n + 1;
        candidate := base || '-' || n;
    end loop;
    new.slug := candidate;
    return new;
end
$$;
-- +goose StatementEnd

-- +goose StatementBegin
create function projects_slug() returns trigger language plpgsql as $$
declare base text; candidate text; n int := 1;
begin
    if tg_op = 'UPDATE' and new.name is not distinct from old.name and new.slug is not null then
        return new;
    end if;
    base := short_name(new.name, 'app');
    candidate := base;
    while exists (select 1 from projects where workspace_id = new.workspace_id and slug = candidate and id <> new.id) loop
        n := n + 1;
        candidate := base || '-' || n;
    end loop;
    new.slug := candidate;
    return new;
end
$$;
-- +goose StatementEnd

-- +goose StatementBegin
create function servers_unique_name() returns trigger language plpgsql as $$
declare base text; candidate text; n int := 1;
begin
    if new.removed_at is not null then return new; end if;
    if tg_op = 'UPDATE' and new.name is not distinct from old.name and old.removed_at is null then
        return new;
    end if;
    base := new.name;
    candidate := base;
    while exists (select 1 from servers where workspace_id = new.workspace_id and removed_at is null
                  and lower(name) = lower(candidate) and id <> new.id) loop
        n := n + 1;
        candidate := base || '-' || n;
    end loop;
    new.name := candidate;
    return new;
end
$$;
-- +goose StatementEnd

create trigger workspaces_slug before insert or update on workspaces for each row execute function workspaces_slug();
create trigger projects_slug before insert or update on projects for each row execute function projects_slug();
create trigger servers_unique_name before insert or update on servers for each row execute function servers_unique_name();

-- Fill in what exists, oldest first, so the first keeps the plain name.
-- +goose StatementBegin
do $$
declare r record;
begin
    for r in select id from workspaces order by created_at, id loop
        update workspaces set slug = null where id = r.id;
    end loop;
    for r in select id from projects order by created_at, id loop
        update projects set slug = null where id = r.id;
    end loop;
    -- Servers with the same name in a workspace: the oldest keeps it, the others get -2, -3.
    create temp table seen (ws uuid, n text) on commit drop;
    for r in select id, workspace_id, name from servers where removed_at is null order by created_at, id loop
        declare candidate text := r.name; k int := 1;
        begin
            while exists (select 1 from seen where ws = r.workspace_id and n = lower(candidate)) loop
                k := k + 1;
                candidate := r.name || '-' || k;
            end loop;
            insert into seen values (r.workspace_id, lower(candidate));
            if candidate <> r.name then
                update servers set name = candidate where id = r.id;
            end if;
        end;
    end loop;
end
$$;
-- +goose StatementEnd

alter table workspaces alter column slug set not null;
alter table projects alter column slug set not null;
create unique index workspaces_slug_unique on workspaces (slug);
create unique index projects_slug_unique on projects (workspace_id, slug);
create unique index servers_name_unique on servers (workspace_id, lower(name)) where removed_at is null;

-- +goose Down
drop index servers_name_unique;
drop index projects_slug_unique;
drop index workspaces_slug_unique;
drop trigger servers_unique_name on servers;
drop trigger projects_slug on projects;
drop trigger workspaces_slug on workspaces;
drop function servers_unique_name();
drop function projects_slug();
drop function workspaces_slug();
alter table projects drop column slug;
alter table workspaces drop column slug;
drop function reserved_name(text);
drop function short_name(text, text);
