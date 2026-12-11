-- +goose Up
-- See postgres/0034_code_map.sql.
create table code_map_files (
    id integer primary key autoincrement,
    project_id integer not null,
    path text not null,
    sha text not null,
    commit_sha text not null,
    state text not null default 'current',
    updated_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check ((state IN ('current', 'changed', 'gone'))),
    unique (project_id, path),
    foreign key (project_id) references projects(id) on delete cascade
);
create index code_map_files_state_idx on code_map_files (project_id, state);

create table code_units (
    id integer primary key autoincrement,
    file_id integer not null,
    hash text not null,
    symbol text not null default '',
    lines text not null,
    line_count integer not null,
    commit_sha text not null,
    decision text not null default '',
    note text not null default '',
    state text not null default 'current',
    check ((decision IN ('', 'library', 'unused'))),
    check ((state IN ('current', 'changed'))),
    unique (file_id, hash),
    foreign key (file_id) references code_map_files(id) on delete cascade
);

create table code_unit_cases (
    unit_id integer not null,
    case_id integer not null,
    version_id integer,
    primary key (unit_id, case_id),
    foreign key (unit_id) references code_units(id) on delete cascade,
    foreign key (case_id) references test_cases(id) on delete cascade,
    foreign key (version_id) references case_versions(id) on delete set null
);
create index code_unit_cases_case_idx on code_unit_cases (case_id);

create table code_map_uploads (
    id integer primary key autoincrement,
    project_id integer not null,
    kind text not null,
    replace_mode text not null default '',
    commit_sha text not null,
    tool text not null default '',
    user_id integer,
    files integer not null default 0,
    units integer not null default 0,
    links integer not null default 0,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check ((kind IN ('save', 'check'))),
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (user_id) references users(id) on delete set null
);
create index code_map_uploads_project_idx on code_map_uploads (project_id, created_at);

-- +goose Down
drop table code_map_uploads;
drop table code_unit_cases;
drop table code_units;
drop table code_map_files;
