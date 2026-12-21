-- +goose Up
-- The approved copy of the test of a case, and the checks of each change.
--
-- ok_*: the code of the test at the last time that the AI or a person said
-- that it follows the case ("the approved copy"). A sync writes the newest
-- code to code_*; the approved copy moves only with an OK. ok_guide is the
-- hash of the steps of the case that the OK was for.
--
-- review_pair names the code and the steps (code hash ":" guide hash) that
-- code_findings are about: a person must look at exactly this pair.
--
-- code_compare '' with a test that testgem read means "not checked yet":
-- the check waits for the AI.
alter table test_cases add column ok_hash         text  not null default '';
alter table test_cases add column ok_text         text  not null default '';
alter table test_cases add column ok_steps        jsonb not null default '[]';
alter table test_cases add column ok_background   jsonb not null default '[]';
alter table test_cases add column ok_guide        text  not null default '';
alter table test_cases add column review_pair     text  not null default '';
alter table test_cases add column code_findings   jsonb not null default '[]';
alter table test_cases add column code_note       text  not null default '';
alter table test_cases add column code_checked_at timestamptz;
alter table test_cases add column code_checked_by bigint references users (id) on delete set null;
alter table test_cases add column code_checked_how text not null default '';
alter table test_cases add column code_issue_url  text  not null default '';

-- One row for each check of a change of a test that the AI or a person
-- decided, or that went to a person. old_* is the approved copy before the
-- check, so a lead can put it back ("Not OK").
create table code_checks (
    id             bigserial primary key,
    project_id     bigint not null references projects (id) on delete cascade,
    case_id        bigint not null references test_cases (id) on delete cascade,
    -- ai_ok: the AI said that the test still follows the case.
    -- review: the change went to a person (a rule or the AI).
    -- member_ok: a person said "This is fine".
    -- update: a person accepted an update of the case from the code.
    -- not_ok: a lead said that a change that the AI accepted is not OK.
    result         text not null check (result in ('ai_ok', 'review', 'member_ok', 'update', 'not_ok')),
    source         text not null default '' check (source in ('', 'rule', 'ai')),
    note           text not null default '',
    findings       jsonb not null default '[]',
    old_hash       text not null default '',
    old_text       text not null default '',
    old_steps      jsonb not null default '[]',
    old_background jsonb not null default '[]',
    old_guide      text not null default '',
    new_hash       text not null default '',
    new_text       text not null default '',
    member_id      bigint references users (id) on delete set null,
    model          text not null default '',
    reverted_at    timestamptz,
    created_at     timestamptz not null default now()
);
create index code_checks_project_idx on code_checks (project_id, id);
create index code_checks_case_idx on code_checks (case_id, id);

-- +goose Down
drop table code_checks;
alter table test_cases drop column code_issue_url;
alter table test_cases drop column code_checked_how;
alter table test_cases drop column code_checked_by;
alter table test_cases drop column code_checked_at;
alter table test_cases drop column code_note;
alter table test_cases drop column code_findings;
alter table test_cases drop column review_pair;
alter table test_cases drop column ok_guide;
alter table test_cases drop column ok_background;
alter table test_cases drop column ok_steps;
alter table test_cases drop column ok_text;
alter table test_cases drop column ok_hash;
