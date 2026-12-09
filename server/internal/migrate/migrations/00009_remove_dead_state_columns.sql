-- +goose Up
DROP INDEX idx_subscribers_broadcast_audience;
DROP INDEX idx_devices_broadcast_reachable;

CREATE INDEX idx_subscribers_broadcast_audience ON subscribers (project_id, created_at, id) WHERE is_active;
CREATE INDEX idx_devices_broadcast_reachable ON devices (project_id, subscriber_id) WHERE is_active;

ALTER TABLE subscribers DROP COLUMN archived_at;
ALTER TABLE subscribers DROP COLUMN email_verified_at;
ALTER TABLE subscribers DROP COLUMN phone_verified_at;
ALTER TABLE devices DROP COLUMN failure_count;
ALTER TABLE devices DROP COLUMN archived_at;
ALTER TABLE templates DROP COLUMN is_active;
ALTER TABLE templates DROP COLUMN archived_at;
ALTER TABLE topics DROP COLUMN is_active;

-- +goose Down
ALTER TABLE topics ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE templates ADD COLUMN archived_at TIMESTAMPTZ;
ALTER TABLE templates ADD COLUMN is_active BOOLEAN NOT NULL DEFAULT true;
ALTER TABLE devices ADD COLUMN archived_at TIMESTAMPTZ;
ALTER TABLE devices ADD COLUMN failure_count INT NOT NULL DEFAULT 0;
ALTER TABLE subscribers ADD COLUMN phone_verified_at TIMESTAMPTZ;
ALTER TABLE subscribers ADD COLUMN email_verified_at TIMESTAMPTZ;
ALTER TABLE subscribers ADD COLUMN archived_at TIMESTAMPTZ;

DROP INDEX idx_subscribers_broadcast_audience;
DROP INDEX idx_devices_broadcast_reachable;

CREATE INDEX idx_subscribers_broadcast_audience ON subscribers (project_id, created_at, id) WHERE archived_at IS NULL AND is_active;
CREATE INDEX idx_devices_broadcast_reachable ON devices (project_id, subscriber_id) WHERE archived_at IS NULL AND is_active;
