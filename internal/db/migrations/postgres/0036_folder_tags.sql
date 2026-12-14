-- +goose Up
-- The tags of a folder of cases. Each case in the folder and in the folders
-- inside it counts as having them (run types, search, tag suggestions).
alter table folders add column tags text[] not null default '{}';

-- +goose Down
alter table folders drop column tags;
