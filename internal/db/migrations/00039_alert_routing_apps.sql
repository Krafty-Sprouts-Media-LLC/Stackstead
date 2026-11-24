-- Who hears about which alert, first part (issue 427): what an app's alerts
-- need to work out how loud they are. An app (a project) may matter less; one
-- of its environments is production, and the others are quiet unless marked
-- as loud; people may be added to an app to hear its alerts. Each queued
-- message keeps its level, so later parts can route and hold it.

-- +goose Up
alter table projects
    add column matters_less      boolean not null default false,
    add column production_env_id uuid references environments (id) on delete set null;

alter table environments add column loud boolean not null default false;

-- Production is the environment named "production", or else the first made.
update projects p set production_env_id = (
    select e.id from environments e where e.project_id = p.id
    order by lower(e.name) = 'production' desc, e.created_at, e.id limit 1);

create table project_people (
    project_id uuid not null references projects (id) on delete cascade,
    user_id    uuid not null references users (id) on delete cascade,
    primary key (project_id, user_id)
);
create index project_people_user on project_people (user_id);

alter table notification_outbox add column level text not null default 'today'
    check (level in ('wake', 'today', 'keep'));

-- +goose Down
alter table notification_outbox drop column level;
drop table project_people;
alter table environments drop column loud;
alter table projects drop column production_env_id, drop column matters_less;
