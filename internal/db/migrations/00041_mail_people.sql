-- Who hears about which alert, third part (issue 429): one mail service per
-- workspace (and one for the installation), and people told by their own
-- choice rather than by a typed list of addresses.
--
-- Today's email channels move onto it: per workspace, the first email
-- channel's mail server becomes the mail service, and every email channel of
-- that workspace becomes one, whose "others" holds all their addresses.
-- Nothing that was being sent stops. The mail row takes the first channel's
-- id, so its sealed password still opens (legacy_aad: sealed under the
-- channel's label; the next save seals it under the mail service's own).

-- +goose Up
create table notification_mail (
    id            uuid primary key,
    workspace_id  uuid references workspaces (id) on delete cascade, -- null: the installation's own
    host          text not null,
    port          int not null,
    tls           text not null check (tls in ('starttls', 'tls', 'none')),
    username      text not null default '',
    from_addr     text not null,
    secret_sealed bytea,
    legacy_aad    boolean not null default false,
    created_at    timestamptz not null default now()
);
create unique index notification_mail_ws on notification_mail ((coalesce(workspace_id, '00000000-0000-0000-0000-000000000000'::uuid)));

create table notification_choices (
    workspace_id uuid references workspaces (id) on delete cascade, -- null: the installation's own alerts
    user_id      uuid not null references users (id) on delete cascade,
    choice       text not null check (choice in ('all', 'wake', 'mine', 'none')),
    unique nulls not distinct (workspace_id, user_id)
);

alter table notification_outbox
    add column user_id   uuid references users (id) on delete cascade,
    add column recipient text not null default '',
    add column mine      boolean not null default false;

alter table deployments add column started_by_user uuid references users (id) on delete set null;

-- The first email channel of each workspace (and of the installation).
create temporary table first_email on commit drop as
select distinct on (coalesce(workspace_id, '00000000-0000-0000-0000-000000000000'::uuid)) id, workspace_id, config, secret_sealed
from notification_channels where kind = 'email'
order by coalesce(workspace_id, '00000000-0000-0000-0000-000000000000'::uuid), created_at, id;

insert into notification_mail (id, workspace_id, host, port, tls, username, from_addr, secret_sealed, legacy_aad)
select id, workspace_id, config ->> 'host', coalesce(nullif(config ->> 'port', ''), '587')::int, coalesce(nullif(config ->> 'tls', ''), 'starttls'),
       coalesce(config ->> 'username', ''), coalesce(config ->> 'from', ''), secret_sealed, secret_sealed is not null
from first_email where coalesce(config ->> 'host', '') <> '';

-- The first channel keeps every address of its workspace's email channels,
-- and stays on if any of them was on.
update notification_channels c set
    config = jsonb_build_object('others', (
        select coalesce(string_agg(nullif(trim(o.config ->> 'to'), ''), ', ' order by o.created_at, o.id), '')
        from notification_channels o where o.kind = 'email' and o.workspace_id is not distinct from c.workspace_id)),
    is_on = (select bool_or(o.is_on) from notification_channels o where o.kind = 'email' and o.workspace_id is not distinct from c.workspace_id),
    levels = '{wake,today}',
    secret_sealed = null
where c.id in (select id from first_email);

-- Messages waiting for the others move to the one that stays.
update notification_outbox o set channel_id = f.id
from notification_channels c join first_email f on f.workspace_id is not distinct from c.workspace_id
where o.channel_id = c.id and c.kind = 'email' and c.id <> f.id;

delete from notification_channels c where c.kind = 'email' and c.id not in (select id from first_email);

-- +goose Down
-- The remaining email channel gets its mail server back, with the others as
-- its recipients. A password sealed since the move cannot be carried back
-- and must be entered again.
update notification_channels c set
    config = jsonb_build_object('host', m.host, 'port', m.port::text, 'tls', m.tls, 'username', m.username, 'from', m.from_addr,
                                'to', coalesce(c.config ->> 'others', '')),
    secret_sealed = case when m.legacy_aad and m.id = c.id then m.secret_sealed end
from notification_mail m
where c.kind = 'email' and m.workspace_id is not distinct from c.workspace_id;

alter table deployments drop column started_by_user;
alter table notification_outbox drop column mine, drop column recipient, drop column user_id;
drop table notification_choices;
drop table notification_mail;
