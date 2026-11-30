-- +goose Up
-- A data row that the AI suggests for a case ("Fill with AI"). It shows in
-- the test data of the case. A person adds it to the case, or dismisses it.
-- It is not a proposal of the AI inbox: it changes nothing by itself.
create table row_suggestions (
    id         bigint generated always as identity primary key,
    case_id    bigint not null references test_cases (id) on delete cascade,
    vals       jsonb  not null,                 -- {"card": "Visa expired"}: no secret parameters
    why        text   not null default '',
    status     text   not null default 'pending' check (status in ('pending', 'added', 'dismissed')),
    created_at timestamptz not null default now()
);
create index row_suggestions_case_idx on row_suggestions (case_id) where status = 'pending';

-- +goose Down
drop table row_suggestions;
