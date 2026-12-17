-- +goose Up
-- The server a grouped backup alert is about (#1951): many parts on one
-- server that fail or are skipped for one reason are one alert, so its
-- members are found again from the server and the reason.
alter table alerts add column server_id uuid;
create index alerts_group_server on alerts (server_id) where server_id is not null and state = 'open';

-- +goose Down
drop index alerts_group_server;
alter table alerts drop column server_id;
