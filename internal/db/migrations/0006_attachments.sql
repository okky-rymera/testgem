-- +goose Up
-- A file that a tester or the Playwright reporter added to a result: a
-- screenshot, a video, a trace. The bytes are a file in the data folder.
create table run_attachments (
    id           uuid primary key default gen_random_uuid(),
    result_id    bigint not null references run_results (id) on delete cascade,
    name         text   not null,
    content_type text   not null,
    size         bigint not null,
    created_by   bigint references users (id) on delete set null,
    created_at   timestamptz not null default now()
);
create index run_attachments_result_idx on run_attachments (result_id);

-- +goose Down
drop table run_attachments;
