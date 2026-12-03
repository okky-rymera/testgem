-- +goose Up
-- The environment names that a project offers for a new run.
alter table projects add column environments text[] not null default '{}';
-- The data set that a run used in place of the test data of its cases.
-- A copy of the name: the run keeps it when the data set changes or goes.
alter table runs add column data_set_name text not null default '';

-- +goose Down
alter table runs drop column data_set_name;
alter table projects drop column environments;
