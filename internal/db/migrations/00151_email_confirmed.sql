-- Invitations by email, and whether an account's address is proven (#11).
--   invites.emailed_at: when the invitation's link, as it is now, was sent to
--     the invited address and so shown to no one else. Empty: the link was
--     shown to the inviter to pass on.
--   invites.emailed_proves: the installation's own mail sent it, so only the
--     mailbox's owner has the link. A workspace's mail service is its admins'
--     to choose and read: what it sends proves nothing.
--   users.email_confirmed_at: when the person proved the address is theirs:
--     the account was made from an invitation the installation's mail sent, or they used a
--     password link Stackstead emailed them. Empty for an account made from a
--     link that was passed on by hand. Accounts from before this are counted
--     as confirmed: nothing says how their link travelled.

-- +goose Up
alter table invites add column emailed_at timestamptz;
alter table invites add column emailed_proves boolean not null default false;
alter table users add column email_confirmed_at timestamptz;
update users set email_confirmed_at = created_at;
alter table users alter column email_confirmed_at set default now();

-- +goose Down
alter table users drop column email_confirmed_at;
alter table invites drop column emailed_proves;
alter table invites drop column emailed_at;
