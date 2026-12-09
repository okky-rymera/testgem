-- +goose Up
-- See postgres/0032_repo_state.sql.
alter table projects add column repo_state text not null default '';

-- +goose Down
alter table projects drop column repo_state;
