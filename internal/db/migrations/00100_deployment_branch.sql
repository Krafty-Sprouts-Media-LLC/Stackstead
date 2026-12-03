-- #859: the branch a push came from, kept on the deployment when it is made.
-- Empty for older rows and for anything not made from a push; changing the
-- branch an environment follows later never changes it.

-- +goose Up
alter table deployments add column git_branch text;

-- +goose Down
alter table deployments drop column git_branch;
