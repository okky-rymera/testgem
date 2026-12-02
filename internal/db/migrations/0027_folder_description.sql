-- +goose Up
-- A folder can have a description: plain text that says what its cases or
-- shared steps are for. Empty: no description.
alter table folders add column description text not null default '';

-- +goose Down
alter table folders drop column description;
