-- +goose Up
-- See postgres/0040_row_numbers.sql.
alter table case_version_rows add column number integer not null default 0;
alter table data_sets add column row_seq integer not null default 0;
alter table run_results add column row_number integer not null default 0;
alter table run_unlinked add column reason text not null default '';

with cur as (
    select c.id as case_id, r.row_key, r.position + 1 as n
    from test_cases c join case_version_rows r on r.version_id = c.current_version_id
),
top as (
    select case_id, max(n) as n from cur group by case_id
),
seen as (
    select v.case_id, r.row_key, min(v.version) as first_version, min(r.position) as first_position
    from case_version_rows r join case_versions v on v.id = r.version_id
    group by v.case_id, r.row_key
),
others as (
    select s.case_id, s.row_key,
        coalesce(t.n, 0) + row_number() over (partition by s.case_id order by s.first_version, s.first_position) as n
    from seen s left join top t on t.case_id = s.case_id
    where not exists (select 1 from cur where cur.case_id = s.case_id and cur.row_key = s.row_key)
),
nums as (
    select case_id, row_key, n from cur
    union all
    select case_id, row_key, n from others
)
update case_version_rows set number = coalesce((
    select nums.n from nums join case_versions v on v.case_id = nums.case_id
    where v.id = case_version_rows.version_id and nums.row_key = case_version_rows.row_key
), 0);

update data_sets set
    row_seq = json_array_length(rows),
    rows = coalesce((
        select json_group_array(json(json_set(j.value, '$.number', j.key + 1)))
        from (select key, value from json_each(data_sets.rows) order by key) j
    ), '[]');

update run_results set row_number = coalesce(
    (select max(r.number) from run_items i
        join case_versions v on v.case_id = i.case_id
        join case_version_rows r on r.version_id = v.id
        where i.id = run_results.run_item_id and r.row_key = run_results.row_key),
    (select max(json_extract(e.value, '$.number')) from run_items i
        join test_cases c on c.id = i.case_id
        join data_sets d on d.project_id = c.project_id,
        json_each(d.rows) e
        where i.id = run_results.run_item_id and json_extract(e.value, '$.row_key') = run_results.row_key),
    row_position + 1)
where row_key is not null;

-- +goose Down
alter table run_unlinked drop column reason;
alter table run_results drop column row_number;
update data_sets set rows = coalesce((
    select json_group_array(json(json_remove(j.value, '$.number')))
    from (select key, value from json_each(data_sets.rows) order by key) j
), '[]');
alter table data_sets drop column row_seq;
alter table case_version_rows drop column number;
