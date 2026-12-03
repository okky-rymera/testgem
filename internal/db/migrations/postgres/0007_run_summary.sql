-- +goose Up
-- The summary that the AI writes when it labels the failures of a run.
alter table runs add column ai_summary text not null default '';

-- +goose Down
alter table runs drop column ai_summary;
