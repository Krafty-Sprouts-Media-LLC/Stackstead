-- A member limited to some projects is limited by a flag, not by having
-- rows in member_projects (#87). Those rows go when their project is
-- deleted, and a limited member left with none used to see every project.
-- Members who are limited today keep their limit.

-- +goose Up
alter table memberships add column projects_limited boolean not null default false;
update memberships m set projects_limited = true
	where exists (select 1 from member_projects p where p.workspace_id = m.workspace_id and p.user_id = m.user_id);

-- +goose Down
alter table memberships drop column projects_limited;
