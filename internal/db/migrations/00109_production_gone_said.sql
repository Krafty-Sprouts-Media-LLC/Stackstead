-- Owner's review of #1370, item 4: when the marked copy is deleted and the
-- mark moves on by itself (00106), Activity says so, and the new production
-- copy's server is due its routes at once: its helper is sent them at its
-- next report (within a minute), before the record sync moves any DNS
-- record (which also sends a server its routes before pointing a record at
-- it).

-- +goose Up
-- +goose StatementBegin
create or replace function production_copy_gone() returns trigger language plpgsql as $$
declare
    moved int;
    app record;
begin
    update projects p set production_env_id = (
        select e.id from environments e where e.project_id = old.project_id and e.pull_request is null order by e.created_at, e.id limit 1)
    where p.id = old.project_id and p.production_env_id is null;
    get diagnostics moved = row_count;
    if moved > 0 then
        update address_labels set kept = true
        where not kept and service_id in (
            select s.id from services s join projects p on p.production_env_id = s.environment_id where p.id = old.project_id);
        update servers set desired_revision = desired_revision + 1
        where id = (select e.server_id from environments e join projects p on p.production_env_id = e.id where p.id = old.project_id);
        select p.id, p.workspace_id, p.name, e.name as copy, string_agg(
                s.name || '.' || coalesce(w.app_domain, replace(replace(sv.public_ip, '.', '-'), ':', '-') || '.sslip.io'), ', ' order by s.name) as hosts
            into app
        from projects p join environments e on e.id = p.production_env_id join workspaces w on w.id = p.workspace_id
        left join servers sv on sv.id = e.server_id
        left join services s on s.environment_id = e.id and s.kind = 'app'
            and coalesce((s.settings->>'port')::int, 0) > 0 and coalesce(s.settings->>'schedule', '') = ''
            and (w.app_domain is not null or sv.public_ip is not null)
        where p.id = old.project_id
        group by p.id, p.workspace_id, p.name, e.name;
        if found then
            insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary)
            values (app.workspace_id, 'system', 'Stackstead', 'project.production.moved', 'project', app.id::text,
                'Production of ' || app.name || ' is now ' || app.copy || ', because ' || old.name || ' was deleted.' ||
                coalesce(' Its bare addresses (' || app.hosts || ', each with a short id if another app has the name) answer once its server has its routes; '
                    || 'its old addresses keep answering.', ''));
        end if;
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
