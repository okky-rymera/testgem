-- +goose Up
-- The acceptance check of a linked issue: the acceptance criteria that the
-- AI read in the issue, and the step of the case that covers each one.
-- criteria is null while no check was made. The check is for one text of the
-- issue and one version of the case; when one of them changes, it is old.
alter table case_issues add column criteria jsonb,
    add column criteria_body_hash text not null default '',
    add column criteria_case_version int not null default 0,
    add column criteria_at timestamptz;

-- +goose Down
alter table case_issues drop column criteria, drop column criteria_body_hash, drop column criteria_case_version, drop column criteria_at;
