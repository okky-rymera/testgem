-- +goose Up
-- The acceptance check of a linked issue is removed (reviewer, 2026-12-23).
-- A check that waits in the queue would meet a job kind that testgem no
-- longer knows. Old finished jobs stay, for the AI spend of the month.
delete from ai_jobs where kind = 'check_criteria' and status in ('queued', 'running');
alter table case_issues drop column criteria, drop column criteria_body_hash, drop column criteria_case_version, drop column criteria_at;

-- +goose Down
alter table case_issues add column criteria jsonb,
    add column criteria_body_hash text not null default '',
    add column criteria_case_version int not null default 0,
    add column criteria_at timestamptz;
