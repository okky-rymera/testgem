-- +goose Up
-- The rating of a manual case by the AI: is it ready to automate? The rating
-- is for one version of the case. A case with a newer version has no rating.
alter table test_cases add column automation_rating text not null default '' check (automation_rating in ('', 'ready', 'not_ready')),
                       add column automation_reason text not null default '',
                       add column automation_rated_version int not null default 0;

-- +goose Down
alter table test_cases drop column automation_rating, drop column automation_reason, drop column automation_rated_version;
