-- +goose Up
-- The count of units that a save with replace "parts" removed, so the log of
-- saves shows a save that only removes units.
alter table code_map_uploads add column removed integer not null default 0;

-- +goose Down
alter table code_map_uploads drop column removed;
