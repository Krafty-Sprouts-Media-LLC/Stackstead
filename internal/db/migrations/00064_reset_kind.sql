-- Password links a person asks for themselves ("Forgot your password?",
-- sent by email, 30 minutes) are told apart from the ones an instance admin
-- hands out (one hour): a new request cancels only earlier self links.

-- +goose Up
alter table password_resets add column kind text not null default 'admin' check (kind in ('admin', 'self'));

-- +goose Down
alter table password_resets drop column kind;
