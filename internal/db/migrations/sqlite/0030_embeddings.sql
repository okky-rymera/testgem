-- +goose Up
-- See postgres/0030_embeddings.sql. vec is the vector as sqlite-vec stores
-- it (float32 values in a blob).
create table embeddings (
    case_id integer primary key,
    project_id integer not null,
    model text not null,
    version_id integer not null,
    text_hash text not null,
    stale boolean not null default false,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    vec blob,
    foreign key (case_id) references test_cases(id) on delete cascade deferrable initially deferred,
    foreign key (project_id) references projects(id) on delete cascade deferrable initially deferred
);
create index embeddings_project_idx on embeddings (project_id, model);

-- +goose Down
drop table embeddings;
