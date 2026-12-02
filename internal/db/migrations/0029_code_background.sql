-- +goose Up
-- The step lines of the Background of a Gherkin scenario, with their words
-- (["Given the shop is open", "And …"]). The compare puts them next to the
-- preconditions of the case. Before, they were the first steps of the
-- scenario. The next sync reads each scenario again and fills this column.
alter table test_cases add column code_background jsonb not null default '[]';

-- Until that sync, the stored steps of a scenario still hold its Background,
-- and this column is empty: a compare would find differences that are not
-- there. So each Gherkin case that has a test is "not read yet" (no kind,
-- not compared), also with the compare switch off: a switch that goes on
-- before the sync compares at once. A gone test stays gone. The quick compare after a save skips such a case, and the
-- next sync sets the kind and compares it again.
update test_cases set code_kind = '', code_compare = '', sync_state = 'in_sync'
where code_kind = 'gherkin' and code_compare <> 'gone';

-- +goose Down
alter table test_cases drop column code_background;
