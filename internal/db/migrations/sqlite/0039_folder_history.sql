-- +goose Up
-- See postgres/0039_folder_history.sql.
create table folder_text_changes (
    id integer primary key autoincrement,
    folder_id integer not null,
    author_id integer,
    field text not null,
    before text not null,
    after text not null,
    summary text not null default '',
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check (field in ('name', 'description')),
    foreign key (folder_id) references folders(id) on delete cascade,
    foreign key (author_id) references users(id) on delete set null
);
create index folder_text_changes_idx on folder_text_changes (folder_id, id);

-- +goose Down
drop table folder_text_changes;
