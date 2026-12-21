-- +goose Up
-- See postgres/0042_code_checks.sql.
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

create table code_checks (
    id integer primary key autoincrement,
    project_id integer not null,
    case_id integer not null,
    result text not null,
    source text not null default '',
    note text not null default '',
    findings text not null default '[]',
    old_hash text not null default '',
    old_text text not null default '',
    old_steps text not null default '[]',
    old_background text not null default '[]',
    old_guide text not null default '',
    new_hash text not null default '',
    new_text text not null default '',
    member_id integer,
    model text not null default '',
    reverted_at text,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check (result in ('ai_ok', 'review', 'member_ok', 'update', 'not_ok')),
    check (source in ('', 'rule', 'ai')),
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (case_id) references test_cases(id) on delete cascade,
    foreign key (member_id) references users(id) on delete set null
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
