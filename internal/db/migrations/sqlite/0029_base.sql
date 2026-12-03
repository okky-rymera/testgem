-- +goose Up
-- The SQLite schema of testgem. It is the same as the PostgreSQL schema after
-- migration 0029 (internal/db/migrations/postgres). From here on, each change
-- of the schema needs a migration in both folders, with the same number.
--
-- How the types map:
--   timestamptz  text, UTC, as 2006-01-02T15:04:05.000Z (it sorts as time)
--   jsonb, text[], int[]  text that holds JSON
--   citext       text collate nocase
--   uuid         text

create table activity (
    id integer primary key autoincrement,
    project_id integer,
    actor_kind text not null,
    actor_id integer,
    text text not null,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check ((actor_kind IN ('user', 'ai'))),
    foreign key (actor_id) references users(id) on delete set null,
    foreign key (project_id) references projects(id) on delete cascade
);
create index activity_time_idx on activity (created_at DESC);

create table ai_jobs (
    id integer primary key autoincrement,
    kind text not null,
    project_id integer,
    payload text not null default '{}',
    status text not null default 'queued',
    attempts integer not null default 0,
    error text not null default '',
    run_after text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    model text not null default '',
    input_tokens integer not null default 0,
    output_tokens integer not null default 0,
    cost_usd real not null default 0,
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    finished_at text,
    check ((status IN ('queued', 'running', 'done', 'failed'))),
    foreign key (created_by) references users(id) on delete set null,
    foreign key (project_id) references projects(id) on delete cascade
);
create index ai_jobs_queue_idx on ai_jobs (run_after) where (status = 'queued');

create table ai_suggestions (
    id integer primary key autoincrement,
    project_id integer not null,
    kind text not null,
    title text not null,
    why text not null default '',
    source text not null default '',
    source_url text not null default '',
    model text not null default '',
    confidence integer,
    payload text not null,
    status text not null default 'pending',
    result text not null default '{}',
    decided_by integer,
    decided_at text,
    undo_until text,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    notice boolean not null default false,
    seen_at text,
    check ((kind IN ('draft', 'gap', 'stale', 'label', 'dup', 'drift'))),
    check ((status IN ('pending', 'accepted', 'rejected', 'auto_accepted', 'undone'))),
    foreign key (decided_by) references users(id) on delete set null,
    foreign key (project_id) references projects(id) on delete cascade
);
create index ai_suggestions_project_idx on ai_suggestions (project_id, status, created_at DESC);

create table api_tokens (
    id integer primary key autoincrement,
    user_id integer not null,
    name text not null,
    token_hash blob not null,
    hint text not null,
    last_used_at text,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    unique (token_hash),
    foreign key (user_id) references users(id) on delete cascade
);

create table case_issues (
    case_id integer not null,
    repo text not null,
    number integer not null,
    title text not null default '',
    state text not null default '',
    url text not null default '',
    body_hash text not null default '',
    issue_updated_at text,
    synced_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    criteria text,
    criteria_body_hash text not null default '',
    criteria_case_version integer not null default 0,
    criteria_at text,
    primary key (case_id, repo, number),
    foreign key (case_id) references test_cases(id) on delete cascade
);

create table case_picks (
    id integer primary key autoincrement,
    project_id integer not null,
    run_type_id integer not null,
    base_sha text not null default '',
    head_sha text not null,
    files integer not null default 0,
    note text not null default '',
    picks text not null default '[]',
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    foreign key (created_by) references users(id) on delete set null,
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (run_type_id) references run_types(id) on delete cascade
);
create index case_picks_type_idx on case_picks (run_type_id, id DESC);

create table case_version_params (
    version_id integer not null,
    position integer not null,
    key text not null,
    type text not null,
    options text not null default '[]',
    primary key (version_id, "position"),
    unique (version_id, key),
    check ((key REGEXP '^[a-z][a-z0-9_]*$')),
    check ((type IN ('text', 'list', 'secret'))),
    foreign key (version_id) references case_versions(id) on delete cascade
);

create table case_version_preconds (
    version_id integer not null,
    position integer not null,
    text text not null,
    primary key (version_id, "position"),
    foreign key (version_id) references case_versions(id) on delete cascade
);

create table case_version_rows (
    version_id integer not null,
    position integer not null,
    row_key text not null default (lower(hex(randomblob(4))) || '-' || lower(hex(randomblob(2))) || '-4' || substr(lower(hex(randomblob(2))), 2) || '-' || substr('89ab', 1 + (abs(random()) % 4), 1) || substr(lower(hex(randomblob(2))), 2) || '-' || lower(hex(randomblob(6)))),
    vals text not null default '{}',
    primary key (version_id, "position"),
    unique (version_id, row_key),
    foreign key (version_id) references case_versions(id) on delete cascade
);

create table case_version_setup_steps (
    version_id integer not null,
    precond integer not null,
    position integer not null,
    kind text not null,
    action text not null default '',
    expected text not null default '',
    shared_step_id integer,
    primary key (version_id, precond, "position"),
    check (((kind = 'shared') = (shared_step_id IS NOT NULL))),
    check ((kind IN ('inline', 'shared'))),
    foreign key (shared_step_id) references shared_steps(id) on delete restrict,
    foreign key (version_id) references case_versions(id) on delete cascade
);
create index case_version_setup_steps_shared_idx on case_version_setup_steps (shared_step_id) where (shared_step_id IS NOT NULL);

create table case_version_steps (
    version_id integer not null,
    position integer not null,
    kind text not null,
    action text not null default '',
    expected text not null default '',
    shared_step_id integer,
    primary key (version_id, "position"),
    check (((kind = 'shared') = (shared_step_id IS NOT NULL))),
    check ((kind IN ('inline', 'shared'))),
    foreign key (shared_step_id) references shared_steps(id) on delete restrict,
    foreign key (version_id) references case_versions(id) on delete cascade
);
create index case_version_steps_shared_idx on case_version_steps (shared_step_id) where (shared_step_id IS NOT NULL);

create table case_versions (
    id integer primary key autoincrement,
    case_id integer not null,
    version integer not null,
    title text not null,
    priority text not null default 'medium',
    owner_id integer,
    tags text not null default '[]',
    author_kind text not null,
    author_id integer,
    source text not null,
    acceptance text not null,
    accepted_by integer,
    summary text not null default '',
    why text not null default '',
    restored_from integer,
    undo_until text,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    data_set_id integer,
    unique (case_id, version),
    check ((acceptance IN ('direct', 'pending', 'accepted', 'auto_accepted'))),
    check ((author_kind IN ('user', 'ai'))),
    check ((priority IN ('high', 'medium', 'low'))),
    check ((source IN ('edit', 'case_draft', 'code_drift', 'story_change', 'shared_step', 'restore', 'undo'))),
    foreign key (accepted_by) references users(id) on delete set null,
    foreign key (author_id) references users(id) on delete set null,
    foreign key (case_id) references test_cases(id) on delete cascade,
    foreign key (data_set_id) references data_sets(id) on delete set null,
    foreign key (owner_id) references users(id) on delete set null
);
create index case_versions_data_set_idx on case_versions (data_set_id) where (data_set_id IS NOT NULL);
-- (case_versions_tags_idx: a GIN index in PostgreSQL; SQLite has none)

create table code_files (
    project_id integer not null,
    path text not null,
    sha text not null,
    content text not null,
    primary key (project_id, path),
    foreign key (project_id) references projects(id) on delete cascade
);

create table data_sets (
    id integer primary key autoincrement,
    project_id integer not null,
    name text not null,
    params text not null default '[]',
    rows text not null default '[]',
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    foreign key (created_by) references users(id) on delete set null,
    foreign key (project_id) references projects(id) on delete cascade
);
create unique index data_sets_name_idx on data_sets (project_id, lower(name));

create table folder_precond_changes (
    id integer primary key autoincrement,
    folder_id integer not null,
    author_id integer,
    before text not null,
    after text not null,
    summary text not null default '',
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    foreign key (author_id) references users(id) on delete set null,
    foreign key (folder_id) references folders(id) on delete cascade
);
create index folder_precond_changes_idx on folder_precond_changes (folder_id, created_at DESC);

create table folder_preconds (
    folder_id integer not null,
    position integer not null,
    text text not null,
    primary key (folder_id, "position"),
    foreign key (folder_id) references folders(id) on delete cascade
);

create table folder_setup_steps (
    folder_id integer not null,
    precond integer not null,
    position integer not null,
    kind text not null,
    action text not null default '',
    expected text not null default '',
    shared_step_id integer,
    primary key (folder_id, precond, "position"),
    check (((kind = 'shared') = (shared_step_id IS NOT NULL))),
    check ((kind IN ('inline', 'shared'))),
    foreign key (folder_id) references folders(id) on delete cascade,
    foreign key (shared_step_id) references shared_steps(id) on delete restrict
);
create index folder_setup_steps_shared_idx on folder_setup_steps (shared_step_id) where (shared_step_id IS NOT NULL);

create table folders (
    id integer primary key autoincrement,
    project_id integer not null,
    parent_id integer,
    kind text not null,
    name text not null,
    position integer not null default 0,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    description text not null default '',
    preconds_rev integer not null default 0,
    check ((kind IN ('case', 'shared'))),
    foreign key (parent_id) references folders(id) on delete cascade,
    foreign key (project_id) references projects(id) on delete cascade
);
create index folders_project_idx on folders (project_id, kind);

create table project_groups (
    id integer primary key autoincrement,
    name text not null,
    color text not null default '#2D55E0',
    position integer not null default 0,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    unique (name)
);

create table project_key_aliases (
    key text not null,
    project_id integer not null,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    primary key (key),
    check ((key REGEXP '^[A-Z][A-Z0-9]{1,5}$')),
    foreign key (project_id) references projects(id) on delete cascade
);

create table project_members (
    project_id integer not null,
    user_id integer not null,
    role text not null,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    primary key (project_id, user_id),
    check ((role IN ('lead', 'tester', 'viewer'))),
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (user_id) references users(id) on delete cascade
);
create index project_members_user_idx on project_members (user_id);

create table project_stars (
    user_id integer not null,
    project_id integer not null,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    primary key (user_id, project_id),
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (user_id) references users(id) on delete cascade
);

create table projects (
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
    unique (key),
    check ((key REGEXP '^[A-Z][A-Z0-9]{1,5}$')),
    check ((visibility IN ('all', 'members'))),
    foreign key (created_by) references users(id) on delete set null,
    foreign key (group_id) references project_groups(id) on delete set null
);

create table row_suggestions (
    id integer primary key autoincrement,
    case_id integer not null,
    vals text not null,
    why text not null default '',
    status text not null default 'pending',
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check ((status IN ('pending', 'added', 'dismissed'))),
    foreign key (case_id) references test_cases(id) on delete cascade
);
create index row_suggestions_case_idx on row_suggestions (case_id) where (status = 'pending');

create table run_attachments (
    id text not null default (lower(hex(randomblob(4))) || '-' || lower(hex(randomblob(2))) || '-4' || substr(lower(hex(randomblob(2))), 2) || '-' || substr('89ab', 1 + (abs(random()) % 4), 1) || substr(lower(hex(randomblob(2))), 2) || '-' || lower(hex(randomblob(6)))),
    result_id integer not null,
    name text not null,
    content_type text not null,
    size integer not null,
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    primary key (id),
    foreign key (created_by) references users(id) on delete set null,
    foreign key (result_id) references run_results(id) on delete cascade
);
create index run_attachments_result_idx on run_attachments (result_id);

create table run_items (
    id integer primary key autoincrement,
    run_id integer not null,
    case_id integer not null,
    case_version_id integer not null,
    position integer not null,
    title text not null,
    priority text not null,
    automation text not null,
    content text not null,
    assignee_id integer,
    quarantined boolean not null default false,
    pick_reason text not null default '',
    unique (run_id, case_id),
    foreign key (assignee_id) references users(id) on delete set null,
    foreign key (case_id) references test_cases(id) on delete cascade,
    foreign key (case_version_id) references case_versions(id) on delete restrict,
    foreign key (run_id) references runs(id) on delete cascade
);
create index run_items_case_idx on run_items (case_id);

create table run_results (
    id integer primary key autoincrement,
    run_item_id integer not null,
    row_position integer not null default 0,
    row_key text,
    row_values text not null default '{}',
    status text not null default 'untested',
    actual text not null default '',
    step_marks text not null default '{}',
    source text not null default 'manual',
    duration_ms integer,
    failure_label text,
    executed_by integer,
    executed_at text,
    tests text not null default '[]',
    flaky boolean not null default false,
    issue_url text not null default '',
    pre_marks text not null default '{}',
    unique (run_item_id, row_position),
    check ((failure_label IN ('product_bug', 'test_issue', 'environment'))),
    check ((source IN ('manual', 'playwright'))),
    check ((status IN ('untested', 'passed', 'failed', 'blocked', 'skipped'))),
    foreign key (executed_by) references users(id) on delete set null,
    foreign key (run_item_id) references run_items(id) on delete cascade
);
create index run_results_row_idx on run_results (row_key) where (row_key IS NOT NULL);

create table run_types (
    id integer primary key autoincrement,
    project_id integer not null,
    name text not null,
    scope_kind text not null default 'all',
    scope_tags text not null default '[]',
    scope_folder_ids text not null default '[]',
    pass_rule text not null default 'all_pass',
    pass_share integer not null default 98,
    fail_on_high boolean not null default false,
    position integer not null default 0,
    deleted_at text,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    started_by text not null default 'person',
    branch text not null default '',
    always_tags text not null default '[]',
    check ((pass_rule IN ('all_pass', 'min_share', 'no_new_failures'))),
    check (((pass_share >= 1) AND (pass_share <= 100))),
    check ((scope_kind IN ('all', 'tags', 'folders', 'ai'))),
    check ((started_by IN ('person', 'ci_schedule', 'ci_pr', 'ci_deploy'))),
    foreign key (project_id) references projects(id) on delete cascade
);
create unique index run_types_name_idx on run_types (project_id, lower(name)) where (deleted_at IS NULL);

create table run_unlinked (
    id integer primary key autoincrement,
    run_id integer not null,
    title text not null,
    file text not null default '',
    line integer,
    status text not null,
    duration_ms integer,
    error text not null default '',
    browser text not null default '',
    foreign key (run_id) references runs(id) on delete cascade
);
create index run_unlinked_run_idx on run_unlinked (run_id);

create table runs (
    id integer primary key autoincrement,
    project_id integer not null,
    number integer not null,
    name text not null,
    run_type_id integer,
    type_name text not null default '',
    pass_rule text not null default 'all_pass',
    pass_share integer not null default 98,
    fail_on_high boolean not null default false,
    environment text not null default '',
    build text not null default '',
    source text not null default 'manual',
    status text not null default 'open',
    rule_met boolean,
    started_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    closed_at text,
    closed_by integer,
    ci_key text,
    branch text not null default '',
    commit_sha text not null default '',
    shard_total integer not null default 1,
    shards_done text not null default '[]',
    ai_summary text not null default '',
    data_set_name text not null default '',
    unique (project_id, number),
    check ((pass_rule IN ('all_pass', 'min_share', 'no_new_failures'))),
    check ((source IN ('manual', 'ci'))),
    check ((status IN ('open', 'closed'))),
    foreign key (closed_by) references users(id) on delete set null,
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (run_type_id) references run_types(id) on delete set null,
    foreign key (started_by) references users(id) on delete set null
);
create unique index runs_ci_key_idx on runs (project_id, ci_key) where (ci_key IS NOT NULL);
create index runs_project_idx on runs (project_id, created_at DESC);

create table sessions (
    token_hash blob not null,
    user_id integer not null,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    expires_at text not null,
    primary key (token_hash),
    foreign key (user_id) references users(id) on delete cascade
);
create index sessions_user_idx on sessions (user_id);

create table settings (
    key text not null,
    value text not null,
    updated_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    primary key (key)
);

create table shared_step_versions (
    id integer primary key autoincrement,
    shared_step_id integer not null,
    version integer not null,
    title text not null,
    owner_id integer,
    steps text not null default '[]',
    params text not null default '[]',
    author_kind text not null,
    author_id integer,
    source text not null,
    acceptance text not null,
    accepted_by integer,
    summary text not null default '',
    why text not null default '',
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    unique (shared_step_id, version),
    check ((acceptance IN ('direct', 'pending', 'accepted', 'auto_accepted'))),
    check ((author_kind IN ('user', 'ai'))),
    check ((source IN ('edit', 'draft', 'duplicate', 'restore'))),
    foreign key (accepted_by) references users(id) on delete set null,
    foreign key (author_id) references users(id) on delete set null,
    foreign key (owner_id) references users(id) on delete set null,
    foreign key (shared_step_id) references shared_steps(id) on delete cascade
);

create table shared_steps (
    id integer primary key autoincrement,
    project_id integer not null,
    number integer not null,
    folder_id integer,
    current_version_id integer,
    review_state text not null default 'accepted',
    archived_at text,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    unique (project_id, number),
    check ((review_state IN ('draft', 'accepted'))),
    foreign key (current_version_id) references shared_step_versions(id) deferrable initially deferred,
    foreign key (folder_id) references folders(id) on delete set null,
    foreign key (project_id) references projects(id) on delete cascade
);

create table step_suggestions (
    id integer primary key autoincrement,
    case_id integer not null,
    request text not null,
    steps text not null,
    status text not null default 'pending',
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check ((status IN ('pending', 'added', 'dismissed'))),
    foreign key (case_id) references test_cases(id) on delete cascade,
    foreign key (created_by) references users(id) on delete set null
);
create index step_suggestions_case_idx on step_suggestions (case_id) where (status = 'pending');

create table test_cases (
    id integer primary key autoincrement,
    project_id integer not null,
    number integer not null,
    folder_id integer,
    current_version_id integer,
    automation text not null default 'manual',
    review_state text not null default 'accepted',
    sync_state text not null default 'none',
    code_file text not null default '',
    code_line integer,
    archived_at text,
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    code_hash text not null default '',
    code_text text not null default '',
    code_title text not null default '',
    quarantined_at text,
    quarantine_reason text not null default '',
    automation_rating text not null default '',
    automation_reason text not null default '',
    automation_rated_version integer not null default 0,
    code_kind text not null default '',
    code_steps text not null default '[]',
    code_compare text not null default '',
    code_warning text not null default '',
    code_background text not null default '[]',
    unique (project_id, number),
    check ((automation IN ('manual', 'automated'))),
    check ((automation_rating IN ('', 'ready', 'not_ready'))),
    check ((code_compare IN ('', 'off', 'no_steps', 'same', 'differs', 'gone'))),
    check ((code_kind IN ('', 'playwright', 'gherkin'))),
    check ((review_state IN ('draft', 'accepted'))),
    check ((sync_state IN ('none', 'in_sync', 'drifted'))),
    foreign key (created_by) references users(id) on delete set null,
    foreign key (current_version_id) references case_versions(id) deferrable initially deferred,
    foreign key (folder_id) references folders(id) on delete set null,
    foreign key (project_id) references projects(id) on delete cascade
);
create index test_cases_folder_idx on test_cases (project_id, folder_id);

create table users (
    id integer primary key autoincrement,
    email text collate nocase not null,
    name text not null,
    password_hash text,
    github_id integer,
    role text not null,
    disabled_at text,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    time_zone text not null default '',
    theme text not null default 'system',
    photo blob,
    photo_type text not null default '',
    photo_at text,
    unique (email),
    unique (github_id),
    check ((role IN ('admin', 'lead', 'tester', 'viewer'))),
    check ((theme IN ('system', 'light', 'dark')))
);

-- +goose Down
-- No way back: this is the first migration of SQLite.
