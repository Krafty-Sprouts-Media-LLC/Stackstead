-- How many confirmation codes a person was sent today (#1455 item 8): each
-- new code resets its five tries, and the limiter in memory forgets a
-- restart, so the day's codes are capped here.

-- +goose Up
alter table email_confirmations
    add column sends_day date not null default current_date,
    add column sends integer not null default 1;

-- +goose Down
alter table email_confirmations drop column sends_day, drop column sends;
