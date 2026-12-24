-- #1843 Deploy when a version is tagged, not on every push: a pattern such as
-- v* on an environment. A tag that matches it, on a commit of the branch the
-- environment follows, deploys; a push to the branch then does not. Null
-- deploys on every push, as before.

-- +goose Up
alter table environments add column deploy_tags text;

-- +goose Down
alter table environments drop column if exists deploy_tags;
