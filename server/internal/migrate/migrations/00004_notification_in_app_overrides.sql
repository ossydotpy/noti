-- +goose Up
ALTER TABLE notifications ADD COLUMN in_app_category TEXT;
ALTER TABLE notifications ADD COLUMN in_app_action_url TEXT;
ALTER TABLE notifications ADD COLUMN in_app_expires_at TIMESTAMPTZ;

-- +goose Down
ALTER TABLE notifications DROP COLUMN in_app_expires_at;
ALTER TABLE notifications DROP COLUMN in_app_action_url;
ALTER TABLE notifications DROP COLUMN in_app_category;
