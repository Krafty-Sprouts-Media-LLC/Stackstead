-- An address's upload limit (#726): the most a request's body may be, so an
-- app can take a 250 MB import on one address. 0 is the proxy's standard
-- 100 MB.

-- +goose Up
alter table domains add column max_body_bytes bigint not null default 0;

-- +goose Down
alter table domains drop column max_body_bytes;
