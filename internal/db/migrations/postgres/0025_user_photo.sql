-- +goose Up
-- The photo of a member, from "Your settings". It is small (1 MB at most), so
-- it is in the database and not a file in the data folder.
alter table users add column photo bytea;
alter table users add column photo_type text not null default '';
alter table users add column photo_at timestamptz; -- null: no photo

-- +goose Down
alter table users drop column photo_at;
alter table users drop column photo_type;
alter table users drop column photo;
