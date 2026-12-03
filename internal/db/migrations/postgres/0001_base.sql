-- +goose Up
create extension if not exists citext;

-- People -------------------------------------------------------------------

create table users (
    id            bigint generated always as identity primary key,
    email         citext not null unique,
    name          text   not null,
    password_hash text,                       -- null: the user signs in with GitHub only
    github_id     bigint unique,
    role          text   not null check (role in ('admin', 'lead', 'tester', 'viewer')),
    disabled_at   timestamptz,
    created_at    timestamptz not null default now()
);

create table sessions (
    token_hash bytea primary key,             -- sha256 of the cookie value
    user_id    bigint not null references users (id) on delete cascade,
    created_at timestamptz not null default now(),
    expires_at timestamptz not null
);
create index sessions_user_idx on sessions (user_id);

-- Projects -----------------------------------------------------------------

create table project_groups (
    id         bigint generated always as identity primary key,
    name       text not null unique,
    color      text not null default '#2D55E0',
    position   int  not null default 0,
    created_at timestamptz not null default now()
);

create table projects (
    id                 bigint generated always as identity primary key,
    key                text not null unique check (key ~ '^[A-Z][A-Z0-9]{1,5}$'),
    name               text not null,
    group_id           bigint references project_groups (id) on delete set null,
    repo_url           text not null default '',
    -- Counters for KEY-n and KEY-Sn. A number is never used again.
    next_case_number   int  not null default 1,
    next_shared_number int  not null default 1,
    archived_at        timestamptz,
    created_by         bigint references users (id) on delete set null,
    created_at         timestamptz not null default now()
);

-- Old keys of a project. An ID with an old key must still open the item.
create table project_key_aliases (
    key        text primary key check (key ~ '^[A-Z][A-Z0-9]{1,5}$'),
    project_id bigint not null references projects (id) on delete cascade,
    created_at timestamptz not null default now()
);

create table folders (
    id         bigint generated always as identity primary key,
    project_id bigint not null references projects (id) on delete cascade,
    parent_id  bigint references folders (id) on delete cascade,
    kind       text   not null check (kind in ('case', 'shared')),
    name       text   not null,
    position   int    not null default 0,
    created_at timestamptz not null default now()
);
create index folders_project_idx on folders (project_id, kind);

-- Shared steps -------------------------------------------------------------
-- A shared step is a named list of steps that many cases can use.
-- Each save makes a new, immutable version row.

create table shared_steps (
    id                 bigint generated always as identity primary key,
    project_id         bigint not null references projects (id) on delete cascade,
    number             int    not null,
    folder_id          bigint references folders (id) on delete set null,
    current_version_id bigint,
    review_state       text   not null default 'accepted' check (review_state in ('draft', 'accepted')),
    archived_at        timestamptz,
    created_at         timestamptz not null default now(),
    unique (project_id, number)
);

create table shared_step_versions (
    id             bigint generated always as identity primary key,
    shared_step_id bigint not null references shared_steps (id) on delete cascade,
    version        int    not null,
    title          text   not null,
    owner_id       bigint references users (id) on delete set null,
    -- steps:  [{"action": "...", "expected": "..."}]
    -- params: [{"key": "email", "type": "text|list|secret", "options": [], "default": ""}]
    steps          jsonb  not null default '[]',
    params         jsonb  not null default '[]',
    author_kind    text   not null check (author_kind in ('user', 'ai')),
    author_id      bigint references users (id) on delete set null,
    source         text   not null check (source in ('edit', 'draft', 'duplicate', 'restore')),
    acceptance     text   not null check (acceptance in ('direct', 'accepted', 'auto_accepted')),
    accepted_by    bigint references users (id) on delete set null,
    summary        text   not null default '',
    why            text   not null default '',
    created_at     timestamptz not null default now(),
    unique (shared_step_id, version)
);
alter table shared_steps
    add constraint shared_steps_current_fk foreign key (current_version_id)
    references shared_step_versions (id) deferrable initially deferred;

-- Test cases ---------------------------------------------------------------

create table test_cases (
    id                 bigint generated always as identity primary key,
    project_id         bigint not null references projects (id) on delete cascade,
    number             int    not null,                -- the n in KEY-n
    folder_id          bigint references folders (id) on delete set null,
    current_version_id bigint,
    -- Three separate facts about a case. They can overlap.
    automation         text not null default 'manual'   check (automation in ('manual', 'automated')),
    review_state       text not null default 'accepted' check (review_state in ('draft', 'accepted')),
    sync_state         text not null default 'none'     check (sync_state in ('none', 'in_sync', 'drifted')),
    code_file          text not null default '',
    code_line          int,
    archived_at        timestamptz,
    created_by         bigint references users (id) on delete set null,
    created_at         timestamptz not null default now(),
    unique (project_id, number)
);
create index test_cases_folder_idx on test_cases (project_id, folder_id);

create table case_versions (
    id            bigint generated always as identity primary key,
    case_id       bigint not null references test_cases (id) on delete cascade,
    version       int    not null,
    title         text   not null,
    preconditions text   not null default '',
    priority      text   not null default 'medium' check (priority in ('high', 'medium', 'low')),
    owner_id      bigint references users (id) on delete set null,
    tags          text[] not null default '{}',
    -- Who made this version, from what, and how it was accepted.
    author_kind   text   not null check (author_kind in ('user', 'ai')),
    author_id     bigint references users (id) on delete set null,
    source        text   not null check (source in
                      ('edit', 'case_draft', 'code_drift', 'story_change', 'shared_step', 'restore', 'undo')),
    acceptance    text   not null check (acceptance in ('direct', 'accepted', 'auto_accepted')),
    accepted_by   bigint references users (id) on delete set null,
    summary       text   not null default '',
    why           text   not null default '',
    restored_from int,                                  -- version number, for source = restore
    undo_until    timestamptz,                          -- set for auto-accepted versions
    created_at    timestamptz not null default now(),
    unique (case_id, version)
);
alter table test_cases
    add constraint test_cases_current_fk foreign key (current_version_id)
    references case_versions (id) deferrable initially deferred;
create index case_versions_tags_idx on case_versions using gin (tags);

-- A step is inline text, or a pointer to a shared step. Shared step text is
-- never copied into the case.
create table case_version_steps (
    version_id     bigint not null references case_versions (id) on delete cascade,
    position       int    not null,
    kind           text   not null check (kind in ('inline', 'shared')),
    action         text   not null default '',
    expected       text   not null default '',
    shared_step_id bigint references shared_steps (id) on delete restrict,
    primary key (version_id, position),
    check ((kind = 'shared') = (shared_step_id is not null))
);
create index case_version_steps_shared_idx on case_version_steps (shared_step_id) where shared_step_id is not null;

-- A parameter is one column of the test data.
create table case_version_params (
    version_id bigint not null references case_versions (id) on delete cascade,
    position   int    not null,
    key        text   not null check (key ~ '^[a-z][a-z0-9_]*$'),
    type       text   not null check (type in ('text', 'list', 'secret')),
    options    text[] not null default '{}',
    primary key (version_id, position),
    unique (version_id, key)
);

-- One row of test data. row_key stays the same across versions, so results of
-- one row can be followed across runs.
create table case_version_rows (
    version_id bigint not null references case_versions (id) on delete cascade,
    position   int    not null,
    row_key    uuid   not null default gen_random_uuid(),
    vals       jsonb  not null default '{}',            -- {"param_key": "value"}
    primary key (version_id, position),
    unique (version_id, row_key)
);

-- +goose Down
drop table case_version_rows, case_version_params, case_version_steps cascade;
alter table test_cases drop constraint test_cases_current_fk;
alter table shared_steps drop constraint shared_steps_current_fk;
drop table case_versions, test_cases, shared_step_versions, shared_steps, folders,
    project_key_aliases, projects, project_groups, sessions, users cascade;
