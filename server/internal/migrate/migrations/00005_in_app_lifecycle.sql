-- +goose Up
ALTER TABLE in_app_notifications ADD COLUMN notification_id UUID NOT NULL REFERENCES notifications(id) ON DELETE CASCADE;
ALTER TABLE in_app_notifications ADD COLUMN image_url TEXT;
ALTER TABLE topics ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE topics ADD COLUMN description TEXT;
ALTER TABLE topic_subscriptions ADD COLUMN source TEXT NOT NULL DEFAULT 'api' CHECK (source IN ('api', 'webhook', 'manual'));
ALTER TABLE topic_subscriptions ADD COLUMN metadata JSONB NOT NULL DEFAULT '{}';

-- +goose Down
ALTER TABLE topic_subscriptions DROP COLUMN metadata;
ALTER TABLE topic_subscriptions DROP COLUMN source;
ALTER TABLE topics DROP COLUMN description;
ALTER TABLE topics DROP COLUMN is_active;
ALTER TABLE in_app_notifications DROP COLUMN image_url;
ALTER TABLE in_app_notifications DROP COLUMN notification_id;
