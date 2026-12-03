-- +goose Up
-- A member marks a project with a star, to find it fast. The star is for
-- that member only.
create table project_stars (
    user_id    bigint not null references users (id) on delete cascade,
    project_id bigint not null references projects (id) on delete cascade,
    created_at timestamptz not null default now(),
    primary key (user_id, project_id)
);

-- +goose Down
drop table project_stars;
