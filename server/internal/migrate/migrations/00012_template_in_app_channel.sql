-- +goose Up
ALTER TABLE templates DROP CONSTRAINT templates_channel_check;
ALTER TABLE templates ADD CONSTRAINT templates_channel_check CHECK (channel IN ('push', 'sms', 'in_app', '*'));

-- +goose Down
ALTER TABLE templates DROP CONSTRAINT templates_channel_check;
ALTER TABLE templates ADD CONSTRAINT templates_channel_check CHECK (channel IN ('push', 'sms', '*'));
