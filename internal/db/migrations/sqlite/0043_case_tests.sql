-- +goose Up
-- See postgres/0043_case_tests.sql.
create table case_tests (
    id integer primary key autoincrement,
    project_id integer not null,
    case_id integer not null,
    file text not null,
    line integer,
    title text not null default '',
    kind text not null default '',
    found_by text not null default 'tag',
    tag_all integer not null default 0,
    tag_any integer not null default 0,
    tag_rows text not null default '[]',
    report_rows text not null default '[]',
    code_text text not null default '',
    code_hash text not null default '',
    code_steps text not null default '[]',
    code_background text not null default '[]',
    code_compare text not null default '',
    ok_hash text not null default '',
    ok_text text not null default '',
    ok_steps text not null default '[]',
    ok_background text not null default '[]',
    ok_guide text not null default '',
    review_pair text not null default '',
    code_findings text not null default '[]',
    code_note text not null default '',
    code_checked_at text,
    code_checked_by integer,
    code_checked_how text not null default '',
    code_issue_url text not null default '',
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check ((kind IN ('', 'playwright', 'gherkin'))),
    check ((found_by IN ('tag', 'report'))),
    check ((code_compare IN ('', 'off', 'same', 'differs', 'gone'))),
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (case_id) references test_cases(id) on delete cascade,
    foreign key (code_checked_by) references users(id) on delete set null
);
create index case_tests_case_idx on case_tests (case_id);
create index case_tests_project_idx on case_tests (project_id);

insert into case_tests (project_id, case_id, file, line, title, kind, tag_all, code_text, code_hash, code_steps, code_background,
                        code_compare, ok_hash, ok_text, ok_steps, ok_background, ok_guide, review_pair, code_findings, code_note,
                        code_checked_at, code_checked_by, code_checked_how, code_issue_url)
select project_id, id, code_file, code_line, code_title, code_kind, 1, code_text, code_hash, code_steps, code_background,
       case when code_compare = 'no_steps' then '' else code_compare end, ok_hash, ok_text, ok_steps, ok_background, ok_guide,
       review_pair, code_findings, code_note, code_checked_at, code_checked_by, code_checked_how, code_issue_url
from test_cases where automation = 'automated' and code_file <> '';

alter table test_cases add column untested_rows integer not null default 0;

alter table code_checks add column test_id integer references case_tests(id) on delete set null;
update code_checks set test_id = (select t.id from case_tests t where t.case_id = code_checks.case_id);

update ai_suggestions set payload = json_set(payload, '$.test_id', (
    select t.id from case_tests t join test_cases c on c.id = t.case_id
    where c.project_id = ai_suggestions.project_id and c.number = cast(json_extract(ai_suggestions.payload, '$.case_number') as integer)))
where status = 'pending' and json_extract(payload, '$.type') in ('review', 'deleted')
  and exists (select 1 from case_tests t join test_cases c on c.id = t.case_id
              where c.project_id = ai_suggestions.project_id and c.number = cast(json_extract(ai_suggestions.payload, '$.case_number') as integer));

update ai_jobs set payload = json_set(payload, '$.test_id', (
    select t.id from case_tests t where t.case_id = cast(json_extract(ai_jobs.payload, '$.case_id') as integer)))
where kind in ('check_code', 'drift_case')
  and exists (select 1 from case_tests t where t.case_id = cast(json_extract(ai_jobs.payload, '$.case_id') as integer));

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
alter table test_cases add column code_text text not null default '';
alter table test_cases add column code_hash text not null default '';
alter table test_cases add column code_steps text not null default '[]';
alter table test_cases add column code_background text not null default '[]';
alter table test_cases add column ok_hash text not null default '';
alter table test_cases add column ok_text text not null default '';
alter table test_cases add column ok_steps text not null default '[]';
alter table test_cases add column ok_background text not null default '[]';
alter table test_cases add column ok_guide text not null default '';
alter table test_cases add column review_pair text not null default '';
alter table test_cases add column code_findings text not null default '[]';
alter table test_cases add column code_note text not null default '';
alter table test_cases add column code_checked_at text;
alter table test_cases add column code_checked_by integer references users(id) on delete set null;
alter table test_cases add column code_checked_how text not null default '';
alter table test_cases add column code_issue_url text not null default '';
update test_cases set (code_text, code_hash, code_steps, code_background, ok_hash, ok_text, ok_steps, ok_background, ok_guide,
                       review_pair, code_findings, code_note, code_checked_at, code_checked_by, code_checked_how, code_issue_url) = (
    select t.code_text, t.code_hash, t.code_steps, t.code_background, t.ok_hash, t.ok_text, t.ok_steps, t.ok_background, t.ok_guide,
           t.review_pair, t.code_findings, t.code_note, t.code_checked_at, t.code_checked_by, t.code_checked_how, t.code_issue_url
    from case_tests t where t.case_id = test_cases.id and t.file = test_cases.code_file order by t.id limit 1)
where exists (select 1 from case_tests t where t.case_id = test_cases.id and t.file = test_cases.code_file);
alter table test_cases drop column untested_rows;
alter table code_checks drop column test_id;
drop table case_tests;
