-- +goose Up
-- One embedding (a list of numbers that holds the meaning of a text) for each
-- case. testgem uses them to find similar cases. The column vec is not here:
-- testgem adds it at start, and only when the database has the pgvector
-- extension (internal/db/postgres.go). Without it, the embeddings are off.
create table embeddings (
    case_id    bigint primary key references test_cases (id) on delete cascade,
    project_id bigint not null references projects (id) on delete cascade,
    -- The provider and model, as "voyage/voyage-4". Only rows of the model
    -- that is set now count. A change of the model removes all rows.
    model      text not null,
    -- The case version that the text came from.
    version_id bigint not null,
    -- The hash of the text. When a new version has the same text, testgem
    -- keeps the vector and makes no call.
    text_hash  text not null,
    -- stale: a shared step of the case changed. testgem reads the text again.
    stale      boolean not null default false,
    created_at timestamptz not null default now()
);
create index embeddings_project_idx on embeddings (project_id, model);

-- +goose Down
drop table embeddings;
