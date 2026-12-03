-- +goose Up
-- Where testgem reads the test code of a project: one branch (empty: the
-- default branch), the folders with Playwright tests, and the folders with
-- Gherkin .feature files. A switch for each kind says if testgem compares the
-- steps of the code with the steps of the case.
alter table projects add column code_branch      text    not null default '';
alter table projects add column playwright_dirs  text[]  not null default '{}';
alter table projects add column gherkin_dirs     text[]  not null default '{}';
alter table projects add column compare_playwright boolean not null default true;
alter table projects add column compare_gherkin    boolean not null default true;

-- The copy of each test file that testgem read, by the hash that GitHub
-- gives for its content. A file with the same hash is not read again.
create table code_files (
    project_id bigint not null references projects (id) on delete cascade,
    path       text   not null,
    sha        text   not null,
    content    text   not null,
    primary key (project_id, path)
);

-- The test of a case: its kind, the steps that testgem found in its code, and
-- the result of the compare with the steps of the case.
--   code_compare: ''        not compared yet
--                 'off'     the compare is off for this kind of test
--                 'no_steps' the code has no step names
--                 'same'    the code follows the steps of the case
--                 'differs' the code does not follow the steps of the case
--                 'gone'    testgem cannot find the test any more
-- sync_state stays: 'drifted' when the code differs or the test is gone.
alter table test_cases add column code_kind    text  not null default '' check (code_kind in ('', 'playwright', 'gherkin'));
alter table test_cases add column code_steps   jsonb not null default '[]';
alter table test_cases add column code_compare text  not null default ''
    check (code_compare in ('', 'off', 'no_steps', 'same', 'differs', 'gone'));
alter table test_cases add column code_warning text  not null default '';

update test_cases set code_kind = 'playwright' where code_file <> '';

-- "Drifted" meant "the code changed since the last check". Now it means "the
-- code does not follow the steps". The next sync compares each case again.
update test_cases c set code_compare = 'gone'
where exists (select 1 from ai_suggestions g where g.project_id = c.project_id and g.status = 'pending'
              and g.payload->>'type' = 'deleted' and (g.payload->>'case_number')::int = c.number);
update test_cases set sync_state = case when automation = 'automated' then 'in_sync' else 'none' end
where code_compare <> 'gone';

-- The sync does not ask the AI to change a case when its code changes any
-- more. Proposals and tasks of that kind that wait are dropped. A person
-- asks for "Update from the code" in the case.
update ai_suggestions set status = 'rejected', decided_at = now(),
    why = why || ' (Dropped: testgem now compares the steps of the code with the case. Ask for "Update from the code" in the case.)'
where status = 'pending' and payload->>'type' = 'update' and payload->>'ver_source' = 'code_drift';
delete from ai_jobs where kind = 'drift_case' and status in ('queued', 'failed');

-- +goose Down
alter table test_cases drop column code_warning;
alter table test_cases drop column code_compare;
alter table test_cases drop column code_steps;
alter table test_cases drop column code_kind;
drop table code_files;
alter table projects drop column compare_gherkin;
alter table projects drop column compare_playwright;
alter table projects drop column gherkin_dirs;
alter table projects drop column playwright_dirs;
alter table projects drop column code_branch;
