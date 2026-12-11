-- #1800 Build on GitHub: where an app's images are built. 'server' is how
-- every app has built until now (the app's own server, from Git);
-- 'github' means the app's GitHub workflow builds them and calls Stackstead
-- once with the commit. build_token_id is the app deploy token kept in the
-- repository's secrets (never its value: only which token it is, so setting
-- up again takes the old one back). build_pr_url is the pull request that
-- added the workflow, for the dashboard to link.
--
-- A deployment says it was built on GitHub (built_on) and, when the CI call
-- sent it, which run did (ci_run, a link).

-- +goose Up
alter table projects
    add column build_where    text not null default 'server' check (build_where in ('server', 'github')),
    add column build_token_id uuid references api_tokens (id) on delete set null,
    add column build_pr_url   text;

alter table deployments
    add column built_on text check (built_on in ('github')),
    add column ci_run   text;

-- +goose Down
alter table deployments drop column if exists ci_run, drop column if exists built_on;
alter table projects drop column if exists build_pr_url, drop column if exists build_token_id, drop column if exists build_where;
