-- #1306 (decision 0014, approved 2026-12-04): a preview copy for each pull
-- request. Step 2: the tables and an app's rules.
--
-- preview_rules: an app's rules, one row per app (project), made when an
-- admin first saves them; until then the defaults hold. previews: one row
-- per pull request of an app with previews on; environment_id is its copy
-- while one exists. environments.pull_request marks a copy as a preview of
-- that pull request: it is never production, and pushes never deploy it.
-- variables.in_previews: a secret an admin let into previews (off by
-- default, never on the production copy).

-- +goose Up
create table preview_rules (
    project_id          uuid primary key references projects (id) on delete cascade,
    workspace_id        uuid not null references workspaces (id) on delete cascade,
    enabled             boolean not null default false,
    from_environment_id uuid references environments (id) on delete set null,
    keep_days           int not null default 0 check (keep_days in (0, 3)),
    password            boolean not null default true,
    password_hash       text not null default '',
    password_sealed     bytea,
    max_open            int not null default 3 check (max_open between 1 and 6),
    outside             text not null default 'ask' check (outside in ('ask', 'never')),
    updated_at          timestamptz not null default now()
);

create table previews (
    id              uuid primary key,
    workspace_id    uuid not null references workspaces (id) on delete cascade,
    project_id      uuid not null references projects (id) on delete cascade,
    installation_id bigint not null,
    repo_id         bigint not null,
    repo            text not null,
    number          int not null,
    title           text not null default '',
    author          text not null default '',
    head_sha        text not null,
    head_message    text not null default '',
    -- outside: a fork, a bot or an author who is not an owner or member
    -- (decision 0014, "Who is trusted"); outside_reason says which.
    outside         boolean not null default false,
    outside_reason  text not null default '',
    approved_sha    text not null default '',
    approved_at     timestamptz,
    asked_at        timestamptz,
    environment_id  uuid references environments (id) on delete set null,
    state           text not null,
    reason          text not null default '',
    deployment_id   uuid,
    comment_id      bigint,
    comment_problem text not null default '',
    closed_at       timestamptz,
    remove_at       timestamptz,
    opened_at       timestamptz not null default now(),
    updated_at      timestamptz not null default now(),
    unique (project_id, number)
);
create index previews_repo on previews (repo_id, number);
create index previews_state on previews (state);

alter table environments add column pull_request int;

-- A copy that is a preview is never production: the mark never lands on
-- one, and a preview is never made from the marked copy by name.
-- +goose StatementBegin
create function production_never_a_preview() returns trigger language plpgsql as $$
begin
    if new.production_env_id is not null and exists (
        select 1 from environments where id = new.production_env_id and pull_request is not null) then
        raise exception 'a preview copy is never production';
    end if;
    return new;
end
$$;
-- +goose StatementEnd
create trigger projects_production_never_a_preview before insert or update of production_env_id on projects
    for each row execute function production_never_a_preview();

alter table variables add column in_previews boolean not null default false;

-- Production's secrets never reach a preview [R6], whatever moves the mark
-- (the move action, a deleted production copy, a restore, an import): the
-- marked copy's secrets leave previews when it is marked, and one of its
-- variables is never marked. A value that stops being a secret leaves too,
-- so making it a secret again never lets it back in unasked.
-- +goose StatementBegin
create function production_secrets_leave_previews() returns trigger language plpgsql as $$
begin
    if new.production_env_id is not null then
        update variables set in_previews = false where environment_id = new.production_env_id and in_previews;
    end if;
    return null;
end
$$;
-- +goose StatementEnd
create trigger projects_production_secrets_leave_previews after insert or update of production_env_id on projects
    for each row execute function production_secrets_leave_previews();

-- +goose StatementBegin
create function variable_in_previews_rules() returns trigger language plpgsql as $$
begin
    if new.in_previews and new.next is not null and coalesce((new.next->>'secret')::boolean, false) is not true then
        new.in_previews := false;
    end if;
    if new.in_previews and exists (
        select 1 from environments e join projects p on p.id = e.project_id
        where e.id = new.environment_id and p.production_env_id = e.id) then
        raise exception 'production''s secrets never reach a preview';
    end if;
    return new;
end
$$;
-- +goose StatementEnd
create trigger variables_in_previews_rules before insert or update on variables
    for each row execute function variable_in_previews_rules();

-- When the marked copy is deleted, the mark moves to the oldest copy left
-- that is not a preview (00106, 00107).
-- +goose StatementBegin
create or replace function production_copy_gone() returns trigger language plpgsql as $$
declare
    moved int;
begin
    update projects p set production_env_id = (
        select e.id from environments e where e.project_id = old.project_id and e.pull_request is null order by e.created_at, e.id limit 1)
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
drop trigger variables_in_previews_rules on variables;
drop function variable_in_previews_rules();
drop trigger projects_production_secrets_leave_previews on projects;
drop function production_secrets_leave_previews();
alter table variables drop column in_previews;
drop trigger projects_production_never_a_preview on projects;
drop function production_never_a_preview();
alter table environments drop column pull_request;
drop table previews;
drop table preview_rules;
