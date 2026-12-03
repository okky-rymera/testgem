-- +goose Up

alter table projects add column next_run_number int not null default 1;

-- A run type says which cases a run gets and when the run counts as passed.
create table run_types (
    id           bigint generated always as identity primary key,
    project_id   bigint not null references projects (id) on delete cascade,
    name         text   not null,
    -- Which cases: all | tags | folders
    scope_kind   text   not null default 'all' check (scope_kind in ('all', 'tags', 'folders')),
    scope_tags   text[] not null default '{}',
    scope_folder_ids bigint[] not null default '{}',
    -- Pass rule: all_pass | min_share | no_new_failures
    pass_rule    text   not null default 'all_pass' check (pass_rule in ('all_pass', 'min_share', 'no_new_failures')),
    pass_share   int    not null default 98 check (pass_share between 1 and 100),
    fail_on_high boolean not null default false,   -- also not met when a High-priority case fails
    position     int    not null default 0,
    deleted_at   timestamptz,                      -- past runs keep their type name
    created_at   timestamptz not null default now()
);
create unique index run_types_name_idx on run_types (project_id, lower(name)) where deleted_at is null;

create table runs (
    id          bigint generated always as identity primary key,
    project_id  bigint not null references projects (id) on delete cascade,
    number      int    not null,                   -- the n in RUN-n, per project
    name        text   not null,
    run_type_id bigint references run_types (id) on delete set null,
    -- Copies made when the run starts. A later change of the run type does
    -- not change how a past run is judged.
    type_name    text    not null default '',
    pass_rule    text    not null default 'all_pass' check (pass_rule in ('all_pass', 'min_share', 'no_new_failures')),
    pass_share   int     not null default 98,
    fail_on_high boolean not null default false,
    environment text   not null default '',
    build       text   not null default '',
    source      text   not null default 'manual' check (source in ('manual', 'ci')),
    status      text   not null default 'open' check (status in ('open', 'closed')),
    rule_met    boolean,                           -- set when the run closes
    started_by  bigint references users (id) on delete set null,
    created_at  timestamptz not null default now(),
    closed_at   timestamptz,
    closed_by   bigint references users (id) on delete set null,
    unique (project_id, number)
);
create index runs_project_idx on runs (project_id, created_at desc);

-- One case in one run. The content is a copy of the case as it was when the
-- run started, with the shared steps written out. So an open run does not
-- change when the case or a shared step changes.
create table run_items (
    id              bigint generated always as identity primary key,
    run_id          bigint not null references runs (id) on delete cascade,
    case_id         bigint not null references test_cases (id) on delete cascade,
    case_version_id bigint not null references case_versions (id) on delete restrict,
    position        int    not null,
    title           text   not null,
    priority        text   not null,
    automation      text   not null,
    content         jsonb  not null,               -- {"preconditions", "steps", "params"}
    assignee_id     bigint references users (id) on delete set null,
    unique (run_id, case_id)
);
create index run_items_case_idx on run_items (case_id);

-- One result for each data row of a run item. An item with no data rows has
-- one result with row_key null.
create table run_results (
    id           bigint generated always as identity primary key,
    run_item_id  bigint not null references run_items (id) on delete cascade,
    row_position int    not null default 0,
    row_key      uuid,
    row_values   jsonb  not null default '{}',
    status       text   not null default 'untested'
                 check (status in ('untested', 'passed', 'failed', 'blocked', 'skipped')),
    actual       text   not null default '',        -- what happened, in the tester's words
    step_marks   jsonb  not null default '{}',      -- {"0": "passed", "2": "failed"}
    source       text   not null default 'manual' check (source in ('manual', 'playwright')),
    duration_ms  int,
    failure_label text check (failure_label in ('product_bug', 'test_issue', 'environment')),
    executed_by  bigint references users (id) on delete set null,
    executed_at  timestamptz,
    unique (run_item_id, row_position)
);
create index run_results_row_idx on run_results (row_key) where row_key is not null;

-- +goose Down
drop table run_results, run_items, runs, run_types;
alter table projects drop column next_run_number;
