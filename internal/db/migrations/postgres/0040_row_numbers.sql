-- +goose Up
-- Each data row has a number that does not change when the row moves, and
-- that no other row of the case (or of the data set) gets again. A test points
-- to a row with the tag @KEY-TCn-<number>. Before, a tag @KEY-TCn:2 meant the
-- row at place 2.
--
-- A row of a case keeps its number in each version (the same row_key, the same
-- number). The next number of a case is one more than the largest number in
-- all its versions, so a deleted number is not used again. A data set has no
-- versions, so it keeps its largest number in row_seq.
alter table case_version_rows add column number int not null default 0;
alter table data_sets add column row_seq int not null default 0;
alter table run_results add column row_number int not null default 0;
-- Why a test of a CI run counts as a test with no case: '' (no tag), or a tag
-- in a form that testgem does not read any more, or a row that is not there.
alter table run_unlinked add column reason text not null default '';

-- The rows of the current version of each case get the number of their place.
-- A row that is only in older versions gets a number after them, in the order
-- in which it came first.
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
update case_version_rows r set number = nums.n
from case_versions v, nums
where v.id = r.version_id and nums.case_id = v.case_id and nums.row_key = r.row_key;

-- The rows of a data set get the number of their place.
update data_sets set
    rows = coalesce((
        select jsonb_agg(e.value || jsonb_build_object('number', e.n) order by e.n)
        from jsonb_array_elements(data_sets.rows) with ordinality as e (value, n)
    ), '[]'::jsonb),
    row_seq = jsonb_array_length(rows);

-- A result of a row gets the number of the row: from the case, else from the
-- data set, else the place of the row in the run.
update run_results set row_number = coalesce(
    (select max(r.number) from run_items i
        join case_versions v on v.case_id = i.case_id
        join case_version_rows r on r.version_id = v.id
        where i.id = run_results.run_item_id and r.row_key = run_results.row_key),
    (select max((e.value ->> 'number')::int) from run_items i
        join test_cases c on c.id = i.case_id
        join data_sets d on d.project_id = c.project_id,
        jsonb_array_elements(d.rows) as e (value)
        where i.id = run_results.run_item_id and e.value ->> 'row_key' = run_results.row_key::text),
    row_position + 1)
where row_key is not null;

-- +goose Down
alter table run_unlinked drop column reason;
alter table run_results drop column row_number;
update data_sets set rows = coalesce((
    select jsonb_agg(e.value - 'number' order by e.n)
    from jsonb_array_elements(data_sets.rows) with ordinality as e (value, n)
), '[]'::jsonb);
alter table data_sets drop column row_seq;
alter table case_version_rows drop column number;
