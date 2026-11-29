-- An app's deploy can be several deployments started together (#901): one per
-- deploy group, and one per part on its own. They share batch_id, so the
-- Deployments tab shows them as one deploy with a result per part, and can
-- say when it partly failed. A rollback names the deployment it brought
-- back in rollback_of. Rows from before have neither: each is its own deploy.

-- +goose Up
alter table deployments add column batch_id uuid,
    add column rollback_of uuid references deployments (id) on delete set null;
create index deployments_batch on deployments (batch_id) where batch_id is not null;
create index deployments_environment on deployments (environment_id, created_at desc);

-- +goose Down
drop index deployments_environment;
drop index deployments_batch;
alter table deployments drop column rollback_of, drop column batch_id;
