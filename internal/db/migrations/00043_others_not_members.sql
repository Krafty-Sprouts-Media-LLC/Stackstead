-- An email channel's "others" no longer repeats the workspace's own people
-- (issue 490). Migration 00041 moved each old channel's "to" into others,
-- and people now get email by their own choice, so an owner whose address
-- was the old "to" got every alert twice. Sending also leaves out such an
-- address (notify.without); this cleans what 00041 moved.
--
-- Addresses are split on commas, and "Name <a@b>" compares by a@b,
-- without regard to case. The installation's channel is left as it is.

-- +goose Up
update notification_channels c set config = jsonb_set(c.config, '{others}', to_jsonb(coalesce((
        select string_agg(t.tok, ', ' order by t.n)
        from (select btrim(x.tok) as tok, x.n
              from regexp_split_to_table(c.config ->> 'others', ',') with ordinality as x(tok, n)) t
        where t.tok <> ''
          and lower(coalesce(substring(t.tok from '<([^>]+)>'), t.tok)) not in (
              select lower(u.email) from memberships m join users u on u.id = m.user_id
              where m.workspace_id = c.workspace_id)), '')))
where c.kind = 'email' and c.workspace_id is not null and coalesce(c.config ->> 'others', '') <> '';

-- +goose Down
-- The addresses taken out were the workspace's own people, who still get
-- email by their own choice; there is nothing to put back.
select 1;
