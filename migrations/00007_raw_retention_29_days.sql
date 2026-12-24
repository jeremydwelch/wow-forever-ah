-- Keep raw data 29 days, not 30. Retention deletes whole days, so at 30 the
-- oldest data could reach almost 31 days, over the API terms' 30-day limit.
-- A value someone changed by hand is left alone.

-- +goose Up
UPDATE app.settings
SET value = '29', updated_at = now(), updated_by = current_user,
    note = 'Blizzard API terms §2(r): at most 30 days. 29, because whole days are deleted'
WHERE key = 'raw_retention_days' AND value = '30';

-- +goose Down
UPDATE app.settings
SET value = '30', updated_at = now(), updated_by = current_user,
    note = 'Blizzard API terms §2(r): at most 30 days'
WHERE key = 'raw_retention_days' AND value = '29';
