-- +goose Up
-- A precondition can be a shared step: its one setup step is that shared
-- step, and the screens and the API show the current title of the shared step
-- as its text. text keeps the title of the last save, for the reads that do
-- not join the shared step.
alter table case_version_preconds add column shared_step boolean not null default false;
alter table folder_preconds add column shared_step boolean not null default false;

-- +goose Down
alter table folder_preconds drop column shared_step;
alter table case_version_preconds drop column shared_step;
