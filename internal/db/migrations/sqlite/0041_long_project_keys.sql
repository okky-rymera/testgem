-- +goose NO TRANSACTION
-- +goose Up
-- See postgres/0041_long_project_keys.sql. SQLite cannot change a check of a
-- table, so this step makes the two tables again with the new check, in the
-- way of https://www.sqlite.org/lang_altertable.html#otheralter: with the
-- foreign keys off, because a drop of projects with them on deletes the rows
-- of each table that points to it. That pragma does nothing inside a
-- transaction, so this step makes its own. The writer has one connection, so
-- each statement runs on it.
pragma foreign_keys = off;
begin immediate;

create table projects_new (
    id integer primary key autoincrement,
    key text not null,
    name text not null,
    group_id integer,
    repo_url text not null default '',
    next_case_number integer not null default 1,
    next_shared_number integer not null default 1,
    archived_at text,
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    next_run_number integer not null default 1,
    story_label text not null default '',
    synced_at text,
    environments text not null default '[]',
    visibility text not null default 'all',
    auto_quarantine boolean not null default false,
    setup_hidden boolean not null default false,
    week_summary text not null default '',
    week_summary_at text,
    code_branch text not null default '',
    playwright_dirs text not null default '[]',
    gherkin_dirs text not null default '[]',
    compare_playwright boolean not null default true,
    compare_gherkin boolean not null default true,
    repo_state text not null default '',
    unique (key),
    check ((key REGEXP '^[A-Z][A-Z0-9]{1,15}$')),
    check ((visibility IN ('all', 'members'))),
    foreign key (created_by) references users(id) on delete set null,
    foreign key (group_id) references project_groups(id) on delete set null
);
insert into projects_new (
    id, key, name, group_id, repo_url, next_case_number, next_shared_number, archived_at, created_by, created_at,
    next_run_number, story_label, synced_at, environments, visibility, auto_quarantine, setup_hidden, week_summary,
    week_summary_at, code_branch, playwright_dirs, gherkin_dirs, compare_playwright, compare_gherkin, repo_state)
select
    id, key, name, group_id, repo_url, next_case_number, next_shared_number, archived_at, created_by, created_at,
    next_run_number, story_label, synced_at, environments, visibility, auto_quarantine, setup_hidden, week_summary,
    week_summary_at, code_branch, playwright_dirs, gherkin_dirs, compare_playwright, compare_gherkin, repo_state
from projects;
-- The ID of a deleted project is not used again: keep the counter. The old
-- counter is never below the largest ID, and it is there also when no project
-- is left (then the insert above gave projects_new no counter).
delete from sqlite_sequence where name = 'projects_new';
insert into sqlite_sequence (name, seq) select 'projects_new', seq from sqlite_sequence where name = 'projects';
drop table projects;
alter table projects_new rename to projects;

create table project_key_aliases_new (
    key text not null,
    project_id integer not null,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    primary key (key),
    check ((key REGEXP '^[A-Z][A-Z0-9]{1,15}$')),
    foreign key (project_id) references projects(id) on delete cascade
);
insert into project_key_aliases_new (key, project_id, created_at)
select key, project_id, created_at from project_key_aliases;
drop table project_key_aliases;
alter table project_key_aliases_new rename to project_key_aliases;

commit;
pragma foreign_keys = on;

-- +goose Down
-- A key of more than 6 characters stops this step: change it first.
pragma foreign_keys = off;
begin immediate;

create table projects_new (
    id integer primary key autoincrement,
    key text not null,
    name text not null,
    group_id integer,
    repo_url text not null default '',
    next_case_number integer not null default 1,
    next_shared_number integer not null default 1,
    archived_at text,
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    next_run_number integer not null default 1,
    story_label text not null default '',
    synced_at text,
    environments text not null default '[]',
    visibility text not null default 'all',
    auto_quarantine boolean not null default false,
    setup_hidden boolean not null default false,
    week_summary text not null default '',
    week_summary_at text,
    code_branch text not null default '',
    playwright_dirs text not null default '[]',
    gherkin_dirs text not null default '[]',
    compare_playwright boolean not null default true,
    compare_gherkin boolean not null default true,
    repo_state text not null default '',
    unique (key),
    check ((key REGEXP '^[A-Z][A-Z0-9]{1,5}$')),
    check ((visibility IN ('all', 'members'))),
    foreign key (created_by) references users(id) on delete set null,
    foreign key (group_id) references project_groups(id) on delete set null
);
insert into projects_new (
    id, key, name, group_id, repo_url, next_case_number, next_shared_number, archived_at, created_by, created_at,
    next_run_number, story_label, synced_at, environments, visibility, auto_quarantine, setup_hidden, week_summary,
    week_summary_at, code_branch, playwright_dirs, gherkin_dirs, compare_playwright, compare_gherkin, repo_state)
select
    id, key, name, group_id, repo_url, next_case_number, next_shared_number, archived_at, created_by, created_at,
    next_run_number, story_label, synced_at, environments, visibility, auto_quarantine, setup_hidden, week_summary,
    week_summary_at, code_branch, playwright_dirs, gherkin_dirs, compare_playwright, compare_gherkin, repo_state
from projects;
delete from sqlite_sequence where name = 'projects_new';
insert into sqlite_sequence (name, seq) select 'projects_new', seq from sqlite_sequence where name = 'projects';
drop table projects;
alter table projects_new rename to projects;

create table project_key_aliases_new (
    key text not null,
    project_id integer not null,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    primary key (key),
    check ((key REGEXP '^[A-Z][A-Z0-9]{1,5}$')),
    foreign key (project_id) references projects(id) on delete cascade
);
insert into project_key_aliases_new (key, project_id, created_at)
select key, project_id, created_at from project_key_aliases;
drop table project_key_aliases;
alter table project_key_aliases_new rename to project_key_aliases;

commit;
pragma foreign_keys = on;
