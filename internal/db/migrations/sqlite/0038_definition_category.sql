-- +goose Up
-- See postgres/0038_definition_category.sql.
alter table definitions add column category text not null default '';
alter table case_version_defs add column category text not null default '';
alter table definition_changes add column category text not null default '';

-- +goose Down
alter table definition_changes drop column category;
alter table case_version_defs drop column category;
alter table definitions drop column category;
