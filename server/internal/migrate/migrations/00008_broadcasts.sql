-- +goose Up
CREATE TABLE broadcasts (
    id UUID PRIMARY KEY DEFAULT gen_random_uuid(),
    project_id UUID NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    audience_type TEXT NOT NULL CHECK (audience_type = 'all'),
    channels JSONB NOT NULL,
    priority TEXT NOT NULL DEFAULT 'normal' CHECK (priority IN ('high', 'normal')),
    fallback_to_sms BOOLEAN NOT NULL DEFAULT false,
    title TEXT,
    body TEXT,
    data_payload JSONB NOT NULL DEFAULT '{}',
    image_url TEXT,
    template_id UUID,
    template_variables JSONB NOT NULL DEFAULT '{}',
    scheduled_at TIMESTAMPTZ,
    in_app_category TEXT,
    in_app_action_url TEXT,
    in_app_expires_at TIMESTAMPTZ,
    status TEXT NOT NULL DEFAULT 'pending' CHECK (status IN ('pending', 'fanning_out', 'completed', 'failed', 'cancelled')),
    audience_cutoff_at TIMESTAMPTZ,
    expected_count INT NOT NULL DEFAULT 0,
    created_count INT NOT NULL DEFAULT 0,
    cursor_created_at TIMESTAMPTZ,
    cursor_id UUID,
    completed_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

ALTER TABLE broadcasts ADD CONSTRAINT broadcasts_project_id_id_key UNIQUE (project_id, id);
ALTER TABLE broadcasts ADD CONSTRAINT broadcasts_template_project_fkey FOREIGN KEY (project_id, template_id) REFERENCES templates(project_id, id) ON DELETE SET NULL (template_id);

ALTER TABLE notifications ADD COLUMN broadcast_id UUID;
ALTER TABLE notifications ADD CONSTRAINT notifications_broadcast_project_fkey FOREIGN KEY (project_id, broadcast_id) REFERENCES broadcasts(project_id, id) ON DELETE SET NULL (broadcast_id);

CREATE UNIQUE INDEX idx_notifications_broadcast_subscriber ON notifications (broadcast_id, subscriber_id) WHERE broadcast_id IS NOT NULL;
CREATE INDEX idx_subscribers_broadcast_audience ON subscribers (project_id, created_at, id) WHERE archived_at IS NULL AND is_active;
CREATE INDEX idx_devices_broadcast_reachable ON devices (project_id, subscriber_id) WHERE archived_at IS NULL AND is_active;

-- +goose Down
DROP INDEX idx_devices_broadcast_reachable;
DROP INDEX idx_subscribers_broadcast_audience;
DROP INDEX idx_notifications_broadcast_subscriber;
ALTER TABLE notifications DROP CONSTRAINT notifications_broadcast_project_fkey;
ALTER TABLE notifications DROP COLUMN broadcast_id;
ALTER TABLE broadcasts DROP CONSTRAINT broadcasts_template_project_fkey;
ALTER TABLE broadcasts DROP CONSTRAINT broadcasts_project_id_id_key;
DROP TABLE broadcasts;
