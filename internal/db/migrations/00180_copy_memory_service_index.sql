-- +goose Up
-- #1795: the app map reads each part's copies of the last five minutes
-- (service_id, step 60, at >= now - 5 minutes) every 5 seconds; the primary
-- key leads with the container, so without this it walks all of a part's lines.
create index copy_memory_service_at on copy_memory (service_id, step, at);

-- +goose Down
drop index if exists copy_memory_service_at;
