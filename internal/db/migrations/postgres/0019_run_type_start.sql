-- +goose Up
-- How a run type starts, and on which branch. A Playwright report with no run
-- type name gets the run type of its branch, when one run type that CI starts
-- has that branch.
alter table run_types add column started_by text not null default 'person'
        check (started_by in ('person', 'ci_schedule', 'ci_pr', 'ci_deploy')),
    add column branch text not null default '',
    -- The cases with one of these tags are in each run of the type, also when
    -- the scope of the type does not have them.
    add column always_tags text[] not null default '{}';

-- +goose Down
alter table run_types drop column started_by, drop column branch, drop column always_tags;
