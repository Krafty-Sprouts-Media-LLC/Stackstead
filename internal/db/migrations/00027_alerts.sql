-- Phase 5, basic observe: alerts. One row per problem (a rule and what it is
-- about); it opens once, is reminded at most daily, and resolves. Mutes turn
-- one rule off for one service or server. Outbox rows take a lease before
-- sending and can name their alert, so a message about a problem that has
-- already ended is dropped. Phase 4's backup problems, kept until now in
-- notification_state, become open alerts.

-- +goose Up
create table alerts (
    id                    uuid primary key,
    workspace_id          uuid references workspaces (id) on delete cascade, -- null: the installation
    kind                  text not null,
    subject_kind          text not null,
    subject_id            uuid not null,
    name                  text not null,
    severity              text not null,
    state                 text not null default 'open',
    opened_at             timestamptz not null,
    last_sent_at          timestamptz,
    resolved_at           timestamptz,
    snoozed_until         timestamptz,
    snoozed_till_resolved boolean not null default false,
    title                 text not null,
    what                  text not null,
    matters               text not null,
    todo                  text not null,
    detail                text not null default '',
    link                  text not null default ''
);
create unique index alerts_one_open on alerts (coalesce(workspace_id, '00000000-0000-0000-0000-000000000000'::uuid), kind, subject_id) where state = 'open';
create index alerts_workspace_state on alerts (workspace_id, state, opened_at desc);

create table alert_mutes (
    workspace_id uuid not null references workspaces (id) on delete cascade,
    kind         text not null,
    subject_id   uuid not null,
    created_at   timestamptz not null default now(),
    primary key (workspace_id, kind, subject_id)
);

alter table notification_outbox
    add column alert_id    uuid references alerts (id) on delete set null,
    add column role        text not null default '',
    add column lease_until timestamptz,
    add column dropped_at  timestamptz;

insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, last_sent_at, title, what, matters, todo, link)
select gen_random_uuid(), s.workspace_id, 'backup-failing', 'service', s.id, s.name, 'action', coalesce(n.failing_since, now()), n.last_sent_at,
       'Backup failing: ' || s.name, 'The backup of ' || s.name || ' failed.',
       'Until a backup succeeds, the newest restore point of ' || s.name || ' grows older, and more would be lost if you had to restore.',
       'Open its backups to read the reason, put it right, then choose Back up now.',
       '/w/' || s.workspace_id || '/services/' || s.id || '/backups'
from notification_state n join services s on n.subject = 'backup:service:' || s.id::text;

insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, last_sent_at, title, what, matters, todo, link)
select gen_random_uuid(), s.workspace_id, 'backup-late', 'service', s.id, s.name, 'action', coalesce(n.failing_since, now()), n.last_sent_at,
       'Backups late: ' || s.name, s.name || ' has not been backed up recently.',
       'If you had to restore now, everything since then would be lost.',
       'Check that its server is online and its storage works, then choose Back up now.',
       '/w/' || s.workspace_id || '/services/' || s.id || '/backups'
from notification_state n join services s on n.subject = 'backup-late:service:' || s.id::text;

insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, last_sent_at, title, what, matters, todo, link)
select gen_random_uuid(), b.workspace_id, 'storage-full', 'backup-storage', b.id, b.name, 'action', coalesce(n.failing_since, now()), n.last_sent_at,
       'Storage nearly full: ' || b.name, 'The storage ' || b.name || ' is nearly full.',
       'When it is full, new backups to it fail.',
       'Raise the limit with your provider and in Stackstead, or keep fewer restore points in the policies that use it.',
       '/w/' || b.workspace_id || '/backups/storage'
from notification_state n join backup_storages b on n.subject = 'backup-storage:' || b.id::text;

insert into alerts (id, workspace_id, kind, subject_kind, subject_id, name, severity, opened_at, last_sent_at, title, what, matters, todo, link)
select gen_random_uuid(), null, 'platform-backup', 'installation', '00000000-0000-0000-0000-000000000000'::uuid, 'Stackstead itself', 'action',
       coalesce(n.failing_since, now()), n.last_sent_at,
       'Backup failing: Stackstead itself', 'The control server''s own backup failed.',
       'If this server were lost now, rebuilding it would lose everything since the last good backup: projects, settings and history.',
       'Open Settings, This installation, to read the reason, put it right, and check the next hourly backup.', '/'
from notification_state n where n.subject = 'backup:platform';

drop table notification_state;

-- +goose Down
create table notification_state (
    subject       text primary key,
    failing_since timestamptz,
    last_sent_at  timestamptz
);
alter table notification_outbox
    drop column dropped_at,
    drop column lease_until,
    drop column role,
    drop column alert_id;
drop table alert_mutes;
drop table alerts;
