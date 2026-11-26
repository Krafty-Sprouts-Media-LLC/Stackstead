-- +goose Up
-- The sending domain's records, as last looked up (Phase 10, mail): where to
-- look (the return-path domain and the DKIM selector the person named) and
-- what was found. Each state is 'ok', 'missing' or 'not-checked'. Stackstead
-- only looks these up; it never changes a record.
create table mail_records (
    mail_id       uuid primary key references notification_mail (id) on delete cascade,
    return_path   text not null default '',
    dkim_selector text not null default '',
    spf           text check (spf in ('ok', 'missing', 'not-checked')),
    dkim          text check (dkim in ('ok', 'missing', 'not-checked')),
    dmarc         text check (dmarc in ('ok', 'missing', 'not-checked')),
    checked_at    timestamptz
);

-- +goose Down
drop table mail_records;
