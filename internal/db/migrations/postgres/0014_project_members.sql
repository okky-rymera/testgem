-- +goose Up
-- Who can open a project. 'all': each member of the install. 'members': the
-- members in project_members, and the admins.
alter table projects add column visibility text not null default 'all' check (visibility in ('all', 'members'));

-- A member row gives the member a role in that one project. It wins over the
-- role of the install, in an open project too. An admin of the install is an
-- admin in each project, so "admin" is not a project role.
create table project_members (
    project_id bigint not null references projects (id) on delete cascade,
    user_id    bigint not null references users (id) on delete cascade,
    role       text   not null check (role in ('lead', 'tester', 'viewer')),
    created_at timestamptz not null default now(),
    primary key (project_id, user_id)
);
create index project_members_user_idx on project_members (user_id);

-- +goose Down
drop table project_members;
alter table projects drop column visibility;
