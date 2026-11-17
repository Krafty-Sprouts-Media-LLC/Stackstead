-- Phase 4, backups: every new service follows its workspace's default backup
-- policy, however it was made (an app, a database, a Compose import, a copied
-- environment). A test copy made by a restore follows none. An app backs up
-- whatever volumes it has at each run, and its settings; a database its dump
-- and its settings (internal/backups.PartsFor says the same).

-- +goose Up
-- +goose StatementBegin
create function backup_attach_default() returns trigger language plpgsql as $$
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
create trigger services_backup_default after insert on services
	for each row execute function backup_attach_default();

-- +goose Down
drop trigger services_backup_default on services;
drop function backup_attach_default();
