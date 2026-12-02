-- A DNS record move cut short (#1140 review): the new record is made at the
-- server's new address first, then Stackstead's old one is deleted. While
-- that delete has not gone through, both records are Stackstead's, so every
-- address a move was going to is kept here too: removing the domain removes
-- them all, and a later move takes them all along. Empty once a move is done.

-- +goose Up
alter table dns_records add column moving_ips text[] not null default '{}';

-- +goose Down
alter table dns_records drop column moving_ips;
