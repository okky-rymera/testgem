-- +goose Up
-- Each test that links a case, with the data rows that it covers and its own
-- check (owner decision of 2026-12-21: testgem checks each linked test, not
-- only the first).
--
-- Before, test_cases held one test for each case (code_*) and its check
-- (ok_*, review_pair, code_findings …). These move to case_tests. test_cases
-- keeps a summary of its tests: automation, sync_state, code_compare (the
-- worst state of its tests), code_file, code_line, code_title, code_kind (the
-- first test) and untested_rows.
--
-- The rows of a test:
--   tag_all: a tag of the whole case (@KEY-TCn): each row.
--   tag_rows: the numbers of the rows that its tags name (@KEY-TCn-2).
--   tag_any: a tag with a row that the code computes (@KEY-TCn-${row}). The
--     code does not say which rows: report_rows holds the rows that the
--     Playwright reports named for this test.
--   found_by: "tag" (the sync found its tag) or "report" (only a report links it).
create table case_tests (
    id               bigserial primary key,
    project_id       bigint not null references projects (id) on delete cascade,
    case_id          bigint not null references test_cases (id) on delete cascade,
    file             text not null,
    line             integer,
    title            text not null default '',
    kind             text not null default '' check (kind in ('', 'playwright', 'gherkin')),
    found_by         text not null default 'tag' check (found_by in ('tag', 'report')),
    tag_all          boolean not null default false,
    tag_any          boolean not null default false,
    tag_rows         jsonb not null default '[]',
    report_rows      jsonb not null default '[]',
    code_text        text not null default '',
    code_hash        text not null default '',
    code_steps       jsonb not null default '[]',
    code_background  jsonb not null default '[]',
    code_compare     text not null default '' check (code_compare in ('', 'off', 'same', 'differs', 'gone')),
    ok_hash          text not null default '',
    ok_text          text not null default '',
    ok_steps         jsonb not null default '[]',
    ok_background    jsonb not null default '[]',
    ok_guide         text not null default '',
    review_pair      text not null default '',
    code_findings    jsonb not null default '[]',
    code_note        text not null default '',
    code_checked_at  timestamptz,
    code_checked_by  bigint references users (id) on delete set null,
    code_checked_how text not null default '',
    code_issue_url   text not null default '',
    created_at       timestamptz not null default now()
);
create index case_tests_case_idx on case_tests (case_id);
create index case_tests_project_idx on case_tests (project_id);

-- The test of each automated case. Its rows are not known before the next
-- sync: each row, as before.
insert into case_tests (project_id, case_id, file, line, title, kind, tag_all, code_text, code_hash, code_steps, code_background,
                        code_compare, ok_hash, ok_text, ok_steps, ok_background, ok_guide, review_pair, code_findings, code_note,
                        code_checked_at, code_checked_by, code_checked_how, code_issue_url)
select project_id, id, code_file, code_line, code_title, code_kind, true, code_text, code_hash, code_steps, code_background,
       case when code_compare = 'no_steps' then '' else code_compare end, ok_hash, ok_text, ok_steps, ok_background, ok_guide,
       review_pair, code_findings, code_note, code_checked_at, code_checked_by, code_checked_how, code_issue_url
from test_cases where automation = 'automated' and code_file <> '';

-- The rows of the case that no test covers.
alter table test_cases add column untested_rows integer not null default 0;

-- The checks, the warnings and the tasks name their test.
alter table code_checks add column test_id bigint references case_tests (id) on delete set null;
update code_checks k set test_id = t.id from case_tests t where t.case_id = k.case_id;

update ai_suggestions s set payload = jsonb_set(s.payload, '{test_id}', to_jsonb(t.id))
from case_tests t join test_cases c on c.id = t.case_id
where s.status = 'pending' and s.payload->>'type' in ('review', 'deleted')
  and c.project_id = s.project_id and c.number = (s.payload->>'case_number')::int;

update ai_jobs j set payload = jsonb_set(j.payload, '{test_id}', to_jsonb(t.id))
from case_tests t
where j.kind in ('check_code', 'drift_case') and t.case_id = (j.payload->>'case_id')::bigint;

alter table test_cases drop column code_text;
alter table test_cases drop column code_hash;
alter table test_cases drop column code_steps;
alter table test_cases drop column code_background;
alter table test_cases drop column ok_hash;
alter table test_cases drop column ok_text;
alter table test_cases drop column ok_steps;
alter table test_cases drop column ok_background;
alter table test_cases drop column ok_guide;
alter table test_cases drop column review_pair;
alter table test_cases drop column code_findings;
alter table test_cases drop column code_note;
alter table test_cases drop column code_checked_at;
alter table test_cases drop column code_checked_by;
alter table test_cases drop column code_checked_how;
alter table test_cases drop column code_issue_url;

-- +goose Down
alter table test_cases add column code_text        text  not null default '';
alter table test_cases add column code_hash        text  not null default '';
alter table test_cases add column code_steps       jsonb not null default '[]';
alter table test_cases add column code_background  jsonb not null default '[]';
alter table test_cases add column ok_hash          text  not null default '';
alter table test_cases add column ok_text          text  not null default '';
alter table test_cases add column ok_steps         jsonb not null default '[]';
alter table test_cases add column ok_background    jsonb not null default '[]';
alter table test_cases add column ok_guide         text  not null default '';
alter table test_cases add column review_pair      text  not null default '';
alter table test_cases add column code_findings    jsonb not null default '[]';
alter table test_cases add column code_note        text  not null default '';
alter table test_cases add column code_checked_at  timestamptz;
alter table test_cases add column code_checked_by  bigint references users (id) on delete set null;
alter table test_cases add column code_checked_how text  not null default '';
alter table test_cases add column code_issue_url   text  not null default '';
-- The first test of each case goes back to the case.
update test_cases c set code_text = t.code_text, code_hash = t.code_hash, code_steps = t.code_steps, code_background = t.code_background,
    ok_hash = t.ok_hash, ok_text = t.ok_text, ok_steps = t.ok_steps, ok_background = t.ok_background, ok_guide = t.ok_guide,
    review_pair = t.review_pair, code_findings = t.code_findings, code_note = t.code_note, code_checked_at = t.code_checked_at,
    code_checked_by = t.code_checked_by, code_checked_how = t.code_checked_how, code_issue_url = t.code_issue_url
from case_tests t
where t.id = (select min(x.id) from case_tests x where x.case_id = c.id and x.file = c.code_file);
alter table test_cases drop column untested_rows;
alter table code_checks drop column test_id;
drop table case_tests;
