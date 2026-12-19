-- +goose Up
-- A project key has 2 to 16 letters or digits (before: 2 to 6), for example
-- WCVBOOKING. It still starts with a letter and has no "-", because the "-"
-- splits a case ID: KEY-TC12-3. The new rule takes each key of the old rule.
alter table projects drop constraint projects_key_check;
alter table projects add constraint projects_key_check check (key ~ '^[A-Z][A-Z0-9]{1,15}$');
alter table project_key_aliases drop constraint project_key_aliases_key_check;
alter table project_key_aliases add constraint project_key_aliases_key_check check (key ~ '^[A-Z][A-Z0-9]{1,15}$');

-- +goose Down
-- A key of more than 6 characters stops this step: change it first.
alter table projects drop constraint projects_key_check;
alter table projects add constraint projects_key_check check (key ~ '^[A-Z][A-Z0-9]{1,5}$');
alter table project_key_aliases drop constraint project_key_aliases_key_check;
alter table project_key_aliases add constraint project_key_aliases_key_check check (key ~ '^[A-Z][A-Z0-9]{1,5}$');
