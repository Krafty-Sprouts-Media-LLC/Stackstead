-- An app's password covers every address that shows it (#1181, the owner's
-- decision of 2026-12-01). An address without a password of its own asks
-- for the app's, unless the switch "No password on this address" makes it
-- public on purpose; off by default, so the upgrade protects today's open
-- addresses of password-protected apps. Activity names each one.

-- +goose Up
alter table domains add column no_password boolean not null default false;

insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary)
select d.workspace_id, 'system', 'Stackstead', 'domain.password_covers', 'domain', d.id::text,
    d.host || ' now asks for the app''s password, like its other addresses: an app''s password covers every address that shows it. '
    || 'Nothing else changed. To show the app there without a password on purpose, turn on "No password on this address" for it.'
from domains d
where d.role in ('main', 'serves') and coalesce(d.basic_auth_user, '') = ''
    and exists (select 1 from domains o where o.service_id = d.service_id and coalesce(o.basic_auth_user, '') <> '');

-- +goose Down
alter table domains drop column no_password;
