-- +goose Up
-- See postgres/0037_definitions.sql.
create table definitions (
    id integer primary key autoincrement,
    project_id integer not null,
    folder_id integer,
    case_id integer,
    name text not null,
    body text not null default '',
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    updated_by integer,
    updated_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    check (folder_id is null or case_id is null),
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (folder_id) references folders(id) on delete cascade,
    foreign key (case_id) references test_cases(id) on delete cascade,
    foreign key (created_by) references users(id) on delete set null,
    foreign key (updated_by) references users(id) on delete set null
);
create unique index definitions_project_name_idx on definitions (project_id, lower(name)) where folder_id is null and case_id is null;
create unique index definitions_folder_name_idx on definitions (folder_id, lower(name)) where folder_id is not null;
create index definitions_case_idx on definitions (case_id) where case_id is not null;

create table case_version_defs (
    version_id integer not null,
    position integer not null,
    definition_id integer not null,
    name text not null,
    body text not null default '',
    primary key (version_id, position),
    foreign key (version_id) references case_versions(id) on delete cascade,
    foreign key (definition_id) references definitions(id) on delete cascade
);

create table definition_mentions (
    id integer primary key autoincrement,
    definition_id integer not null,
    case_version_id integer,
    folder_id integer,
    shared_version_id integer,
    data_set_id integer,
    check ((case_version_id is not null) + (folder_id is not null)
         + (shared_version_id is not null) + (data_set_id is not null) = 1),
    foreign key (definition_id) references definitions(id) on delete cascade,
    foreign key (case_version_id) references case_versions(id) on delete cascade,
    foreign key (folder_id) references folders(id) on delete cascade,
    foreign key (shared_version_id) references shared_step_versions(id) on delete cascade,
    foreign key (data_set_id) references data_sets(id) on delete cascade
);
create index definition_mentions_def_idx on definition_mentions (definition_id);
create index definition_mentions_version_idx on definition_mentions (case_version_id);
create index definition_mentions_folder_idx on definition_mentions (folder_id);
create index definition_mentions_shared_idx on definition_mentions (shared_version_id);
create index definition_mentions_set_idx on definition_mentions (data_set_id);

create table definition_changes (
    id integer primary key autoincrement,
    definition_id integer not null,
    user_id integer,
    at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    name text not null,
    body text not null default '',
    foreign key (definition_id) references definitions(id) on delete cascade,
    foreign key (user_id) references users(id) on delete set null
);
create index definition_changes_def_idx on definition_changes (definition_id, id);

-- +goose Down
drop table definition_changes;
drop table definition_mentions;
drop table case_version_defs;
drop table definitions;
