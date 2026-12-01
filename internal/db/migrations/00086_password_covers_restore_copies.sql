-- Migration 00084 named the addresses that began to ask for the app's
-- password, but read only passwords of own domains. A restore's test copy
-- has its password on the restore instead, and since #1181 that password
-- covers the copy's own addresses too, so they are named here (#1185).
-- An address already named, or made public with the switch, is left out.

-- +goose Up
insert into activity (workspace_id, actor_kind, actor_label, action, target_kind, target_id, summary)
select d.workspace_id, 'system', 'Stackstead', 'domain.password_covers', 'domain', d.id::text,
    d.host || ' now asks for the restore''s password, like the other addresses of this restored copy: an app''s password covers every address that shows it. '
    || 'Nothing else changed. To show the copy there without a password on purpose, turn on "No password on this address" for it.'
from domains d join services c on c.id = d.service_id and c.workspace_id = d.workspace_id
where d.role in ('main', 'serves') and coalesce(d.basic_auth_user, '') = '' and not d.no_password
    and c.restore_of is not null
    and not exists (select 1 from domains o where o.service_id = d.service_id and coalesce(o.basic_auth_user, '') <> '')
    and exists (select 1 from restores r where r.workspace_id = c.workspace_id and r.copies ->> c.restore_of::text = c.id::text and r.password_hash <> '')
    and not exists (select 1 from activity a where a.action = 'domain.password_covers' and a.target_kind = 'domain'
        and a.target_id = d.id::text and a.workspace_id = d.workspace_id);

-- +goose Down
delete from activity where action = 'domain.password_covers' and summary like '%restore''s password%';
