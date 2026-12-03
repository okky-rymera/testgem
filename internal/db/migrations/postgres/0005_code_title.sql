-- +goose Up
-- The title of the Playwright test of a case. testgem finds the test in its
-- file by the @KEY-n tag or by this title. A line number is not enough: it
-- changes when someone adds code above the test.
alter table test_cases add column code_title text not null default '';

-- +goose Down
alter table test_cases drop column code_title;
