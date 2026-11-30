-- +goose Up
-- A test with no case can run in more than one browser, and each browser can
-- be in another shard. A CI job that runs again replaces the row of the same
-- test in the same browser only.
alter table run_unlinked add column browser text not null default '';

-- +goose Down
alter table run_unlinked drop column browser;
