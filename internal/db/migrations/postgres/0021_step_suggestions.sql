-- +goose Up
-- Steps that the AI wrote for a case after a request of a member ("/" in a
-- step, or "Ask AI for steps"). They show in the case editor. A person adds
-- them to the case, or dismisses them. They change nothing by themselves.
create table step_suggestions (
    id         bigint generated always as identity primary key,
    case_id    bigint not null references test_cases (id) on delete cascade,
    request    text   not null,                 -- what the member asked for
    steps      jsonb  not null,                 -- [{"action", "expected"}]
    status     text   not null default 'pending' check (status in ('pending', 'added', 'dismissed')),
    created_by bigint references users (id) on delete set null,
    created_at timestamptz not null default now()
);
create index step_suggestions_case_idx on step_suggestions (case_id) where status = 'pending';

-- +goose Down
drop table step_suggestions;
