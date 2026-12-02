-- +goose Up
-- A precondition is a state that must be true before step 1, in one line.
-- It can have setup steps: how a tester makes it true. A setup step is inline
-- text or a pointer to a shared step, as a step of a case is.
-- A case version has a list of preconditions. A folder has one too, and each
-- case in the folder and in the folders inside it gets them. Folder
-- preconditions have no versions.

create table case_version_preconds (
    version_id bigint not null references case_versions (id) on delete cascade,
    position   int    not null,
    text       text   not null,
    primary key (version_id, position)
);

create table case_version_setup_steps (
    version_id     bigint not null references case_versions (id) on delete cascade,
    precond        int    not null,              -- the position of the precondition
    position       int    not null,
    kind           text   not null check (kind in ('inline', 'shared')),
    action         text   not null default '',
    expected       text   not null default '',
    shared_step_id bigint references shared_steps (id) on delete restrict,
    primary key (version_id, precond, position),
    check ((kind = 'shared') = (shared_step_id is not null))
);
create index case_version_setup_steps_shared_idx on case_version_setup_steps (shared_step_id) where shared_step_id is not null;

create table folder_preconds (
    folder_id bigint not null references folders (id) on delete cascade,
    position  int    not null,
    text      text   not null,
    primary key (folder_id, position)
);

create table folder_setup_steps (
    folder_id      bigint not null references folders (id) on delete cascade,
    precond        int    not null,
    position       int    not null,
    kind           text   not null check (kind in ('inline', 'shared')),
    action         text   not null default '',
    expected       text   not null default '',
    shared_step_id bigint references shared_steps (id) on delete restrict,
    primary key (folder_id, precond, position),
    check ((kind = 'shared') = (shared_step_id is not null))
);
create index folder_setup_steps_shared_idx on folder_setup_steps (shared_step_id) where shared_step_id is not null;

-- preconds_rev counts the changes of the preconditions of a folder. A save
-- sends the count that it read, so it does not undo the change of another member.
alter table folders add column preconds_rev int not null default 0;

-- Each change of the preconditions of a folder, for the History tab of its cases.
create table folder_precond_changes (
    id         bigint generated always as identity primary key,
    folder_id  bigint not null references folders (id) on delete cascade,
    author_id  bigint references users (id) on delete set null,
    before     jsonb  not null,                  -- ["text", ...]
    after      jsonb  not null,
    summary    text   not null default '',
    created_at timestamptz not null default now()
);
create index folder_precond_changes_idx on folder_precond_changes (folder_id, created_at desc);

-- The marks of the preconditions in a run: {"0": "met", "1": "not_met"}.
alter table run_results add column pre_marks jsonb not null default '{}';

-- The old text becomes one precondition for each line that is not empty.
-- A list mark at the start of a line ("- ", "* ", "1. ") goes away.
-- +goose StatementBegin
create function pg_temp.precond_lines(t text) returns table (n bigint, line text) language sql immutable as $$
    select n, line from (
        select n, btrim(regexp_replace(l, '^\s*([-*•]|[0-9]+[.)])\s+', '')) as line
        from regexp_split_to_table(coalesce(t, ''), E'\r?\n') with ordinality as x (l, n)
    ) y where line <> ''
$$;
-- +goose StatementEnd

insert into case_version_preconds (version_id, position, text)
select v.id, (row_number() over (partition by v.id order by p.n)) - 1, p.line
from case_versions v cross join lateral pg_temp.precond_lines(v.preconditions) p
where v.preconditions <> '';

alter table case_versions drop column preconditions;

-- The same for the copies that a run keeps, and for the proposals of the AI.
update run_items set content = jsonb_set(content, '{preconditions}', coalesce((
    select jsonb_agg(jsonb_build_object('text', p.line, 'folder', '', 'steps', '[]'::jsonb) order by p.n)
    from pg_temp.precond_lines(content->>'preconditions') p), '[]'::jsonb))
where jsonb_typeof(content->'preconditions') = 'string';

update run_items set content = jsonb_set(content, '{preconditions}', '[]'::jsonb)
where content->'preconditions' is null;

update ai_suggestions set payload = jsonb_set(payload, '{content,preconditions}', coalesce((
    select jsonb_agg(jsonb_build_object('text', p.line, 'steps', '[]'::jsonb) order by p.n)
    from pg_temp.precond_lines(payload->'content'->>'preconditions') p), '[]'::jsonb))
where jsonb_typeof(payload->'content'->'preconditions') = 'string';

-- +goose Down
alter table case_versions add column preconditions text not null default '';
update case_versions v set preconditions = coalesce((
    select string_agg(p.text, E'\n' order by p.position) from case_version_preconds p where p.version_id = v.id), '');
update run_items set content = jsonb_set(content, '{preconditions}', to_jsonb(coalesce((
    select string_agg(e->>'text', E'\n' order by o) from jsonb_array_elements(content->'preconditions') with ordinality as x (e, o)), '')))
where jsonb_typeof(content->'preconditions') = 'array';
update ai_suggestions set payload = jsonb_set(payload, '{content,preconditions}', to_jsonb(coalesce((
    select string_agg(e->>'text', E'\n' order by o) from jsonb_array_elements(payload->'content'->'preconditions') with ordinality as x (e, o)), '')))
where jsonb_typeof(payload->'content'->'preconditions') = 'array';
alter table run_results drop column pre_marks;
drop table folder_precond_changes, folder_setup_steps, folder_preconds, case_version_setup_steps, case_version_preconds;
alter table folders drop column preconds_rev;
