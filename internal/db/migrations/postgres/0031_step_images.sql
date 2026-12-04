-- +goose Up
-- A screenshot of a step of a case: the picture of what the tester must see.
-- The file is in the data folder (attachments/<id>). A row is "used" when a
-- saved version uses it. testgem deletes a row that no save used after 24
-- hours (an upload that the person did not save). A used row stays, so each
-- old version and each run keeps its picture.
create table step_images (
    id           uuid primary key default gen_random_uuid(),
    project_id   bigint not null references projects (id) on delete cascade,
    name         text not null,
    content_type text not null,
    size         bigint not null,
    created_by   bigint references users (id) on delete set null,
    created_at   timestamptz not null default now(),
    used         boolean not null default false
);
create index step_images_unused_idx on step_images (created_at) where not used;

alter table case_version_steps add column image_id uuid references step_images (id) on delete set null;
alter table case_version_setup_steps add column image_id uuid references step_images (id) on delete set null;
alter table folder_setup_steps add column image_id uuid references step_images (id) on delete set null;

-- The step (from 1) of a screenshot that a tester added to one step of a
-- result in a run. Empty for a file of the whole result.
alter table run_attachments add column step integer;

-- +goose Down
alter table run_attachments drop column step;
alter table folder_setup_steps drop column image_id;
alter table case_version_setup_steps drop column image_id;
alter table case_version_steps drop column image_id;
drop table step_images;
