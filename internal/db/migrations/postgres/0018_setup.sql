-- +goose Up
-- A lead or an admin hid the setup checklist of the project.
alter table projects add column setup_hidden boolean not null default false;

-- +goose Down
alter table projects drop column setup_hidden;
