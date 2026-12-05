-- #1306 step 3: previews follow their pull requests.
--
-- previews.sync_due: a delivery said the pull request changed; it is read
-- from GitHub and acted on (a delivery is only a nudge). private: the
-- repository is private (what the comment may say). base_ref: the branch
-- the pull request targets, as last read. server_id: the server it runs on
-- (the copied-from copy's), for the per-server limit. retry_at: a read
-- that failed is tried again then, after sync_failures failures in a row.
--
-- Owner's review of #1374, 5: a copy marked as a preview is never the
-- production copy, whichever is set first (00108 guards the mark; this
-- guards the preview flag).

-- +goose Up
alter table previews
    add column sync_due boolean not null default false,
    add column private boolean not null default true,
    add column base_ref text not null default '',
    add column server_id uuid references servers (id) on delete set null,
    add column retry_at timestamptz,
    add column sync_failures int not null default 0;
create index previews_sync_due on previews (id) where sync_due;

-- +goose StatementBegin
create function preview_never_production() returns trigger language plpgsql as $$
begin
    -- The app's row is locked, so this and moving the mark (00108's
    -- trigger, under the same row's lock) never both pass at once.
    perform 1 from projects where id = new.project_id for update;
    if new.pull_request is not null and exists (select 1 from projects where production_env_id = new.id) then
        raise exception 'the production copy is never a preview';
    end if;
    return new;
end
$$;
-- +goose StatementEnd
create trigger environments_preview_never_production before insert or update of pull_request on environments
    for each row execute function preview_never_production();

-- +goose Down
drop trigger environments_preview_never_production on environments;
drop function preview_never_production();
drop index previews_sync_due;
alter table previews drop column sync_due, drop column private, drop column base_ref, drop column server_id, drop column retry_at, drop column sync_failures;
