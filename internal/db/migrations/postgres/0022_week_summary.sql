-- +goose Up
-- The summary of the last 7 days of a project, that the AI wrote for the
-- overview page. A new one replaces the old one.
alter table projects add column week_summary text not null default '',
                     add column week_summary_at timestamptz;

-- +goose Down
alter table projects drop column week_summary, drop column week_summary_at;
