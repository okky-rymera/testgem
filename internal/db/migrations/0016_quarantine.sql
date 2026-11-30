-- +goose Up
-- A quarantined case still runs and shows its results, but it does not count
-- for or against the pass rule of a run. It is for a flaky test that a team
-- did not fix yet.
alter table test_cases add column quarantined_at timestamptz,
                       add column quarantine_reason text not null default '';
-- The state of the case when the run copied it. A change of the quarantine
-- changes the items of open runs, and never a closed run.
alter table run_items add column quarantined boolean not null default false;
-- testgem quarantines a case by itself when it becomes flaky.
alter table projects add column auto_quarantine boolean not null default false;

-- +goose Down
alter table projects drop column auto_quarantine;
alter table run_items drop column quarantined;
alter table test_cases drop column quarantined_at, drop column quarantine_reason;
