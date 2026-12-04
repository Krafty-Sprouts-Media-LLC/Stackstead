-- #863: whether the server installs security updates by itself, and when
-- the next run is, as its helper last reported when it connected. Null when
-- the helper cannot tell (not Debian or Ubuntu, or an older helper).

-- +goose Up
alter table servers add column security_updates jsonb;

-- +goose Down
alter table servers drop column security_updates;
