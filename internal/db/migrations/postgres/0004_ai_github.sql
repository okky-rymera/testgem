-- +goose Up

-- Workspace settings, one row per area ("ai", "github"). A secret inside a
-- value is encrypted by the server before it is stored.
create table settings (
    key        text primary key,
    value      jsonb not null,
    updated_at timestamptz not null default now()
);

-- Work for the AI model. A job waits here while the key does not work, so
-- nothing is lost.
create table ai_jobs (
    id            bigint generated always as identity primary key,
    kind          text   not null,
    project_id    bigint references projects (id) on delete cascade,
    payload       jsonb  not null default '{}',
    status        text   not null default 'queued' check (status in ('queued', 'running', 'done', 'failed')),
    attempts      int    not null default 0,
    error         text   not null default '',
    run_after     timestamptz not null default now(),
    model         text   not null default '',
    input_tokens  bigint not null default 0,
    output_tokens bigint not null default 0,
    cost_usd      numeric(12, 6) not null default 0,
    created_by    bigint references users (id) on delete set null,
    created_at    timestamptz not null default now(),
    finished_at   timestamptz
);
create index ai_jobs_queue_idx on ai_jobs (run_after) where status = 'queued';

-- One proposal of the AI. It waits in the AI inbox for a person, or an
-- auto-accept rule accepts it.
create table ai_suggestions (
    id          bigint generated always as identity primary key,
    project_id  bigint not null references projects (id) on delete cascade,
    kind        text   not null check (kind in ('draft', 'gap', 'stale', 'label', 'dup', 'drift')),
    title       text   not null,
    why         text   not null default '',
    source      text   not null default '',     -- where it came from, in words
    source_url  text   not null default '',
    model       text   not null default '',
    confidence  int,                             -- 0 to 100, when the AI gives one
    payload     jsonb  not null,                 -- the proposed change
    status      text   not null default 'pending'
                check (status in ('pending', 'accepted', 'rejected', 'auto_accepted', 'undone')),
    result      jsonb  not null default '{}',    -- what the accept changed, for the undo
    decided_by  bigint references users (id) on delete set null,
    decided_at  timestamptz,
    undo_until  timestamptz,
    created_at  timestamptz not null default now()
);
create index ai_suggestions_project_idx on ai_suggestions (project_id, status, created_at desc);

-- Who did what, for people and for the AI.
create table activity (
    id         bigint generated always as identity primary key,
    project_id bigint references projects (id) on delete cascade,
    actor_kind text   not null check (actor_kind in ('user', 'ai')),
    actor_id   bigint references users (id) on delete set null,
    text       text   not null,
    created_at timestamptz not null default now()
);
create index activity_time_idx on activity (created_at desc);

-- An issue of the tracker that a case tests.
create table case_issues (
    case_id          bigint not null references test_cases (id) on delete cascade,
    repo             text   not null,            -- owner/name
    number           int    not null,
    title            text   not null default '',
    state            text   not null default '',
    url              text   not null default '',
    body_hash        text   not null default '', -- to see that the issue text changed
    issue_updated_at timestamptz,
    synced_at        timestamptz not null default now(),
    primary key (case_id, repo, number)
);

alter table test_cases  add column code_hash text not null default '',   -- hash of the test code that the case matches
                        add column code_text text not null default '';   -- that test code, to show the AI what changed
alter table run_results add column issue_url text not null default '';   -- the bug that was filed for this result
alter table projects    add column story_label text not null default '', -- GitHub label that marks an issue as a story
                        add column synced_at timestamptz;

-- A draft of the AI is a case version that no person accepted yet.
alter table case_versions drop constraint case_versions_acceptance_check;
alter table case_versions add constraint case_versions_acceptance_check
    check (acceptance in ('direct', 'pending', 'accepted', 'auto_accepted'));
alter table shared_step_versions drop constraint shared_step_versions_acceptance_check;
alter table shared_step_versions add constraint shared_step_versions_acceptance_check
    check (acceptance in ('direct', 'pending', 'accepted', 'auto_accepted'));

-- +goose Down
alter table projects drop column story_label, drop column synced_at;
alter table run_results drop column issue_url;
alter table test_cases drop column code_hash, drop column code_text;
drop table case_issues, activity, ai_suggestions, ai_jobs, settings;
