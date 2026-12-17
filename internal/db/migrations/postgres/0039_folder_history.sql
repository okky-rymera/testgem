-- +goose Up
-- The history of the name and the description of a folder: one row for each
-- field that a save changed, with the text before and after it. The text before
-- the first change is in that row, so a folder that is older than this table
-- loses nothing. The changes of the preconditions are in folder_precond_changes.
create table folder_text_changes (
    id         bigserial primary key,
    folder_id  bigint not null references folders (id) on delete cascade,
    author_id  bigint references users (id) on delete set null,
    field      text not null check (field in ('name', 'description')),
    before     text not null,
    after      text not null,
    summary    text not null default '',
    created_at timestamptz not null default now()
);
create index folder_text_changes_idx on folder_text_changes (folder_id, id);

-- +goose Down
drop table folder_text_changes;
