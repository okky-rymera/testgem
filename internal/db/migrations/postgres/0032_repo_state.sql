-- +goose Up
-- What the last check of the repository of a project found with the GitHub
-- token of the install: '' (not checked yet), 'ok' (testgem can read it) or
-- 'unseen' (the token cannot see it). testgem clears it when the address
-- changes. Whether GitHub refused the token itself is the settings row
-- 'github_state', for the whole install.
alter table projects add column repo_state text not null default '';

-- +goose Down
alter table projects drop column repo_state;
