-- +goose Up
-- A run type can let the AI pick its cases: "ai" is a new way to choose them.
alter table run_types drop constraint run_types_scope_kind_check;
alter table run_types add constraint run_types_scope_kind_check check (scope_kind in ('all', 'tags', 'folders', 'ai'));

-- One pick of the AI for a run type: the cases for what changed in the
-- repository from the commit base_sha to the commit head_sha. A person reads
-- it in "New run", can change the list, and starts the run.
create table case_picks (
    id          bigint generated always as identity primary key,
    project_id  bigint not null references projects (id) on delete cascade,
    run_type_id bigint not null references run_types (id) on delete cascade,
    base_sha    text   not null default '',   -- empty: no earlier run to compare with
    head_sha    text   not null,
    files       int    not null default 0,    -- how many files changed
    note        text   not null default '',   -- for the person: why the list is as it is
    picks       jsonb  not null default '[]', -- [{"number": 12, "why": "…"}]
    created_by  bigint references users (id) on delete set null,
    created_at  timestamptz not null default now()
);
create index case_picks_type_idx on case_picks (run_type_id, id desc);

-- Why a case is in a run that the AI picked the cases for.
alter table run_items add column pick_reason text not null default '';

-- +goose Down
alter table run_items drop column pick_reason;
drop table case_picks;
update run_types set scope_kind = 'all' where scope_kind = 'ai';
alter table run_types drop constraint run_types_scope_kind_check;
alter table run_types add constraint run_types_scope_kind_check check (scope_kind in ('all', 'tags', 'folders'));
