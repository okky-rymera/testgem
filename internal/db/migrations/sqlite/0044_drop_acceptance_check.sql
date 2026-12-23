-- +goose Up
-- See postgres/0044_drop_acceptance_check.sql.
delete from ai_jobs where kind = 'check_criteria' and status in ('queued', 'running');
alter table case_issues drop column criteria;
alter table case_issues drop column criteria_body_hash;
alter table case_issues drop column criteria_case_version;
alter table case_issues drop column criteria_at;

-- +goose Down
alter table case_issues add column criteria text;
alter table case_issues add column criteria_body_hash text not null default '';
alter table case_issues add column criteria_case_version integer not null default 0;
alter table case_issues add column criteria_at text;
