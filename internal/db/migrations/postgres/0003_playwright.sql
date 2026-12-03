-- +goose Up

-- A token lets a program act as its member: the Playwright reporter in CI,
-- or a script. Only the hash is stored. The token shows one time.
create table api_tokens (
    id           bigint generated always as identity primary key,
    user_id      bigint not null references users (id) on delete cascade,
    name         text   not null,
    token_hash   bytea  not null unique,
    hint         text   not null,                 -- the last 4 characters, to tell tokens apart
    last_used_at timestamptz,
    created_at   timestamptz not null default now()
);

-- ci_key is the ID of the CI job. All shards of one CI job report into one run.
alter table runs
    add column ci_key      text,
    add column branch      text not null default '',
    add column commit_sha  text not null default '',
    add column shard_total int  not null default 1,
    add column shards_done int[] not null default '{}';
create unique index runs_ci_key_idx on runs (project_id, ci_key) where ci_key is not null;

-- For a Playwright result: each test that reported for the case, and if a
-- test passed only after a retry.
alter table run_results
    add column tests jsonb   not null default '[]',  -- [{"title","file","line","browser","status","duration_ms","error","retries"}]
    add column flaky boolean not null default false;

-- Tests that Playwright ran and that have no @KEY-n tag. They show as
-- "in code, no case".
create table run_unlinked (
    id          bigint generated always as identity primary key,
    run_id      bigint not null references runs (id) on delete cascade,
    title       text   not null,
    file        text   not null default '',
    line        int,
    status      text   not null,
    duration_ms int,
    error       text   not null default ''
);
create index run_unlinked_run_idx on run_unlinked (run_id);

-- +goose Down
drop table run_unlinked, api_tokens;
alter table run_results drop column tests, drop column flaky;
drop index runs_ci_key_idx;
alter table runs drop column ci_key, drop column branch, drop column commit_sha, drop column shard_total, drop column shards_done;
