-- +goose Up
-- See postgres/0036_folder_tags.sql.
alter table folders add column tags text not null default '[]';

-- +goose Down
alter table folders drop column tags;
