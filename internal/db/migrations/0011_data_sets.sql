-- +goose Up
-- A data set is test data (parameters and rows) with a name, that more than
-- one case can use. A case version that uses a data set has no parameters and
-- rows of its own: it reads them from the data set. A data set has no
-- versions. A run copies the rows when it starts, as for all cases.
create table data_sets (
    id         bigint generated always as identity primary key,
    project_id bigint not null references projects (id) on delete cascade,
    name       text   not null,
    params     jsonb  not null default '[]',   -- [{"key", "type", "options"}]
    rows       jsonb  not null default '[]',   -- [{"row_key", "values"}]
    created_by bigint references users (id) on delete set null,
    created_at timestamptz not null default now(),
    updated_at timestamptz not null default now()
);
create unique index data_sets_name_idx on data_sets (project_id, lower(name));

-- An old version of a case keeps its link while the data set exists.
alter table case_versions add column data_set_id bigint references data_sets (id) on delete set null;
create index case_versions_data_set_idx on case_versions (data_set_id) where data_set_id is not null;

-- +goose Down
alter table case_versions drop column data_set_id;
drop table data_sets;
