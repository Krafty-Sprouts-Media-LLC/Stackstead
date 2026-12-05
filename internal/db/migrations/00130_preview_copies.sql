-- #1306 step 4a: a preview's copy is made and deleted.
--
-- previews.build_sha: the commit the copy is for (the approved one of an
-- outside pull request, the head of an inside one); the deploy builds
-- exactly it. copy_outside: the copy was made for an outside pull
-- request, so it holds none of the app's variables. not_run: the parts a
-- preview leaves out (scheduled jobs).
--
-- A preview copy deploys only its pull request's commit, through the
-- previews engine, behind the server's walls for previews (next steps).
-- Until those exist nothing deploys one: the trigger below refuses every
-- deployment of a preview copy whose trigger is not 'preview', and no
-- deployment has that trigger yet.

-- Previews take no backups: the default backup policy is not attached to
-- a preview copy's parts (00020 attaches it to every new part).

-- +goose Up
alter table previews
    add column build_sha text not null default '',
    add column copy_outside boolean not null default false,
    add column not_run text[] not null default '{}';

-- +goose StatementBegin
create function deployments_preview_only() returns trigger language plpgsql as $$
begin
    if new.trigger <> 'preview' and exists (select 1 from environments where id = new.environment_id and pull_request is not null) then
        raise exception 'a preview deploys only its pull request''s commit';
    end if;
    return new;
end
$$;
-- +goose StatementEnd
create trigger deployments_preview_only before insert on deployments
    for each row execute function deployments_preview_only();

-- +goose StatementBegin
create or replace function backup_attach_default() returns trigger language plpgsql as $$
begin
	if new.restore_of is null and not exists (select 1 from environments where id = new.environment_id and pull_request is not null) then
		insert into service_backup (service_id, policy_id, parts)
		select new.id, p.id,
			case when new.kind = 'database' then array['database', 'settings'] else array['volumes', 'settings'] end
		from backup_policies p where p.workspace_id = new.workspace_id and p.is_default
		on conflict (service_id) do nothing;
	end if;
	return new;
end;
$$;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
create or replace function backup_attach_default() returns trigger language plpgsql as $$
begin
	if new.restore_of is null then
		insert into service_backup (service_id, policy_id, parts)
		select new.id, p.id,
			case when new.kind = 'database' then array['database', 'settings'] else array['volumes', 'settings'] end
		from backup_policies p where p.workspace_id = new.workspace_id and p.is_default
		on conflict (service_id) do nothing;
	end if;
	return new;
end;
$$;
-- +goose StatementEnd
drop trigger deployments_preview_only on deployments;
drop function deployments_preview_only();
alter table previews drop column build_sha, drop column copy_outside, drop column not_run;
