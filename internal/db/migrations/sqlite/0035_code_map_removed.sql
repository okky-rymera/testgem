-- +goose Up
-- See postgres/0035_code_map_removed.sql.
alter table code_map_uploads add column removed integer not null default 0;

-- +goose Down
alter table code_map_uploads drop column removed;
