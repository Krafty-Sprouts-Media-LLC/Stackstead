-- Production is a stored fact, not a name (#1306, decision 0014, R1). Each
-- app's production copy is projects.production_env_id (00039); until now it
-- could be empty, and every rule then fell back to the copy named
-- "production". From here it is always set: filled now as that fallback
-- chose (so nothing changes for anyone), set on an app's first copy, and
-- moved to the oldest copy left if the production copy is ever deleted.

-- +goose Up
update projects p set production_env_id = (
    select e.id from environments e where e.project_id = p.id
    order by lower(e.name) = 'production' desc, e.created_at, e.id limit 1)
where production_env_id is null;

-- +goose StatementBegin
create function production_first_copy() returns trigger language plpgsql as $$
begin
    update projects set production_env_id = new.id where id = new.project_id and production_env_id is null;
    return new;
end
$$;
-- +goose StatementEnd

create trigger environments_production_first after insert on environments
    for each row execute function production_first_copy();

-- +goose StatementBegin
create function production_copy_gone() returns trigger language plpgsql as $$
begin
    update projects p set production_env_id = (
        select e.id from environments e where e.project_id = old.project_id order by e.created_at, e.id limit 1)
    where p.id = old.project_id and p.production_env_id is null;
    return null;
end
$$;
-- +goose StatementEnd

create trigger environments_production_gone after delete on environments
    for each row execute function production_copy_gone();

-- +goose Down
drop trigger environments_production_gone on environments;
drop function production_copy_gone();
drop trigger environments_production_first on environments;
drop function production_first_copy();
