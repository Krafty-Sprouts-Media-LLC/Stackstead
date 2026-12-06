-- #1306 step 4e (decision 0019, "What the pull request is told" and "The
-- daily check").
--
-- previews.comment_said: the comment last written to the pull request (or
-- tried: a refused one is tried again only when what it says changes,
-- as the failure table says); comment_problem (00108) says why it was
-- refused. comment_at: when the comment was last looked at; a preview
-- changed since is looked at again.
--
-- preview_repo_checks: the daily check, one row per repository previews
-- follow. open: its open pull requests as last read (number, head, base),
-- kept with GitHub's etag so an unchanged list is read again for free.
-- resume_at: GitHub's rate limit or a failure holds the check until then.

-- +goose Up
alter table previews
    add column comment_said text not null default '',
    add column comment_at timestamptz;

create table preview_repo_checks (
    repo_id         bigint primary key,
    installation_id bigint not null,
    etag            text not null default '',
    open            jsonb not null default '[]',
    checked_at      timestamptz,
    resume_at       timestamptz,
    problem         text not null default ''
);

-- +goose Down
drop table preview_repo_checks;
alter table previews drop column comment_said, drop column comment_at;
