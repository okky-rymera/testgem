-- +goose Up
-- The map of test cases to code. Tools outside testgem decide which code
-- belongs to which case, and send it (POST …/code-map). testgem keeps it,
-- marks the files that changed on GitHub, and shows the case gap. How a tool
-- finds the links (an AI that reads the code, a script that runs the tests)
-- is the business of the tool: testgem keeps one map for each project.

-- Each file of the map. sha is the git blob hash of the file at the
-- last save or check. state: 'current' (the same hash as on the branch),
-- 'changed' (the sync found a new hash; the units wait for a check) or
-- 'gone' (the file is not on the branch).
create table code_map_files (
    id         bigserial primary key,
    project_id bigint not null references projects (id) on delete cascade,
    path       text not null,
    sha        text not null,
    commit_sha text not null,
    state      text not null default 'current' check (state in ('current', 'changed', 'gone')),
    updated_at timestamptz not null default now(),
    unique (project_id, path)
);
create index code_map_files_state_idx on code_map_files (project_id, state);

-- Each unit: a function, or the code outside all functions of a file. hash is
-- the content hash that the tool made; testgem only compares it. lines are
-- the lines at commit_sha ("120-148"), for display and the link to GitHub.
-- decision: '' , 'library' or 'unused' (then the unit has no case). state:
-- 'current', or 'changed' (a check of its file did not find its hash).
create table code_units (
    id         bigserial primary key,
    file_id    bigint not null references code_map_files (id) on delete cascade,
    hash       text not null,
    symbol     text not null default '',
    lines      text not null,
    line_count integer not null,
    commit_sha text not null,
    decision   text not null default '' check (decision in ('', 'library', 'unused')),
    note       text not null default '',
    state      text not null default 'current' check (state in ('current', 'changed')),
    unique (file_id, hash)
);

-- The cases of a unit. version_id is the case version when the tool saved
-- the link: a newer version of the case marks the link.
create table code_unit_cases (
    unit_id    bigint not null references code_units (id) on delete cascade,
    case_id    bigint not null references test_cases (id) on delete cascade,
    version_id bigint references case_versions (id) on delete set null,
    primary key (unit_id, case_id)
);
create index code_unit_cases_case_idx on code_unit_cases (case_id);

-- One row for each save or check, for the screens ("map of commit 4f2a1c,
-- 2 days ago").
create table code_map_uploads (
    id          bigserial primary key,
    project_id  bigint not null references projects (id) on delete cascade,
    kind        text not null check (kind in ('save', 'check')),
    replace_mode text not null default '',
    commit_sha  text not null,
    tool        text not null default '',
    user_id     bigint references users (id) on delete set null,
    files       integer not null default 0,
    units       integer not null default 0,
    links       integer not null default 0,
    created_at  timestamptz not null default now()
);
create index code_map_uploads_project_idx on code_map_uploads (project_id, created_at);

-- +goose Down
drop table code_map_uploads;
drop table code_unit_cases;
drop table code_units;
drop table code_map_files;
