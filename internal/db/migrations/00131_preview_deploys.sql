-- #1306 step 4c-2b: a preview copy deploys, through the previews engine,
-- exactly the commit its preview row says (previews.build_sha): the
-- pull request's head, or for an outside pull request the commit an owner
-- or admin allowed. 'preview' is that deployment's trigger, and no other
-- copy's deployment has it. The guard holds for updates too: a deploy
-- queued again (a retry) or moved is checked like a new one.

-- +goose Up
alter table deployments drop constraint deployments_trigger_check;
alter table deployments add constraint deployments_trigger_check check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote', 'git', 'restore', 'refresh', 'preview'));

-- +goose StatementBegin
create or replace function deployments_preview_only() returns trigger language plpgsql as $$
begin
    -- An update is checked when it moves the deployment, changes its
    -- commit or trigger, or queues it again (a retry): finishing an older
    -- one is not.
    if tg_op = 'UPDATE' and new.environment_id = old.environment_id and new.trigger = old.trigger
        and new.commit_sha is not distinct from old.commit_sha and not (new.status = 'queued' and old.status <> 'queued') then
        return new;
    end if;
    if exists (select 1 from environments where id = new.environment_id and pull_request is not null) then
        if new.trigger <> 'preview' then
            raise exception 'a preview deploys only its pull request''s commit';
        end if;
        if new.commit_sha is null or not exists (select 1 from previews where environment_id = new.environment_id and build_sha <> '' and build_sha = new.commit_sha) then
            raise exception 'a preview deploys only the commit its preview is at';
        end if;
    elsif new.trigger = 'preview' then
        raise exception 'only a preview copy deploys a pull request''s commit';
    end if;
    return new;
end
$$;
-- +goose StatementEnd
drop trigger deployments_preview_only on deployments;
create trigger deployments_preview_only before insert or update on deployments
    for each row execute function deployments_preview_only();

-- +goose Down
delete from deployments where trigger = 'preview';
drop trigger deployments_preview_only on deployments;
create trigger deployments_preview_only before insert on deployments
    for each row execute function deployments_preview_only();
-- +goose StatementBegin
create or replace function deployments_preview_only() returns trigger language plpgsql as $$
begin
    if new.trigger <> 'preview' and exists (select 1 from environments where id = new.environment_id and pull_request is not null) then
        raise exception 'a preview deploys only its pull request''s commit';
    end if;
    return new;
end
$$;
-- +goose StatementEnd
alter table deployments drop constraint deployments_trigger_check;
alter table deployments add constraint deployments_trigger_check check (trigger in ('dashboard', 'ci', 'registry', 'rollback', 'promote', 'git', 'restore', 'refresh'));
