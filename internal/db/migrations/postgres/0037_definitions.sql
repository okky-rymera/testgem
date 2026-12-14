-- +goose Up
-- Definitions: named descriptions of the objects that the tests need, for
-- example a product with its prices. A step mentions one with [[name]]. A
-- definition belongs to the project, to a folder of cases, or to a case.
--
-- The text of a step keeps the name of the mention. definition_mentions links
-- each mention to the ID of its definition, so a rename of a definition of the
-- project or of a folder changes the name in each text that mentions it.

-- A definition of the project (no folder, no case), of a folder of cases, or
-- of a case. The row of a case definition keeps the ID across the versions of
-- the case, and its name and body of the newest version; case_version_defs
-- keeps the definitions of each version.
create table definitions (
    id         bigserial primary key,
    project_id bigint not null references projects (id) on delete cascade,
    folder_id  bigint references folders (id) on delete cascade,
    case_id    bigint references test_cases (id) on delete cascade,
    name       text not null,
    body       text not null default '',
    created_by bigint references users (id) on delete set null,
    created_at timestamptz not null default now(),
    updated_by bigint references users (id) on delete set null,
    updated_at timestamptz not null default now(),
    check (folder_id is null or case_id is null)
);
create unique index definitions_project_name_idx on definitions (project_id, lower(name)) where folder_id is null and case_id is null;
create unique index definitions_folder_name_idx on definitions (folder_id, lower(name)) where folder_id is not null;
create index definitions_case_idx on definitions (case_id) where case_id is not null;

-- The definitions of each case version, in their order.
create table case_version_defs (
    version_id    bigint not null references case_versions (id) on delete cascade,
    position      integer not null,
    definition_id bigint not null references definitions (id) on delete cascade,
    name          text not null,
    body          text not null default '',
    primary key (version_id, position)
);

-- Each text that mentions a definition: a case version (steps, preconditions,
-- setup steps, data rows), a folder (its preconditions and setup steps), a
-- shared step version (its lines) or a data set (its rows). One row for each
-- definition that the text mentions.
create table definition_mentions (
    id                bigserial primary key,
    definition_id     bigint not null references definitions (id) on delete cascade,
    case_version_id   bigint references case_versions (id) on delete cascade,
    folder_id         bigint references folders (id) on delete cascade,
    shared_version_id bigint references shared_step_versions (id) on delete cascade,
    data_set_id       bigint references data_sets (id) on delete cascade,
    check ((case_version_id is not null)::int + (folder_id is not null)::int
         + (shared_version_id is not null)::int + (data_set_id is not null)::int = 1)
);
create index definition_mentions_def_idx on definition_mentions (definition_id);
create index definition_mentions_version_idx on definition_mentions (case_version_id);
create index definition_mentions_folder_idx on definition_mentions (folder_id);
create index definition_mentions_shared_idx on definition_mentions (shared_version_id);
create index definition_mentions_set_idx on definition_mentions (data_set_id);

-- The changes of a definition of the project or of a folder: the name and the
-- body after each save. The history compares each row with the one before it.
create table definition_changes (
    id            bigserial primary key,
    definition_id bigint not null references definitions (id) on delete cascade,
    user_id       bigint references users (id) on delete set null,
    at            timestamptz not null default now(),
    name          text not null,
    body          text not null default ''
);
create index definition_changes_def_idx on definition_changes (definition_id, id);

-- +goose Down
drop table definition_changes;
drop table definition_mentions;
drop table case_version_defs;
drop table definitions;
