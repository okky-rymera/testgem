-- +goose Up
-- The state of the AI (ok, delayed, paused) gets its own row. Before, it was
-- a part of the "ai" row, with the key. The worker wrote the full row to
-- store a pause, so it could put an old key back, or pause a new key for the
-- error of the old one.
insert into settings (key, value)
select 'ai_state', jsonb_build_object('state', coalesce(value->>'state', 'ok'), 'reason', coalesce(value->>'reason', ''), 'since', value->'since')
from settings where key = 'ai'
on conflict (key) do nothing;
update settings set value = value - 'state' - 'reason' - 'since' where key = 'ai';

-- +goose Down
update settings a set value = a.value || (select s.value from settings s where s.key = 'ai_state') where a.key = 'ai'
  and exists (select 1 from settings s where s.key = 'ai_state');
delete from settings where key = 'ai_state';
