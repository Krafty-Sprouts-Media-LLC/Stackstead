-- Apps on the control server's own machine (#1448). An app deployed there is
-- built and run beside the control server and everything it keeps, so it
-- takes an instance admin's word: servers.control_apps. It is only read for
-- the server that is that machine. A server that already has apps keeps
-- taking deploys: the update must not stop what was running.

-- +goose Up
alter table servers add column control_apps boolean not null default false;
alter table servers add column control_apps_changed_by uuid references users (id) on delete set null;
alter table servers add column control_apps_changed_at timestamptz;
update servers s set control_apps = true
    where exists (select 1 from environments e join services sv on sv.environment_id = e.id where e.server_id = s.id);

-- +goose Down
alter table servers drop column control_apps_changed_at;
alter table servers drop column control_apps_changed_by;
alter table servers drop column control_apps;
