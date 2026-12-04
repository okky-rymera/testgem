-- +goose Up
-- See postgres/0031_step_images.sql.
create table step_images (
    id text not null default (lower(hex(randomblob(4))) || '-' || lower(hex(randomblob(2))) || '-4' || substr(lower(hex(randomblob(2))), 2) || '-' || substr('89ab', 1 + (abs(random()) % 4), 1) || substr(lower(hex(randomblob(2))), 2) || '-' || lower(hex(randomblob(6)))),
    project_id integer not null,
    name text not null,
    content_type text not null,
    size integer not null,
    created_by integer,
    created_at text not null default (strftime('%Y-%m-%dT%H:%M:%fZ', 'now')),
    used boolean not null default false,
    primary key (id),
    foreign key (project_id) references projects(id) on delete cascade,
    foreign key (created_by) references users(id) on delete set null
);
create index step_images_unused_idx on step_images (created_at) where not used;

alter table case_version_steps add column image_id text references step_images(id) on delete set null;
alter table case_version_setup_steps add column image_id text references step_images(id) on delete set null;
alter table folder_setup_steps add column image_id text references step_images(id) on delete set null;

alter table run_attachments add column step integer;

-- +goose Down
alter table run_attachments drop column step;
alter table folder_setup_steps drop column image_id;
alter table case_version_setup_steps drop column image_id;
alter table case_version_steps drop column image_id;
drop table step_images;
