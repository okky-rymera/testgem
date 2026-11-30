-- +goose Up
-- What a member chose in "Your settings". An empty time zone means: the time
-- zone of the browser.
alter table users add column time_zone text not null default '',
                  add column theme text not null default 'system' check (theme in ('system', 'light', 'dark'));

-- +goose Down
alter table users drop column time_zone, drop column theme;
