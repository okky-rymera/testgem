-- +goose Up
-- "Accept and notify": the change is accepted at once, and a notice stays in
-- the AI inbox until a person marks it as seen.
alter table ai_suggestions
    add column notice  boolean not null default false,
    add column seen_at timestamptz;

-- +goose Down
alter table ai_suggestions drop column notice, drop column seen_at;
