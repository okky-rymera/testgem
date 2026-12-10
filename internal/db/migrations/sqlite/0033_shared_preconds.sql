-- +goose Up
-- See postgres/0033_shared_preconds.sql.
alter table case_version_preconds add column shared_step boolean not null default false;
alter table folder_preconds add column shared_step boolean not null default false;

-- +goose Down
alter table folder_preconds drop column shared_step;
alter table case_version_preconds drop column shared_step;
